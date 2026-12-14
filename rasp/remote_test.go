package rasp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestRemoteConfig(t *testing.T) {
	var auth, path atomic.Value
	fail := atomic.Bool{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth.Store(r.Header.Get("Authorization"))
		path.Store(r.URL.Path)
		if fail.Load() {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		_, _ = w.Write([]byte(`{"mode":"block","categories":{"scanner":"off"},"disabledRules":["xss.dom_sink"],
			"allowlist":[{"route":"/cms/*","param":"json:html","categories":["xss"]}],"ssrf":"always"}`))
	}))
	defer srv.Close()
	dsn := strings.Replace(srv.URL, "http://", "http://pubkey@", 1) + "/42"

	a := New(Config{Mode: ModeMonitor, Categories: map[Category]Mode{CategorySQLi: ModeMonitor},
		Remote: &RemoteConfig{Org: "acme", Project: "shop", DSN: dsn, Interval: time.Hour}})
	defer a.Close()
	deadline := time.Now().Add(5 * time.Second)
	for a.st.Load().modes[categoryIndex(CategorySQLi)] != ModeBlock && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	st := a.st.Load()
	if st.modes[categoryIndex(CategorySQLi)] != ModeBlock || st.modes[categoryIndex(CategoryScanner)] != ModeOff {
		t.Fatalf("remote modes not applied: %v", st.modes)
	}
	if !st.disabled[rXSSDOM] || st.ssrf != SSRFAlways || len(st.allow) != 1 {
		t.Fatalf("remote rules not applied: %+v", st)
	}
	if auth.Load() != "DSN "+dsn || path.Load() != "/api/0/projects/acme/shop/rasp/config/" {
		t.Fatalf("request: %v %v", auth.Load(), path.Load())
	}

	// Server unreachable: the last configuration stays.
	fail.Store(true)
	if err := a.Refresh(context.Background()); err == nil {
		t.Fatal("refresh should fail")
	}
	if a.st.Load().modes[categoryIndex(CategorySQLi)] != ModeBlock {
		t.Fatal("failed refresh must keep the configuration")
	}

	// Never reachable: local configuration.
	b := New(Config{Mode: ModeMonitor, Remote: &RemoteConfig{Org: "a", Project: "b", DSN: "http://k@127.0.0.1:1/1", Interval: time.Hour}})
	defer b.Close()
	if b.st.Load().modes[categoryIndex(CategorySQLi)] != ModeMonitor {
		t.Fatal("local configuration expected")
	}
}
