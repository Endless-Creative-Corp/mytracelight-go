package rasp

import (
	"context"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
)

// ---------------------------------------------------------------- os/exec

var shells = []string{"sh", "bash", "zsh", "dash", "ksh", "ash", "busybox", "cmd", "cmd.exe", "powershell", "powershell.exe", "pwsh", "pwsh.exe"}

func isShell(name string) bool {
	base := strings.ToLower(filepath.Base(name))
	for _, s := range shells {
		if base == s {
			return true
		}
	}
	return false
}

// shellScript returns the script argument of `sh -c script`, `cmd /c script`, `powershell -Command script`.
func shellScript(args []string) (string, bool) {
	for i, a := range args {
		switch strings.ToLower(a) {
		case "-c", "/c", "/k", "-command", "-encodedcommand":
			if i+1 < len(args) {
				return strings.Join(args[i+1:], " "), true
			}
		}
	}
	return "", false
}

const shellMeta = ";|&`$()<>\n\r"

// targetOS selects the quoting rules of the command sink (cmd.exe on Windows); tests override it.
var targetOS = runtime.GOOS

// usesCmdRules reports whether a command is parsed by cmd.exe: cmd itself, or a batch file (which Windows
// runs through cmd.exe with the arguments as its command line).
func usesCmdRules(name string) bool {
	if targetOS != "windows" {
		return false
	}
	base := strings.ToLower(name[strings.LastIndexAny(name, `/\`)+1:])
	return base == "cmd" || base == "cmd.exe" || strings.HasSuffix(base, ".bat") || strings.HasSuffix(base, ".cmd")
}

// cmdBreakout is shellBreakout for cmd.exe: & | < > ^ are special outside double quotes, % (variable
// expansion), a double quote and line breaks anywhere; '^' escapes the next character and single quotes
// and backslashes are ordinary.
func cmdBreakout(script string, s, e int) bool {
	inQuote := false
	for i := 0; i < e && i < len(script); i++ {
		c := script[i]
		in := i >= s
		switch {
		case c == '"':
			if in {
				return true
			}
			inQuote = !inQuote
		case in && (c == '%' || c == '\n' || c == '\r'):
			return true
		case inQuote:
		case in && strings.IndexByte("&|<>^", c) >= 0:
			return true
		case c == '^':
			i++
		}
	}
	return false
}

// shellBreakout reports whether the occurrence [s, e) of an input in a POSIX shell script escapes its quoting:
// a metacharacter outside quotes, a closing quote, or an expansion inside double quotes.
func shellBreakout(script string, s, e int) bool {
	inSingle, inDouble := false, false
	for i := 0; i < e && i < len(script); i++ {
		c := script[i]
		in := i >= s
		switch {
		case inSingle:
			if c == '\'' {
				if in {
					return true
				}
				inSingle = false
			}
		case inDouble:
			if in && (c == '"' || c == '`' || c == '$') {
				return true
			}
			if c == '"' {
				inDouble = false
			} else if c == '\\' {
				i++
			}
		default:
			if in && strings.IndexByte(shellMeta, c) >= 0 {
				return true
			}
			switch c {
			case '\'':
				inSingle = true
			case '"':
				inDouble = true
			case '\\':
				i++
			}
		}
	}
	return false
}

// CheckCommand checks a command about to run against the inputs of the current request: input reaching a
// shell script with metacharacters, input naming the binary, or input passed as an option ("-o...").
func CheckCommand(ctx context.Context, name string, args ...string) error {
	a, r := agentFor(ctx)
	if r == nil || len(r.inputs) == 0 {
		return nil
	}
	script, shell := "", false
	cmdRules := usesCmdRules(name)
	if isShell(name) {
		script, shell = shellScript(args)
	} else if cmdRules {
		script, shell = strings.Join(args, " "), true
	}
	breakout := shellBreakout
	if cmdRules {
		breakout = cmdBreakout
	}
	for i := range r.inputs {
		v := r.inputValue(i)
		if v == "" {
			continue
		}
		if name == v {
			if handled, err := a.sinkCheck(ctx, r, rSinkBinary, r.taint(i), sample(v, 0, len(v)), "exec"); handled {
				return err
			}
		}
		if shell {
			off := 0
			for n := 0; n < 16; n++ {
				k := strings.Index(script[off:], v)
				if k < 0 {
					break
				}
				s := off + k
				if breakout(script, s, s+len(v)) {
					if handled, err := a.sinkCheck(ctx, r, rSinkShell, r.taint(i), sample(script, s, s+len(v)), "exec"); handled {
						return err
					}
					break
				}
				off = s + 1
			}
			continue
		}
		for _, arg := range args {
			if arg == v && len(v) > 1 && v[0] == '-' && (isLetter(v[1]) || (v[1] == '-' && len(v) > 2)) {
				if handled, err := a.sinkCheck(ctx, r, rSinkArgument, r.taint(i), sample(v, 0, len(v)), "exec"); handled {
					return err
				}
				break
			}
		}
	}
	return nil
}

// Command is exec.CommandContext after CheckCommand. In block mode it returns a nil Cmd and an error
// matching ErrBlocked.
func Command(ctx context.Context, name string, args ...string) (*exec.Cmd, error) {
	if err := CheckCommand(ctx, name, args...); err != nil {
		return nil, err
	}
	return exec.CommandContext(ctx, name, args...), nil
}

// ---------------------------------------------------------------- files

// CheckPath returns the cleaned path of name under base. A path that leaves base (traversal, absolute
// escape) or contains a NUL byte is a detection whether or not it came from the request; Param names the
// request input it contains, if any. An empty base only checks for NUL bytes and tainted ".." segments.
func CheckPath(ctx context.Context, base, name string) (string, error) {
	a, r := agentFor(ctx)
	if strings.IndexByte(name, 0) >= 0 {
		hasNull := func(v string) bool { return strings.IndexByte(v, 0) >= 0 }
		if _, err := a.sinkCheck(ctx, r, rSinkPathNull, taintsOf(r, name, hasNull), sample(name, 0, len(name)), "file"); err != nil {
			return "", err
		}
	}
	if base == "" {
		if taints := taintsOf(r, name, leavesDir); len(taints) > 0 && hasDotDot(name) {
			if _, err := a.sinkCheck(ctx, r, rSinkPathEscape, taints, sample(name, 0, len(name)), "file"); err != nil {
				return "", err
			}
		}
		return filepath.Clean(name), nil
	}
	root := filepath.Clean(base)
	full := filepath.Join(root, name)
	rel, err := filepath.Rel(root, full)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.VolumeName(name) != "" {
		if _, err := a.sinkCheck(ctx, r, rSinkPathEscape, taintsOf(r, name, leavesDir), sample(name, 0, len(name)), "file"); err != nil {
			return "", err
		}
	}
	return full, nil
}

func hasDotDot(p string) bool {
	for _, seg := range strings.FieldsFunc(p, func(r rune) bool { return r == '/' || r == '\\' }) {
		if seg == ".." {
			return true
		}
	}
	return false
}

func leavesDir(v string) bool { return strings.Contains(v, "..") || filepath.VolumeName(v) != "" }

func (r *Request) taint(i int) []taint { return []taint{{r.inputs[i].loc, r.inputName(i)}} }

// taintsOf returns the request inputs contained in s: the longest, then the others that are malicious by
// themselves, which must not hide behind an allowlisted one.
func taintsOf(r *Request, s string, malicious func(v string) bool) []taint {
	if r == nil {
		return nil
	}
	best := -1
	var others []int
	for i := range r.inputs {
		v := r.inputValue(i)
		if len(v) < 2 || !strings.Contains(s, v) {
			continue
		}
		if best < 0 || len(v) > len(r.inputValue(best)) {
			best = i
		}
		if malicious(v) {
			others = append(others, i)
		}
	}
	if best < 0 {
		return nil
	}
	out := r.taint(best)
	for _, i := range others {
		if i != best {
			out = append(out, r.taint(i)...)
		}
	}
	return out
}

// Open opens name under base after CheckPath. When base is set the file is opened through os.Root, which
// also refuses symlinks leading out of base.
func Open(ctx context.Context, base, name string) (*os.File, error) {
	return OpenFile(ctx, base, name, os.O_RDONLY, 0)
}

// OpenFile is os.OpenFile under base after CheckPath.
func OpenFile(ctx context.Context, base, name string, flag int, perm os.FileMode) (*os.File, error) {
	full, err := CheckPath(ctx, base, name)
	if err != nil {
		return nil, err
	}
	if base == "" {
		return os.OpenFile(full, flag, perm)
	}
	rel, err := filepath.Rel(filepath.Clean(base), full)
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return root.OpenFile(rel, flag, perm)
}

// ---------------------------------------------------------------- outbound HTTP

type outboundKey struct{}

type outbound struct {
	host   string
	taints []taint
	url    string
}

// Transport wraps base (http.DefaultTransport's settings when nil) to refuse requests to internal addresses
// (loopback, private, link-local, cloud metadata) when the URL's host came from the current request's input,
// or always with Config.SSRF = SSRFAlways. The resolved address is checked when the connection is made, which
// also stops DNS names pointing inside (and DNS rebinding), when base is nil or an *http.Transport: a clone of
// it is used, with its DialContext/DialTLSContext wrapped to check the connected address before any byte of
// the request is sent (connections to a proxy are not checked). Any other RoundTripper only gets the URL
// check: IP literals and well-known local names.
func Transport(base http.RoundTripper) http.RoundTripper {
	if base == nil {
		t := http.DefaultTransport.(*http.Transport).Clone()
		d := WrapDialer(&net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second})
		t.DialContext = d.DialContext
		return &transport{base: t, dialChecks: true}
	}
	if ht, ok := base.(*http.Transport); ok {
		t := ht.Clone()
		switch {
		case t.DialContext != nil:
			t.DialContext = checkedDial(t.DialContext)
		case t.Dial != nil: //nolint:staticcheck // honour the deprecated hook when it is the one set
			dial := t.Dial //nolint:staticcheck
			t.DialContext = checkedDial(func(_ context.Context, network, addr string) (net.Conn, error) { return dial(network, addr) })
			t.Dial = nil //nolint:staticcheck
		default:
			t.DialContext = WrapDialer(&net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}).DialContext
		}
		if t.DialTLSContext != nil {
			t.DialTLSContext = checkedDial(t.DialTLSContext)
		} else if t.DialTLS != nil { //nolint:staticcheck
			dial := t.DialTLS //nolint:staticcheck
			t.DialTLSContext = checkedDial(func(_ context.Context, network, addr string) (net.Conn, error) { return dial(network, addr) })
			t.DialTLS = nil //nolint:staticcheck
		}
		return &transport{base: t, dialChecks: true}
	}
	return &transport{base: base}
}

// checkedDial wraps a custom dial function: the address is only known once it has connected, so the check
// runs on the connection's remote address and closes it when refused.
func checkedDial(dial func(ctx context.Context, network, addr string) (net.Conn, error)) func(context.Context, string, string) (net.Conn, error) {
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		c, err := dial(ctx, network, addr)
		if err != nil {
			return nil, err
		}
		o, _ := ctx.Value(outboundKey{}).(*outbound)
		if o == nil {
			return c, nil
		}
		if h, _, _ := net.SplitHostPort(addr); !strings.EqualFold(strings.Trim(h, "[]"), o.host) {
			return c, nil // a proxy
		}
		ra := c.RemoteAddr()
		if ra == nil {
			return c, nil
		}
		ap, err := netip.ParseAddrPort(ra.String())
		if err != nil {
			return c, nil
		}
		if err := checkDial(ctx, o, netip.AddrPortFrom(ap.Addr().Unmap(), ap.Port()).String()); err != nil {
			_ = c.Close()
			return nil, err
		}
		return c, nil
	}
}

type transport struct {
	base       http.RoundTripper
	dialChecks bool
}

func (t *transport) RoundTrip(req *http.Request) (*http.Response, error) {
	ctx := req.Context()
	a, r := agentFor(ctx)
	st := a.st.Load()
	host := req.URL.Hostname()
	taints := hostTaints(r, host)
	if len(taints) == 0 && st.ssrf != SSRFAlways {
		return t.base.RoundTrip(req)
	}
	if internal, meta := classifyHost(host); internal {
		rule := rSinkSSRFInternal
		if meta {
			rule = rSinkSSRFMetadata
		}
		if _, err := a.sinkCheck(ctx, r, rule, taints, sample(req.URL.String(), 0, len(req.URL.String())), "http"); err != nil {
			return nil, err
		}
		return t.base.RoundTrip(req)
	}
	if t.dialChecks {
		req = req.WithContext(context.WithValue(ctx, outboundKey{}, &outbound{host: host, taints: taints, url: req.URL.String()}))
	}
	return t.base.RoundTrip(req)
}

// WrapDialer installs the outbound address check on d (for custom transports): connections made for
// requests sent through Transport are refused when the resolved address is internal.
func WrapDialer(d *net.Dialer) *net.Dialer {
	prev := d.ControlContext
	d.ControlContext = func(ctx context.Context, network, address string, c syscall.RawConn) error {
		if o, _ := ctx.Value(outboundKey{}).(*outbound); o != nil {
			if err := checkDial(ctx, o, address); err != nil {
				return err
			}
		}
		if prev != nil {
			return prev(ctx, network, address, c)
		}
		return nil
	}
	return d
}

func checkDial(ctx context.Context, o *outbound, address string) error {
	ap, err := netip.ParseAddrPort(address)
	if err != nil {
		return nil
	}
	ip := ap.Addr()
	if !IsInternalIP(ip) && !isMetadataIP(ip) {
		return nil
	}
	a, r := agentFor(ctx)
	rule := rSinkSSRFInternal
	if isMetadataIP(ip) {
		rule = rSinkSSRFMetadata
	}
	s := o.url + " -> " + ip.String()
	smp := sample(s, 0, len(s))
	_, err = a.sinkCheck(ctx, r, rule, o.taints, smp, "http")
	return err
}

// hostTaints returns the request inputs an outbound host came from: inputs containing the host
// ("http://169.254.169.254/...") or dotted inputs contained in the host ("evil.example").
func hostTaints(r *Request, host string) []taint {
	if r == nil || host == "" {
		return nil
	}
	var out []taint
	for i := range r.inputs {
		v := r.inputValue(i)
		if containsFold(v, host) || (len(v) >= 4 && strings.ContainsAny(v, ".:") && containsFold(host, v)) {
			out = append(out, r.taint(i)...)
		}
	}
	return out
}

func containsFold(s, sub string) bool {
	if len(sub) == 0 || len(sub) > len(s) {
		return len(sub) == 0
	}
	for i := 0; i+len(sub) <= len(s); i++ {
		if strings.EqualFold(s[i:i+len(sub)], sub) {
			return true
		}
	}
	return false
}
