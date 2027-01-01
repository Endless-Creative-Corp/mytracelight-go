package rasp

import (
	"context"
	"fmt"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/Endless-Creative-Corp/mytracelight-go"
)

// Mode decides what happens when a rule fires.
type Mode uint8

const (
	// ModeMonitor reports detections and lets the request through. It is the zero value.
	ModeMonitor Mode = iota
	// ModeBlock reports detections and rejects the request (403 JSON) or the sink call (ErrBlocked).
	ModeBlock
	// ModeOff disables detection.
	ModeOff
)

func (m Mode) String() string {
	switch m {
	case ModeBlock:
		return "block"
	case ModeOff:
		return "off"
	default:
		return "monitor"
	}
}

// ParseMode parses "off", "monitor" or "block".
func ParseMode(s string) (Mode, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "monitor", "report", "":
		return ModeMonitor, nil
	case "block":
		return ModeBlock, nil
	case "off", "disabled":
		return ModeOff, nil
	}
	return ModeMonitor, fmt.Errorf("rasp: unknown mode %q", s)
}

func (m Mode) MarshalText() ([]byte, error) { return []byte(m.String()), nil }

func (m *Mode) UnmarshalText(b []byte) error {
	v, err := ParseMode(string(b))
	if err != nil {
		return err
	}
	*m = v
	return nil
}

// Category groups rules. The values match the categories of the server's AppSec module.
type Category string

const (
	CategorySQLi              Category = "sqli"
	CategoryXSS               Category = "xss"
	CategoryPathTraversal     Category = "path_traversal"
	CategoryCmdInjection      Category = "cmd_injection"
	CategorySSRF              Category = "ssrf"
	CategoryJNDI              Category = "jndi"
	CategoryTemplateInjection Category = "template_injection"
	CategoryXXE               Category = "xxe"
	CategoryScanner           Category = "scanner"
	// CategoryDecoy covers the use of Config.Decoys.
	CategoryDecoy Category = "decoy"
)

var allCategories = [...]Category{
	CategorySQLi, CategoryXSS, CategoryPathTraversal, CategoryCmdInjection, CategorySSRF,
	CategoryJNDI, CategoryTemplateInjection, CategoryXXE, CategoryScanner, CategoryDecoy,
}

const numCategories = len(allCategories)

func categoryIndex(c Category) int {
	for i, x := range allCategories {
		if x == c {
			return i
		}
	}
	return -1
}

// Categories lists every rule category.
func Categories() []Category { return append([]Category(nil), allCategories[:]...) }

// SSRFPolicy decides when the outbound HTTP sink checks the destination.
type SSRFPolicy uint8

const (
	// SSRFTainted checks outbound requests whose host came from input of the current request.
	SSRFTainted SSRFPolicy = iota
	// SSRFAlways checks every outbound request made through Transport.
	SSRFAlways
)

func (p SSRFPolicy) MarshalText() ([]byte, error) {
	if p == SSRFAlways {
		return []byte("always"), nil
	}
	return []byte("tainted"), nil
}

func (p *SSRFPolicy) UnmarshalText(b []byte) error {
	switch strings.ToLower(string(b)) {
	case "always":
		*p = SSRFAlways
	case "tainted", "":
		*p = SSRFTainted
	default:
		return fmt.Errorf("rasp: unknown ssrf policy %q", b)
	}
	return nil
}

// AllowRule suppresses detections. Every non-empty field must match. An entry with only Route and/or IP
// skips inspection of matching requests entirely.
type AllowRule struct {
	// Route is an exact path, or a prefix when it ends with "*" ("/blog/*").
	Route string `json:"route,omitempty"`
	// Method restricts the entry to one HTTP method.
	Method string `json:"method,omitempty"`
	// IP is a client address or CIDR ("10.0.0.0/8").
	IP string `json:"ip,omitempty"`
	// Param is "location:name" ("json:post.body", "query:q", "header:referer") or a bare name matching any
	// location. A trailing "*" matches a prefix ("json:post.*").
	Param string `json:"param,omitempty"`
	// Categories and Rules restrict the entry to some detections; empty means all.
	Categories []Category `json:"categories,omitempty"`
	Rules      []string   `json:"rules,omitempty"`
	// IncludeSinks also applies the entry to sink checks (SQL, exec, file, outbound HTTP). By default an
	// allowlisted parameter is not reported by request inspection but still guarded at the sinks.
	IncludeSinks bool `json:"includeSinks,omitempty"`
}

// RemoteConfig enables polling of rules and modes from the MyTraceLight server.
type RemoteConfig struct {
	// Org and Project are the organization and project slugs (or the numeric project id).
	Org     string
	Project string
	// Interval between polls, default 60s.
	Interval time.Duration
	// DSN authenticates the request; defaults to the DSN of the current hub's client.
	DSN string
	// Client defaults to a client with a 10s timeout.
	Client *http.Client
}

// Config configures an Agent. The zero value monitors every category.
type Config struct {
	// Mode applies to every category without an entry in Categories.
	Mode       Mode
	Categories map[Category]Mode
	// DisabledRules turns off single rules by id ("xss.dom_sink").
	DisabledRules []string
	Allowlist     []AllowRule
	// MaxBodyBytes bounds body inspection (default 64 KiB); a negative value disables it.
	MaxBodyBytes int
	// InspectHeaders get the full rule set (lowercase names). Default: referer, x-forwarded-host,
	// x-original-url, x-rewrite-url. Every other header except credentials is checked for Log4Shell and
	// Shellshock only, and User-Agent for scanners.
	InspectHeaders []string
	// ClientIPHeader names a header carrying the client address (first entry), e.g. "X-Forwarded-For".
	// Only set it behind a proxy that overwrites the header.
	ClientIPHeader string
	SSRF           SSRFPolicy
	// Decoys are hashed when the Agent is created; the plain values are not kept. At most 500 of each kind are
	// used. Decoys set on the server replace them.
	Decoys *Decoys
	// ReportsPerMinute and ReportBurst bound the events sent to MyTraceLight (defaults 60 and 20).
	// Detection and blocking are never rate limited.
	ReportsPerMinute int
	ReportBurst      int
	// DedupeWindow sends one event per rule, route and parameter in the window (default 30s); the number
	// of suppressed hits is carried by the next event.
	DedupeWindow time.Duration
	// BlockStatus is the response status of blocked requests (default 403).
	BlockStatus int
	Remote      *RemoteConfig
	// Hub receives the events; default: the hub of the request context, else the current hub.
	Hub *mytracelight.Hub
	// OnDetection is called synchronously for every detection, including rate-limited ones.
	OnDetection func(ctx context.Context, d Detection)

	decoys *decoySet
}

func (c *Config) hashDecoys() {
	c.decoys, c.Decoys = c.Decoys.hash(), nil
}

var defaultInspectHeaders = []string{"referer", "x-forwarded-host", "x-original-url", "x-rewrite-url"}

// credentialHeaders are never inspected or stored.
var credentialHeaders = []string{"authorization", "proxy-authorization", "cookie", "x-api-key", "x-auth-token", "x-csrf-token", "x-xsrf-token"}

type allowEntry struct {
	route        string
	prefix       bool
	method       string
	ip           netip.Prefix
	hasIP        bool
	paramLoc     string
	param        string
	paramPrefix  bool
	cats         [numCategories]bool
	anyCat       bool
	rules        []string
	includeSinks bool
	requestOnly  bool // only route/method/ip: skip the whole request
}

// state is the compiled, immutable effective configuration.
type state struct {
	modes          [numCategories]Mode
	allOff         bool
	disabled       []bool // by rule index
	allow          []allowEntry
	hasRequestSkip bool
	maxBody        int
	inspectHeaders []string
	clientIPHeader string
	ssrf           SSRFPolicy
	blockStatus    int
	decoys         *decoySet // nil when there is nothing to check
}

func compile(c *Config) *state {
	s := &state{maxBody: c.MaxBodyBytes, ssrf: c.SSRF, blockStatus: c.BlockStatus, clientIPHeader: c.ClientIPHeader}
	if s.maxBody == 0 {
		s.maxBody = 64 << 10
	}
	if s.blockStatus == 0 {
		s.blockStatus = http.StatusForbidden
	}
	s.allOff = true
	for i, cat := range allCategories {
		m := c.Mode
		if v, ok := c.Categories[cat]; ok {
			m = v
		}
		s.modes[i] = m
		if m == ModeOff || (cat == CategoryDecoy && c.decoys.empty()) {
			continue
		}
		s.allOff = false
		if cat == CategoryDecoy {
			s.decoys = c.decoys
		}
	}
	s.disabled = make([]bool, len(rules))
	for _, id := range c.DisabledRules {
		for i := range rules {
			if rules[i].ID == id {
				s.disabled[i] = true
			}
		}
	}
	if c.InspectHeaders == nil {
		s.inspectHeaders = defaultInspectHeaders
	} else {
		for _, h := range c.InspectHeaders {
			s.inspectHeaders = append(s.inspectHeaders, strings.ToLower(h))
		}
	}
	for _, a := range c.Allowlist {
		e := allowEntry{method: strings.ToUpper(a.Method), includeSinks: a.IncludeSinks, rules: a.Rules}
		e.route, e.prefix = strings.CutSuffix(a.Route, "*")
		if a.IP != "" {
			if p, err := netip.ParsePrefix(a.IP); err == nil {
				e.ip, e.hasIP = p.Masked(), true
			} else if ip, err := netip.ParseAddr(a.IP); err == nil {
				e.ip, e.hasIP = netip.PrefixFrom(ip.Unmap(), ip.Unmap().BitLen()), true
			} else {
				continue
			}
		}
		if a.Param != "" {
			p := strings.ToLower(a.Param)
			if loc, name, ok := strings.Cut(p, ":"); ok && validLocation(loc) {
				e.paramLoc, p = loc, name
			}
			e.param, e.paramPrefix = strings.CutSuffix(p, "*")
		}
		e.anyCat = len(a.Categories) == 0
		for _, cat := range a.Categories {
			if i := categoryIndex(cat); i >= 0 {
				e.cats[i] = true
			}
		}
		e.requestOnly = a.Param == "" && e.anyCat && len(a.Rules) == 0
		if e.requestOnly {
			s.hasRequestSkip = true
		}
		s.allow = append(s.allow, e)
	}
	return s
}

func validLocation(l string) bool {
	switch l {
	case "query", "path", "header", "cookie", "form", "json", "body":
		return true
	}
	return false
}

func (e *allowEntry) matchRequest(method, route string, ip netip.Addr) bool {
	if e.method != "" && !strings.EqualFold(e.method, method) {
		return false
	}
	if e.prefix {
		if !strings.HasPrefix(route, e.route) {
			return false
		}
	} else if e.route != "" && route != e.route {
		return false
	}
	if e.hasIP && (!ip.IsValid() || !e.ip.Contains(ip.Unmap())) {
		return false
	}
	return true
}

func (e *allowEntry) matchDetection(rule int, loc Location, param string, sink bool) bool {
	if sink && !e.includeSinks {
		return false
	}
	r := &rules[rule]
	if !e.anyCat && !e.cats[r.cat] {
		return false
	}
	if len(e.rules) > 0 {
		found := false
		for _, id := range e.rules {
			if id == r.ID {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	if e.param != "" || e.paramLoc != "" {
		if e.paramLoc != "" && e.paramLoc != string(loc) {
			return false
		}
		if e.paramPrefix {
			if !hasPrefixFold(param, e.param) {
				return false
			}
		} else if !strings.EqualFold(param, e.param) {
			return false
		}
	}
	return true
}

func hasPrefixFold(s, prefix string) bool {
	return len(s) >= len(prefix) && strings.EqualFold(s[:len(prefix)], prefix)
}

// skipRequest reports whether an allowlist entry without parameter or category exempts the request.
func (s *state) skipRequest(method, route string, ip netip.Addr) bool {
	if !s.hasRequestSkip {
		return false
	}
	for i := range s.allow {
		if s.allow[i].requestOnly && s.allow[i].matchRequest(method, route, ip) {
			return true
		}
	}
	return false
}

func (s *state) allowed(rule int, loc Location, param, method, route string, ip netip.Addr, sink bool) bool {
	for i := range s.allow {
		e := &s.allow[i]
		if e.requestOnly && !sink {
			continue
		}
		if e.matchRequest(method, route, ip) && e.matchDetection(rule, loc, param, sink) {
			return true
		}
	}
	return false
}

func (s *state) mode(rule int) Mode {
	if s.disabled[rule] {
		return ModeOff
	}
	return s.modes[rules[rule].cat]
}
