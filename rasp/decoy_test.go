package rasp

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"
)

const (
	testDecoyPath = "/internal/backup"
	testDecoyKey  = "key_live_0123456789abcdef0123456789abcdef"
	// SHA-256 of the two values above: the server sends these.
	testDecoyPathHash = "d90c7891e2b5f60dbb715e14a3ed136bf70967e57ef5b6fb8079f54e85d15cec"
	testDecoyKeyHash  = "99271f3bdf3b2fe4dd6333cb80586b9e80a6a2a0aa119a7a9df0eea65e5bc50f"
)

func decoyAgent(cfg Config) (*Agent, *[]Detection) {
	got := &[]Detection{}
	if cfg.Decoys == nil {
		cfg.Decoys = &Decoys{Paths: []string{testDecoyPath}, Values: []string{testDecoyKey}}
	}
	cfg.OnDetection = func(_ context.Context, d Detection) { *got = append(*got, d) }
	return New(cfg), got
}

func TestDecoyHashVectors(t *testing.T) {
	for _, p := range []string{testDecoyPath, "/Internal/Backup/", " /INTERNAL/backup// ", "/internal/backup?x=1"} {
		if got := fmt.Sprintf("%x", hashDecoy(normalizeDecoyPath(p))); got != testDecoyPathHash {
			t.Errorf("%q: %s", p, got)
		}
	}
	if got := fmt.Sprintf("%x", hashDecoy(testDecoyKey)); got != testDecoyKeyHash {
		t.Errorf("value: %s", got)
	}
	if normalizeDecoyPath("") != "/" || normalizeDecoyPath("//") != "/" {
		t.Error("an empty path is /")
	}
}

func TestDecoyPath(t *testing.T) {
	a, got := decoyAgent(Config{Mode: ModeBlock})
	w := serve(a.Handler(echo()), "GET", "/Internal/Backup/?a=b", "", "", nil)
	if w.Code != 403 || len(*got) != 1 {
		t.Fatalf("blocked: %d %+v", w.Code, *got)
	}
	d := (*got)[0]
	if d.Rule != "decoy.path" || d.Category != CategoryDecoy || d.Severity != "critical" || d.Score != 100 ||
		d.Location != LocationPath || d.Route != "/Internal/Backup/" || d.EventID != w.Header().Get(RequestIDHeader) {
		t.Errorf("detection: %+v", d)
	}
	if w := serve(a.Handler(echo()), "GET", "/%69nternal%2Fbackup", "", "", nil); w.Code != 403 || (*got)[1].Route != "/%69nternal%2Fbackup" {
		t.Errorf("percent-encoded: %d %+v", w.Code, *got)
	}
	for _, p := range []string{"/internal", "/internal/backup/x", "/", "/x?p=/internal/backup"} {
		if w := serve(a.Handler(echo()), "GET", p, "", "", nil); w.Code != 200 {
			t.Errorf("%s: %d", p, w.Code)
		}
	}
}

func TestDecoyCredential(t *testing.T) {
	basic := func(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }
	ct, multi := multipartBody(t, map[string]string{"key": testDecoyKey}, "", "", "")
	cases := []struct {
		name, target, ct, body string
		hdr                    map[string]string
		loc                    Location
		param                  string
	}{
		{"bearer", "/", "", "", map[string]string{"Authorization": "bearer  " + testDecoyKey + " "}, LocationHeader, "authorization"},
		{"basic user", "/", "", "", map[string]string{"Authorization": "Basic " + basic(testDecoyKey+":")}, LocationHeader, "authorization"},
		{"basic password", "/", "", "", map[string]string{"Authorization": "Basic " + basic("u:"+testDecoyKey)}, LocationHeader, "authorization"},
		{"api key", "/", "", "", map[string]string{"X-API-Key": testDecoyKey}, LocationHeader, "x-api-key"},
		{"auth token", "/", "", "", map[string]string{"X-Auth-Token": testDecoyKey}, LocationHeader, "x-auth-token"},
		{"cookie", "/", "", "", map[string]string{"Cookie": "a=b; sid=" + testDecoyKey}, LocationCookie, "sid"},
		{"query", "/?a=1&key=%6bey" + testDecoyKey[3:], "", "", nil, LocationQuery, "key"},
		{"form", "/", "application/x-www-form-urlencoded", "key=" + testDecoyKey, nil, LocationForm, "key"},
		{"multipart", "/", ct, multi, nil, LocationForm, "key"},
		{"json", "/", "application/json", `{"auth":{"keys":["x","` + testDecoyKey + `"]}}`, nil, LocationJSON, "auth.keys"},
	}
	for _, c := range cases {
		hub, events := testHub(t)
		a, got := decoyAgent(Config{Mode: ModeBlock, Hub: hub})
		w := serve(a.Handler(echo()), "POST", c.target, c.ct, c.body, c.hdr)
		if w.Code != 403 || len(*got) != 1 {
			t.Errorf("%s: %d %+v", c.name, w.Code, *got)
			continue
		}
		d := (*got)[0]
		if d.Rule != "decoy.credential" || d.Location != c.loc || d.Param != c.param || d.Sample != "[decoy credential]" {
			t.Errorf("%s: %+v", c.name, d)
		}
		ev, err := json.Marshal(events.all())
		if err != nil || len(events.all()) != 1 {
			t.Errorf("%s: events %d %v", c.name, len(events.all()), err)
		}
		for _, s := range []string{string(ev), w.Body.String(), fmt.Sprint(w.Header()), (&BlockedError{Detection: d}).Error()} {
			if strings.Contains(s, testDecoyKey) || strings.Contains(s, testDecoyKeyHash) {
				t.Errorf("%s: the decoy leaks: %s", c.name, s)
			}
		}
	}
}

func TestDecoyValueWithPayloadIsNotSampled(t *testing.T) {
	value := "' or 1=1 -- decoy"
	a, got := decoyAgent(Config{Decoys: &Decoys{Values: []string{value}}})
	serve(a.Handler(echo()), "POST", "/", "application/json", `{"k":"`+value+`"}`, nil)
	if len(*got) != 1 || (*got)[0].Sample != "[decoy credential]" {
		t.Errorf("other rules must not sample a decoy: %+v", *got)
	}
}

func TestDecoyModes(t *testing.T) {
	hdr := map[string]string{"X-Api-Key": testDecoyKey}
	allOff := map[Category]Mode{}
	for _, c := range Categories() {
		allOff[c] = ModeOff
	}
	onlyDecoy := map[Category]Mode{CategoryDecoy: ModeBlock}
	cases := []struct {
		name string
		cfg  Config
		code int
		hits int
	}{
		{"monitor", Config{}, 200, 2},
		{"block", Config{Mode: ModeBlock}, 403, 2},
		{"off", Config{Mode: ModeOff}, 200, 0},
		{"category off", Config{Mode: ModeBlock, Categories: allOff}, 200, 0},
		{"category only", Config{Mode: ModeOff, Categories: onlyDecoy}, 403, 2},
		{"disabled rule", Config{Mode: ModeBlock, DisabledRules: []string{"decoy.path"}}, 403, 1},
		{"allowlisted ip", Config{Mode: ModeBlock, Allowlist: []AllowRule{{IP: "192.0.2.0/24"}}}, 200, 0},
		{"allowlisted route", Config{Mode: ModeBlock, Allowlist: []AllowRule{{Route: testDecoyPath}}}, 200, 0},
	}
	for _, c := range cases {
		a, got := decoyAgent(c.cfg)
		if w := serve(a.Handler(echo()), "GET", testDecoyPath, "", "", hdr); w.Code != c.code || len(*got) != c.hits {
			t.Errorf("%s: %d %+v", c.name, w.Code, *got)
		}
	}
	if New(Config{Mode: ModeOff, Categories: onlyDecoy}).Begin("GET", "/", netip.Addr{}) != nil {
		t.Error("without decoys there is nothing to inspect")
	}
}

func TestDecoyReportsAreNotStarved(t *testing.T) {
	hub, events := testHub(t)
	a, got := decoyAgent(Config{Hub: hub, ReportBurst: 1, ReportsPerMinute: 1, DedupeWindow: time.Hour})
	h := a.Handler(echo())
	for i := 0; i < 5; i++ {
		serve(h, "GET", fmt.Sprintf("/%d?x=%%3Cscript%%3E", i), "", "", nil)
	}
	for i := 0; i < 5; i++ {
		serve(h, "GET", []string{"/internal/backup", "/Internal/Backup/"}[i%2], "", "", nil)
		serve(h, "GET", fmt.Sprintf("/r%d?key=%s", i, testDecoyKey), "", "", nil)
	}
	count := map[string]int{}
	for _, e := range events.all() {
		count[e.Tags["rasp.rule"]]++
	}
	if count["xss.script_tag"] != 1 || count["decoy.path"] != 1 || count["decoy.credential"] != 1 || len(*got) != 15 {
		t.Errorf("events %v, detections %d", count, len(*got))
	}
}

func TestDecoyIsNotHiddenByNoise(t *testing.T) {
	a, got := decoyAgent(Config{})
	target := "/?a=%3Cscript%3E&b=1+union+select+1&c=%00&d=../../../etc/passwd&e=%24%7Bjndi:x%7D&f=%7B%7B7*7%7D%7D&g=http://127.0.0.1/&h=x;id&i=file://x&key=" + testDecoyKey
	serve(a.Handler(echo()), "GET", target, "", "", nil)
	last := (*got)[len(*got)-1]
	if len(*got) < 9 || last.Rule != "decoy.credential" {
		t.Errorf("hits: %d, last %+v", len(*got), last)
	}
}

func TestDecoyLimits(t *testing.T) {
	d := &Decoys{Paths: []string{"", "no-slash"}, Values: []string{"short", strings.Repeat("x", 257)}}
	if !d.hash().empty() {
		t.Error("malformed decoys must be ignored")
	}
	for i := 0; i < 600; i++ {
		d.Paths = append(d.Paths, fmt.Sprintf("/p%d", i))
		d.Values = append(d.Values, fmt.Sprintf("value-0123456789-%d", i))
	}
	if s := d.hash(); len(s.paths) != 500 || len(s.values) != 500 {
		t.Errorf("cap: %d %d", len(s.paths), len(s.values))
	}
	for _, r := range Rules() {
		if r.Category == CategoryDecoy {
			t.Errorf("%s must not be listed", r.ID)
		}
	}
}

func TestRemoteDecoys(t *testing.T) {
	body := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) }))
	defer srv.Close()
	a, _ := decoyAgent(Config{Decoys: &Decoys{Paths: []string{"/local"}},
		Remote: &RemoteConfig{Org: "o", Project: "p", DSN: strings.Replace(srv.URL, "://", "://k@", 1) + "/1", Interval: time.Hour}})
	defer a.Close()
	hits := func(path string) int {
		r := a.Begin("GET", path, netip.Addr{})
		if r == nil {
			return 0
		}
		defer r.Release()
		r.InspectHeader("X-Api-Key", testDecoyKey)
		return len(r.hits)
	}
	cases := []struct {
		body                string
		local, remote, both int
	}{
		{`{}`, 1, 0, 0},
		{`{"decoys":null}`, 1, 0, 0},
		{`{"decoys":"x"}`, 1, 0, 0},
		{`{"decoys":{"paths":["` + testDecoyPathHash + `","zz",1,null],"values":["` + strings.ToUpper(testDecoyKeyHash) + `"]}}`, 1, 2, 1},
		{`{"decoys":{"paths":{"a":1},"values":["` + testDecoyKeyHash + `"]}}`, 1, 1, 1},
		{`{"decoys":{}}`, 0, 0, 0},
	}
	for _, c := range cases {
		body = c.body
		if err := a.Refresh(context.Background()); err != nil {
			t.Fatalf("%s: %v", c.body, err)
		}
		if l, r, o := hits("/local"), hits(testDecoyPath), hits("/other"); l != c.local || r != c.remote || o != c.both {
			t.Errorf("%s: local %d remote %d other %d", c.body, l, r, o)
		}
	}
}
