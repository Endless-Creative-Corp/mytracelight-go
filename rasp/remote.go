package rasp

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/Endless-Creative-Corp/mytracelight-go"
)

// remoteDoc is the server's RASP configuration (GET /api/0/projects/{org}/{project}/rasp/config/). Absent
// fields keep the local value; the allowlist and disabled rules are added to the local ones.
type remoteDoc struct {
	Mode          *Mode             `json:"mode"`
	Categories    map[Category]Mode `json:"categories"`
	DisabledRules []string          `json:"disabledRules"`
	Allowlist     []AllowRule       `json:"allowlist"`
	SSRF          *SSRFPolicy       `json:"ssrf"`
	MaxBodyBytes  *int              `json:"maxBodyBytes"`
	Decoys        *remoteDecoys     `json:"decoys"`
}

func (d *remoteDoc) merge(local Config) Config {
	c := local
	if d.Mode != nil {
		c.Mode = *d.Mode
		// A remote default mode overrides local per-category modes unless the server sets them too.
		c.Categories = nil
	}
	if len(d.Categories) > 0 || d.Mode != nil {
		cats := make(map[Category]Mode, len(local.Categories)+len(d.Categories))
		if d.Mode == nil {
			for k, v := range local.Categories {
				cats[k] = v
			}
		}
		for k, v := range d.Categories {
			cats[k] = v
		}
		c.Categories = cats
	}
	c.DisabledRules = append(append([]string(nil), local.DisabledRules...), d.DisabledRules...)
	c.Allowlist = append(append([]AllowRule(nil), local.Allowlist...), d.Allowlist...)
	if d.SSRF != nil {
		c.SSRF = *d.SSRF
	}
	if d.MaxBodyBytes != nil {
		c.MaxBodyBytes = *d.MaxBodyBytes
	}
	if d.Decoys != nil && d.Decoys.set != nil {
		c.decoys = d.Decoys.set
	}
	return c
}

func (a *Agent) startRemote(rc RemoteConfig) {
	if rc.Interval <= 0 {
		rc.Interval = 60 * time.Second
	}
	if rc.Client == nil {
		rc.Client = &http.Client{Timeout: 10 * time.Second}
	}
	a.wg.Add(1)
	go func() {
		defer a.wg.Done()
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go func() {
			<-a.stop
			cancel()
		}()
		t := time.NewTicker(rc.Interval)
		defer t.Stop()
		for {
			_ = a.refresh(ctx, rc)
			select {
			case <-a.stop:
				return
			case <-t.C:
			}
		}
	}()
}

// Refresh fetches the remote configuration once. On failure the current configuration (local, or the last
// remote one received) stays in effect.
func (a *Agent) Refresh(ctx context.Context) error {
	a.mu.Lock()
	rc := a.local.Remote
	a.mu.Unlock()
	if rc == nil {
		return fmt.Errorf("rasp: no remote configuration")
	}
	c := *rc
	if c.Client == nil {
		c.Client = &http.Client{Timeout: 10 * time.Second}
	}
	return a.refresh(ctx, c)
}

func configURL(rc RemoteConfig) (string, string, error) {
	dsnStr := rc.DSN
	if dsnStr == "" {
		if c := mytracelight.CurrentHub().Client(); c != nil {
			dsnStr = c.Options().Dsn
		}
	}
	if dsnStr == "" {
		return "", "", fmt.Errorf("rasp: remote config needs a DSN")
	}
	dsn, err := mytracelight.NewDsn(dsnStr)
	if err != nil {
		return "", "", err
	}
	host := dsn.GetHost()
	if p := dsn.GetPort(); p != 0 && !(p == 80 && dsn.GetScheme() == "http") && !(p == 443 && dsn.GetScheme() == "https") {
		host += ":" + strconv.Itoa(p)
	}
	u := fmt.Sprintf("%s://%s%s/api/0/projects/%s/%s/rasp/config/", dsn.GetScheme(), host, dsn.GetPath(),
		url.PathEscape(rc.Org), url.PathEscape(rc.Project))
	return u, dsnStr, nil
}

func (a *Agent) refresh(ctx context.Context, rc RemoteConfig) error {
	u, dsn, err := configURL(rc)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "DSN "+dsn)
	req.Header.Set("Accept", "application/json")
	resp, err := rc.Client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("rasp: remote config: %s", resp.Status)
	}
	var doc remoteDoc
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&doc); err != nil {
		return fmt.Errorf("rasp: remote config: %w", err)
	}
	a.mu.Lock()
	a.remote = &doc
	a.applyLocked()
	a.mu.Unlock()
	return nil
}
