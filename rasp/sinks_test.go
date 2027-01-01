package rasp

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// reqCtxWith builds a request context whose inputs come from a query string and a JSON body.
func reqCtxWith(t *testing.T, a *Agent, query, jsonBody string) (context.Context, func()) {
	t.Helper()
	r := a.Begin("POST", "/t", netip.MustParseAddr("198.51.100.7"))
	r.InspectQuery(query)
	if jsonBody != "" {
		r.InspectBody("application/json", []byte(jsonBody))
	}
	return r.Context(context.Background()), r.Release
}

func TestSQLInjectionStructure(t *testing.T) {
	cases := []struct {
		name, query, sql string
		injected         bool
	}{
		{"tautology in literal", "name=x%27%20OR%20%271%27%3D%271", "SELECT * FROM u WHERE name = 'x' OR '1'='1'", true},
		{"numeric union", "id=1%20UNION%20SELECT%20pass%20FROM%20users", "SELECT * FROM t WHERE id = 1 UNION SELECT pass FROM users", true},
		{"stacked", "id=1;DROP%20TABLE%20t", "SELECT * FROM t WHERE id = 1;DROP TABLE t", true},
		{"comment", "u=admin%27--", "SELECT * FROM u WHERE user = 'admin'--' AND pw = 'x'", true},
		{"numeric or", "id=5%20or%201%3D1", "DELETE FROM t WHERE id = 5 or 1=1", true},
		{"o'brien escaped", "name=O%27Brien", "SELECT * FROM u WHERE name = 'O''Brien'", false},
		{"o'brien backslash", "name=O%27Brien", "SELECT * FROM u WHERE name = 'O\\'Brien'", false},
		{"parameterized", "name=x%27%20OR%20%271%27%3D%271", "SELECT * FROM u WHERE name = $1", false},
		{"inside literal", "q=a%20or%20b", "SELECT * FROM posts WHERE body LIKE '%a or b%'", false},
		{"order by column list", "sort=created_at%20desc", "SELECT * FROM t ORDER BY created_at desc", false},
		{"in list", "ids=1,2,3", "SELECT * FROM t WHERE id IN (1,2,3)", false},
		{"dotted ident", "col=t.name", "SELECT t.name FROM t", false},
		{"dollar quoted", "q=x%27%20or%20%271", "SELECT $$x' or '1$$", false},
		{"in comment", "q=a%20or%20b", "SELECT 1 /* a or b */", false},
	}
	a := New(Config{Mode: ModeBlock})
	for _, c := range cases {
		ctx, done := reqCtxWith(t, a, c.query, "")
		err := CheckSQL(ctx, c.sql)
		done()
		if got := errors.Is(err, ErrBlocked); got != c.injected {
			t.Errorf("%s: blocked=%v want %v (%v)", c.name, got, c.injected, err)
		}
	}
}

func TestSQLMonitorModeDoesNotBlock(t *testing.T) {
	var got []Detection
	a := New(Config{OnDetection: func(_ context.Context, d Detection) { got = append(got, d) }})
	ctx, done := reqCtxWith(t, a, "", `{"filter":{"name":"x' OR '1'='1"}}`)
	defer done()
	if err := CheckSQL(ctx, "SELECT * FROM u WHERE name = 'x' OR '1'='1'"); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Rule != "sqli.sink_structure" || got[0].Sink != "sql" || got[0].Param != "filter.name" || got[0].Location != LocationJSON || got[0].Blocked {
		t.Fatalf("detection: %+v", got)
	}
	if err := CheckSQL(context.Background(), "SELECT 1"); err != nil {
		t.Fatal("no request: no check")
	}
}

func TestSinkAllowlist(t *testing.T) {
	a := New(Config{Mode: ModeBlock, Allowlist: []AllowRule{{Param: "query:raw", IncludeSinks: true}, {Param: "query:q"}}})
	ctx, done := reqCtxWith(t, a, "raw=1%20or%201%3D1&q=2%20or%202%3D2", "")
	defer done()
	if err := CheckSQL(ctx, "SELECT * FROM t WHERE a = 1 or 1=1"); err != nil {
		t.Errorf("IncludeSinks entry must cover the sink: %v", err)
	}
	if err := CheckSQL(ctx, "SELECT * FROM t WHERE a = 2 or 2=2"); !errors.Is(err, ErrBlocked) {
		t.Errorf("inspection-only entry must not cover the sink: %v", err)
	}
}

// TestSinksGoOnAfterAllowlistedInput: an allowlisted input must not hide another one.
func TestSinksGoOnAfterAllowlistedInput(t *testing.T) {
	a := New(Config{Mode: ModeBlock, Allowlist: []AllowRule{{Param: "query:ok", IncludeSinks: true}}})
	get := func(u string) func(context.Context) error {
		return func(ctx context.Context) error {
			req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
			_, err := (&http.Client{Transport: Transport(nil)}).Do(req)
			return err
		}
	}
	path := func(ctx context.Context) error {
		_, err := CheckPath(ctx, "/srv", "../../long/../etc")
		return err
	}
	cases := []struct {
		name, allowed, evil string
		call                func(context.Context) error
	}{
		{"sql", "1%20or%201%3D1", "2%20or%202%3D2", func(ctx context.Context) error {
			return CheckSQL(ctx, "SELECT * FROM t WHERE a = 1 or 1=1 AND b = 2 or 2=2")
		}},
		{"shell", "a%3Bid", "b%3Bid", func(ctx context.Context) error { return CheckCommand(ctx, "sh", "-c", "echo a;id b;id") }},
		{"argument", "--a", "--b%3Dc", func(ctx context.Context) error { return CheckCommand(ctx, "curl", "--a", "--b=c") }},
		{"path", "../../long/", "../etc", path},
		{"url", "http://127.0.0.1:1/", "127.0.0.1", get("http://127.0.0.1:1/")},
	}
	for _, c := range cases {
		ctx, done := reqCtxWith(t, a, "ok="+c.allowed+"&evil="+c.evil, "")
		d, blocked := IsBlocked(c.call(ctx))
		done()
		if !blocked || d.Param != "evil" {
			t.Errorf("%s: blocked=%v %+v", c.name, blocked, d)
		}
		ctx, done = reqCtxWith(t, a, "ok="+c.allowed, "")
		if _, blocked := IsBlocked(c.call(ctx)); blocked {
			t.Errorf("%s: the allowlisted input alone must pass", c.name)
		}
		done()
	}
}

// fakeDriver records the statements that reach it.
type fakeDriver struct {
	mu   sync.Mutex
	seen []string
}

type fakeConn struct{ d *fakeDriver }
type fakeStmt struct {
	d *fakeDriver
	q string
}
type fakeRows struct{ done bool }

func (d *fakeDriver) Open(string) (driver.Conn, error) { return &fakeConn{d: d}, nil }
func (c *fakeConn) Prepare(q string) (driver.Stmt, error) {
	c.d.mu.Lock()
	c.d.seen = append(c.d.seen, q)
	c.d.mu.Unlock()
	return &fakeStmt{d: c.d, q: q}, nil
}
func (c *fakeConn) Close() error                               { return nil }
func (c *fakeConn) Begin() (driver.Tx, error)                  { return nil, errors.New("no tx") }
func (s *fakeStmt) Close() error                               { return nil }
func (s *fakeStmt) NumInput() int                              { return -1 }
func (s *fakeStmt) Exec([]driver.Value) (driver.Result, error) { return driver.RowsAffected(1), nil }
func (s *fakeStmt) Query([]driver.Value) (driver.Rows, error)  { return &fakeRows{}, nil }
func (r *fakeRows) Columns() []string                          { return []string{"x"} }
func (r *fakeRows) Close() error                               { return nil }
func (r *fakeRows) Next(dest []driver.Value) error {
	if r.done {
		return io.EOF
	}
	r.done = true
	dest[0] = int64(1)
	return nil
}

func TestDriverWrapper(t *testing.T) {
	fd := &fakeDriver{}
	sql.Register("rasp-fake-test", WrapDriver(fd))
	db, err := sql.Open("rasp-fake-test", "")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a := New(Config{Mode: ModeBlock})
	ctx, done := reqCtxWith(t, a, "id=1%20OR%201%3D1", "")
	defer done()

	if _, err := db.QueryContext(ctx, "SELECT * FROM t WHERE id = 1 OR 1=1"); !errors.Is(err, ErrBlocked) {
		t.Fatalf("query should be blocked: %v", err)
	}
	if _, err := db.ExecContext(ctx, "UPDATE t SET n = 1 WHERE id = 1 OR 1=1"); !errors.Is(err, ErrBlocked) {
		t.Fatalf("exec should be blocked: %v", err)
	}
	rows, err := db.QueryContext(ctx, "SELECT * FROM t WHERE id = ?", "1 OR 1=1")
	if err != nil {
		t.Fatalf("parameterized query: %v", err)
	}
	rows.Close()
	for _, q := range fd.seen {
		if strings.Contains(q, "OR 1=1") {
			t.Errorf("blocked statement reached the driver: %q", q)
		}
	}
	db2 := sql.OpenDB(WrapConnector(dsnConnector{d: fd}))
	defer db2.Close()
	if _, err := db2.QueryContext(ctx, "SELECT * FROM t WHERE id = 1 OR 1=1"); !errors.Is(err, ErrBlocked) {
		t.Fatalf("connector: %v", err)
	}
}

func TestCommandSink(t *testing.T) {
	a := New(Config{Mode: ModeBlock})
	cases := []struct {
		name    string
		query   string
		cmd     string
		args    []string
		blocked bool
	}{
		{"shell metachar", "host=8.8.8.8%3B%20cat%20/etc/passwd", "sh", []string{"-c", "ping -c 1 8.8.8.8; cat /etc/passwd"}, true},
		{"subshell in double quotes", "f=%24(id)", "bash", []string{"-c", `echo "$(id)"`}, true},
		{"quote breakout", "f=x%27%3Bid%3B%27", "sh", []string{"-c", "echo 'x';id;''"}, true},
		{"single-quoted is safe", "f=a%3Bb", "sh", []string{"-c", "echo 'a;b'"}, false},
		{"no shell, args are data", "host=8.8.8.8%3Bid", "ping", []string{"-c", "1", "8.8.8.8;id"}, false},
		{"binary from input", "bin=/bin/sh%20", "/bin/sh ", nil, true},
		{"option injection", "name=--output%3D/etc/cron.d/x", "curl", []string{"--output=/etc/cron.d/x", "https://x"}, true},
		{"negative number is fine", "n=-5", "seq", []string{"-5", "5"}, false},
		{"cmd.exe", "d=x%26whoami", "cmd.exe", []string{"/c", "dir x&whoami"}, true},
	}
	for _, c := range cases {
		ctx, done := reqCtxWith(t, a, c.query, "")
		cmd, err := Command(ctx, c.cmd, c.args...)
		done()
		if got := errors.Is(err, ErrBlocked); got != c.blocked {
			t.Errorf("%s: blocked=%v want %v (%v)", c.name, got, c.blocked, err)
		}
		if c.blocked && cmd != nil {
			t.Errorf("%s: cmd returned with block", c.name)
		}
	}
}

func TestFileSink(t *testing.T) {
	base := t.TempDir()
	if err := os.WriteFile(filepath.Join(base, "ok.txt"), []byte("hi"), 0o600); err != nil {
		t.Fatal(err)
	}
	a := New(Config{Mode: ModeBlock})
	ctx, done := reqCtxWith(t, a, "name=..%2F..%2Fetc%2Fpasswd&ok=ok.txt", "")
	defer done()

	f, err := Open(ctx, base, "ok.txt")
	if err != nil {
		t.Fatalf("legit open: %v", err)
	}
	f.Close()
	_, err = Open(ctx, base, "../../etc/passwd")
	d, ok := IsBlocked(err)
	if !ok || d.Rule != "traversal.sink_escape" || d.Param != "name" {
		t.Fatalf("traversal: %v %+v", err, d)
	}
	if _, err := CheckPath(ctx, base, "sub/../ok.txt"); err != nil {
		t.Errorf("in-base dot-dot is fine: %v", err)
	}
	if _, err := CheckPath(ctx, base, "ok.txt\x00.png"); !errors.Is(err, ErrBlocked) {
		t.Errorf("NUL byte: %v", err)
	}
	// Without a request the default agent (monitor) reports but does not block.
	if _, err := CheckPath(context.Background(), base, "../outside"); err != nil {
		t.Errorf("default agent monitors: %v", err)
	}
}

func TestTransportSink(t *testing.T) {
	internal := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "secret") }))
	defer internal.Close()
	a := New(Config{Mode: ModeBlock})
	client := &http.Client{Transport: Transport(nil)}

	// URL from the request pointing to loopback: blocked at dial time even with a DNS name.
	host := strings.TrimPrefix(internal.URL, "http://")
	_, port, _ := strings.Cut(host, ":")
	for _, u := range []string{internal.URL + "/x", "http://localhost:" + port + "/x"} {
		ctx, done := reqCtxWith(t, a, "url="+u, "")
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		_, err := client.Do(req)
		done()
		if !errors.Is(err, ErrBlocked) {
			t.Errorf("%s: want blocked, got %v", u, err)
		}
	}

	// The application's own call to an internal service is allowed with the default (tainted) policy.
	ctx, done := reqCtxWith(t, a, "q=hello%20world", "")
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, internal.URL+"/x", nil)
	resp, err := client.Do(req)
	done()
	if err != nil {
		t.Fatalf("own internal call: %v", err)
	}
	resp.Body.Close()

	// SSRFAlways blocks it too.
	always := New(Config{Mode: ModeBlock, SSRF: SSRFAlways})
	ctx, done = reqCtxWith(t, always, "q=hello%20world", "")
	req, _ = http.NewRequestWithContext(ctx, http.MethodGet, internal.URL+"/x", nil)
	_, err = client.Do(req)
	done()
	if !errors.Is(err, ErrBlocked) {
		t.Fatalf("always policy: %v", err)
	}

	// Metadata literal through a custom base transport.
	custom := &http.Client{Transport: Transport(http.DefaultTransport)}
	ctx, done = reqCtxWith(t, a, "u=http%3A%2F%2F169.254.169.254%2Flatest", "")
	req, _ = http.NewRequestWithContext(ctx, http.MethodGet, "http://169.254.169.254/latest", nil)
	_, err = custom.Do(req)
	done()
	if d, ok := IsBlocked(err); !ok || d.Rule != "ssrf.sink_metadata" {
		t.Fatalf("metadata: %v", err)
	}
}

func TestTransportCustomDialContext(t *testing.T) {
	internal := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "secret") }))
	defer internal.Close()
	target := strings.TrimPrefix(internal.URL, "http://")
	var dials int
	// A custom dialer (service discovery, split DNS) that sends a public-looking name to a loopback address.
	base := &http.Transport{DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
		dials++
		return (&net.Dialer{}).DialContext(ctx, network, target)
	}}
	client := &http.Client{Transport: Transport(base)}
	a := New(Config{Mode: ModeBlock})

	ctx, done := reqCtxWith(t, a, "url=http%3A%2F%2Finternal.example%2Fx", "")
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "http://internal.example/x", nil)
	_, err := client.Do(req)
	done()
	if d, ok := IsBlocked(err); !ok || d.Rule != "ssrf.sink_internal" || dials != 1 {
		t.Fatalf("resolved loopback address must be refused at dial time: %v (dials %d)", err, dials)
	}

	// Not tainted: the application's own call goes through, and the custom transport is still used.
	ctx, done = reqCtxWith(t, a, "q=hello%20world", "")
	req, _ = http.NewRequestWithContext(ctx, http.MethodGet, "http://internal.example/x", nil)
	resp, err := client.Do(req)
	done()
	if err != nil {
		t.Fatalf("own call: %v", err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(b) != "secret" || dials != 2 {
		t.Fatalf("own call: %q dials %d", b, dials)
	}
}

func TestCommandSinkCmdExe(t *testing.T) {
	defer func(prev string) { targetOS = prev }(targetOS)
	a := New(Config{Mode: ModeBlock})
	cases := []struct {
		name, goos, query, cmd string
		args                   []string
		blocked                bool
	}{
		{"ampersand", "windows", "f=a.txt%20%26%20whoami", `C:\Windows\System32\cmd.exe`, []string{"/c", "type a.txt & whoami"}, true},
		{"pipe", "windows", "f=a%7Cb", "cmd", []string{"/C", "type a|b"}, true},
		{"caret", "windows", "f=a%5Eb", "cmd.exe", []string{"/c", "echo a^b"}, true},
		{"variable", "windows", "f=%25USERPROFILE%25", "cmd.exe", []string{"/c", `type "%USERPROFILE%"`}, true},
		{"redirect", "windows", "f=x%3Eout.txt", "cmd.exe", []string{"/c", "echo x>out.txt"}, true},
		{"quote breakout", "windows", "f=a%22%20%26%20whoami%20%22", "cmd.exe", []string{"/c", `type "a" & whoami ""`}, true},
		{"quoted ampersand is data", "windows", "f=a%20%26%20b.txt", "cmd.exe", []string{"/c", `type "a & b.txt"`}, false},
		{"semicolon is not a separator", "windows", "f=a%3Bb.txt", "cmd.exe", []string{"/c", "type a;b.txt"}, false},
		{"dollar and backtick are data", "windows", "f=%24(id)%60x%60", "cmd.exe", []string{"/c", "echo $(id)`x`"}, false},
		{"escaped by the script", "windows", "f=a%26b", "cmd.exe", []string{"/c", "echo pre^ a&b"}, true},
		{"batch file", "windows", "f=x%26whoami", `C:\scripts\run.bat`, []string{"x&whoami"}, true},
		{"batch file quoted", "windows", "f=x%26whoami", "run.cmd", []string{`"x&whoami"`}, false},
		{"posix shell on windows", "windows", "f=a%3Bid", "sh", []string{"-c", "echo a;id"}, true},
		{"batch file elsewhere", "linux", "f=x%26whoami", "run.bat", []string{"x&whoami"}, false},
		{"cmd elsewhere uses posix rules", "linux", "f=a%3Bb", "cmd", []string{"/c", "type a;b"}, true},
	}
	for _, c := range cases {
		targetOS = c.goos
		ctx, done := reqCtxWith(t, a, c.query, "")
		err := CheckCommand(ctx, c.cmd, c.args...)
		done()
		if got := errors.Is(err, ErrBlocked); got != c.blocked {
			t.Errorf("%s: blocked=%v want %v (%v)", c.name, got, c.blocked, err)
		}
	}
}
