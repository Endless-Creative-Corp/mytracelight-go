package rasp

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"strings"
)

// Decoys are paths and credentials that no legitimate client uses: any use of one is an attack.
type Decoys struct {
	// Paths are request paths ("/internal/backup"), compared without case, query and trailing slashes.
	Paths []string
	// Values are credentials of 16 to 256 bytes, looked for in the Authorization, X-Api-Key and X-Auth-Token
	// headers and in query, form, JSON and cookie values.
	Values []string
}

const (
	maxDecoys       = 500
	minDecoyValue   = 16
	maxDecoyValue   = 256
	maxDecoyChecks  = 200
	decoySampleText = "[decoy credential]"
)

type decoyHash [sha256.Size]byte

// decoySet holds hashes only: the remote ones come from an endpoint that anyone with the public DSN can read.
type decoySet struct {
	paths, values map[decoyHash]struct{}
}

func (s *decoySet) empty() bool { return s == nil || len(s.paths)+len(s.values) == 0 }

func hashDecoy(s string) decoyHash { return sha256.Sum256([]byte(s)) }

func normalizeDecoyPath(path string) string {
	path, _, _ = strings.Cut(path, "?")
	b := []byte(strings.TrimRight(strings.TrimSpace(path), "/"))
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}
	if len(b) == 0 {
		return "/"
	}
	return string(b)
}

// decoyValue returns the value as it is hashed, or false when it cannot be a decoy.
func decoyValue(s string) (string, bool) {
	s = strings.TrimSpace(s)
	return s, len(s) >= minDecoyValue && len(s) <= maxDecoyValue
}

func collectDecoys(in []string, hash func(string) (decoyHash, bool)) map[decoyHash]struct{} {
	out := make(map[decoyHash]struct{}, min(len(in), maxDecoys))
	for _, s := range in {
		if len(out) == maxDecoys {
			break
		}
		if h, ok := hash(s); ok {
			out[h] = struct{}{}
		}
	}
	return out
}

func (d *Decoys) hash() *decoySet {
	if d == nil {
		return nil
	}
	return &decoySet{
		paths: collectDecoys(d.Paths, func(s string) (decoyHash, bool) {
			return hashDecoy(normalizeDecoyPath(s)), strings.HasPrefix(strings.TrimSpace(s), "/")
		}),
		values: collectDecoys(d.Values, func(s string) (decoyHash, bool) {
			v, ok := decoyValue(s)
			return hashDecoy(v), ok
		}),
	}
}

// remoteDecoys decodes the hashes sent by the server. Malformed parts are ignored instead of failing the whole
// configuration; set is nil when nothing usable was sent.
type remoteDecoys struct{ set *decoySet }

func (d *remoteDecoys) UnmarshalJSON(b []byte) error {
	var doc map[string]json.RawMessage
	if json.Unmarshal(b, &doc) != nil || doc == nil {
		return nil
	}
	list := func(key string) map[decoyHash]struct{} {
		var raw []json.RawMessage
		_ = json.Unmarshal(doc[key], &raw)
		in := make([]string, 0, len(raw))
		for _, r := range raw {
			var s string
			if json.Unmarshal(r, &s) == nil {
				in = append(in, s)
			}
		}
		return collectDecoys(in, func(s string) (h decoyHash, ok bool) {
			if len(s) != hex.EncodedLen(len(h)) {
				return h, false
			}
			_, err := hex.Decode(h[:], []byte(s))
			return h, err == nil
		})
	}
	d.set = &decoySet{paths: list("paths"), values: list("values")}
	return nil
}

func (r *Request) checksDecoyValues() bool { return r.st.decoys != nil && len(r.st.decoys.values) > 0 }

func (r *Request) checkDecoyPath() {
	if r.st.decoys == nil || len(r.st.decoys.paths) == 0 {
		return
	}
	paths := []string{r.route}
	if needsDecode(r.route, false) {
		paths = append(paths, string(appendDecoded(nil, r.route, false)))
	}
	for _, p := range paths {
		h := hashDecoy(normalizeDecoyPath(p))
		if _, ok := r.st.decoys.paths[h]; ok {
			r.decoyHit(rDecoyPath, LocationPath, "path", sample(r.route, 0, len(r.route)), h)
			return
		}
	}
}

// isDecoyValue checks an input value. A decoy must not be given to the other rules, whose samples would show it.
func (r *Request) isDecoyValue(loc Location, name, value string) bool {
	if !r.checksDecoyValues() || r.decoyChecks >= maxDecoyChecks {
		return false
	}
	v, ok := decoyValue(value)
	if !ok {
		return false
	}
	r.decoyChecks++
	return r.matchDecoyValue(loc, name, v)
}

func (r *Request) matchDecoyValue(loc Location, name, value string) bool {
	h := hashDecoy(value)
	if _, ok := r.st.decoys.values[h]; !ok {
		return false
	}
	return r.decoyHit(rDecoyCredential, loc, name, decoySampleText, h)
}

// checkDecoyCredentials compares the credentials of a header with the decoys. They are only hashed, never kept.
func (r *Request) checkDecoyCredentials(name, value string) {
	if !r.checksDecoyValues() {
		return
	}
	check := func(v string) {
		if v, ok := decoyValue(v); ok {
			r.matchDecoyValue(LocationHeader, strings.ToLower(name), v)
		}
	}
	switch {
	case strings.EqualFold(name, "x-api-key"), strings.EqualFold(name, "x-auth-token"):
		check(value)
	case strings.EqualFold(name, "authorization"):
		scheme, credentials, _ := strings.Cut(strings.TrimSpace(value), " ")
		switch {
		case strings.EqualFold(scheme, "bearer"):
			check(credentials)
		case strings.EqualFold(scheme, "basic"):
			b, err := base64.RawStdEncoding.DecodeString(strings.TrimRight(strings.TrimSpace(credentials), "="))
			if err != nil {
				return
			}
			user, password, _ := strings.Cut(string(b), ":")
			check(user)
			check(password)
		}
	}
}

// decoyHit records a hit unless the rule is off or allowlisted, and reports whether the rule applies. The limit on
// the number of hits of a request does not count: otherwise noise in the request could hide the decoy.
func (r *Request) decoyHit(rule int, loc Location, name, smp string, h decoyHash) bool {
	if r.st.mode(rule) == ModeOff || r.st.allowed(rule, loc, name, r.method, r.route, r.ip, false) {
		return false
	}
	if !r.seen[rule] {
		r.seen[rule] = true
		// Deduplicated per decoy, not per route: these events bypass the rate limit, and the client chooses the route.
		key := rules[rule].ID + "|" + hex.EncodeToString(h[:])
		r.hits = append(r.hits, hit{rule: rule, loc: loc, param: strings.Clone(name), sample: smp, decoyKey: key})
	}
	return true
}
