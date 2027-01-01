package rasp

import (
	"strings"
	"unicode/utf8"
	"unsafe"
)

// b2s views b as a string without copying; b must not change while the string is used.
func b2s(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	return unsafe.String(unsafe.SliceData(b), len(b))
}

// isPlain reports a value made only of letters, digits, '_' and '-': no rule can match it and it cannot change
// the structure of a SQL statement, a shell command or a path, so it is neither scanned nor kept as taint.
func isPlain(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-') {
			return false
		}
	}
	return true
}

func unhex(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	}
	return 0, false
}

func hex4(s string) (rune, bool) {
	if len(s) < 4 {
		return 0, false
	}
	var r rune
	for i := 0; i < 4; i++ {
		v, ok := unhex(s[i])
		if !ok {
			return 0, false
		}
		r = r<<4 | rune(v)
	}
	return r, true
}

// appendDecoded appends s with %XX and %uXXXX decoded and, when plus is set, '+' as a space.
func appendDecoded(dst []byte, s string, plus bool) []byte {
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '%' && i+2 < len(s):
			if (s[i+1] == 'u' || s[i+1] == 'U') && i+5 < len(s) {
				if r, ok := hex4(s[i+2:]); ok {
					dst = utf8.AppendRune(dst, r)
					i += 5
					continue
				}
			}
			h, ok1 := unhex(s[i+1])
			l, ok2 := unhex(s[i+2])
			if ok1 && ok2 {
				dst = append(dst, h<<4|l)
				i += 2
				continue
			}
			dst = append(dst, c)
		case c == '+' && plus:
			dst = append(dst, ' ')
		default:
			dst = append(dst, c)
		}
	}
	return dst
}

func needsDecode(s string, plus bool) bool {
	return strings.IndexByte(s, '%') >= 0 || (plus && strings.IndexByte(s, '+') >= 0)
}

// normBuf holds the scratch buffers of one request's normalization.
type normBuf struct {
	a, b, c, d, e []byte
	src, out      string // percent-decoded input and result of the last run
}

// run returns the canonical form of s: percent-decoded twice (double encoding), JavaScript/JSON escapes
// (\uXXXX, \xXX) and HTML entities decoded, fullwidth forms folded to ASCII, ASCII lowercased, SQL inline comments
// replaced by a space (MySQL `/*!50000 ... */` keeps its content) and whitespace runs collapsed to one ' ' or
// '\n'. The result is valid until the next call.
func (n *normBuf) run(s string) string {
	src := s
	if needsDecode(src, false) {
		n.a = appendDecoded(n.a[:0], src, false)
		src = b2s(n.a)
		if strings.IndexByte(src, '%') >= 0 {
			n.b = appendDecoded(n.b[:0], src, false)
			src = b2s(n.b)
			n.a, n.b = n.b, n.a
		}
		n.b = canonical(n.b[:0], src)
		n.src, n.out = src, b2s(n.b)
		return n.out
	}
	n.a = canonical(n.a[:0], src)
	n.src, n.out = src, b2s(n.a)
	return n.out
}

// withComments returns the canonical form of the last input with the content of its comments, which run drops and
// which could hide a payload from the rules, or "" when that makes no difference.
func (n *normBuf) withComments() string {
	if !strings.Contains(n.src, "/*") {
		return ""
	}
	n.e = canonical(n.e[:0], markComments(n.src))
	if t := b2s(n.e); t != n.out {
		return t
	}
	return ""
}

type canonWriter struct {
	out []byte
}

func (w *canonWriter) byte(c byte) {
	switch c {
	case ' ', '\t', '\f', '\v', '\r', '\n':
		nl := c == '\n' || c == '\r'
		if l := len(w.out); l > 0 && (w.out[l-1] == ' ' || w.out[l-1] == '\n') {
			if nl {
				w.out[l-1] = '\n'
			}
			return
		}
		if nl {
			w.out = append(w.out, '\n')
		} else {
			w.out = append(w.out, ' ')
		}
		return
	}
	if c >= 'A' && c <= 'Z' {
		c += 'a' - 'A'
	}
	w.out = append(w.out, c)
}

func (w *canonWriter) rune(r rune) {
	if r >= 0xFF01 && r <= 0xFF5E { // fullwidth ASCII variants
		r -= 0xFEE0
	}
	switch r {
	case 0x2028, 0x2029, 0x85:
		r = '\n'
	case 0xA0, 0x2000, 0x2001, 0x2002, 0x2003, 0x2009, 0x200A, 0x3000:
		r = ' '
	case 0x200B, 0xFEFF: // zero-width space, BOM
		return
	}
	if r < utf8.RuneSelf {
		w.byte(byte(r))
		return
	}
	w.out = utf8.AppendRune(w.out, r)
}

var namedEntities = [...]struct {
	name string
	r    rune
}{
	{"lt", '<'}, {"gt", '>'}, {"quot", '"'}, {"apos", '\''}, {"amp", '&'}, {"nbsp", ' '}, {"colon", ':'},
	{"sol", '/'}, {"bsol", '\\'}, {"lpar", '('}, {"rpar", ')'}, {"semi", ';'}, {"tab", '\t'}, {"newline", '\n'},
	{"lsqb", '['}, {"rsqb", ']'}, {"lbrace", '{'}, {"rbrace", '}'}, {"dollar", '$'}, {"period", '.'},
	{"equals", '='}, {"num", '#'}, {"excl", '!'}, {"grave", '`'}, {"vert", '|'}, {"ast", '*'},
}

// entity decodes an HTML entity at s[0] == '&' and returns the rune and its length.
func entity(s string) (rune, int) {
	if len(s) < 3 {
		return 0, 0
	}
	if s[1] == '#' {
		i := 2
		base := rune(10)
		if i < len(s) && (s[i] == 'x' || s[i] == 'X') {
			base = 16
			i++
		}
		start := i
		var r rune
		for i < len(s) && i-start < 8 {
			v, ok := unhex(s[i])
			if !ok || (base == 10 && v > 9) {
				break
			}
			r = r*base + rune(v)
			i++
		}
		if i == start || r > utf8.MaxRune {
			return 0, 0
		}
		if i < len(s) && s[i] == ';' {
			i++
		}
		return r, i
	}
	end := strings.IndexByte(s[1:min(len(s), 10)], ';')
	if end < 0 {
		return 0, 0
	}
	name := s[1 : 1+end]
	for _, e := range namedEntities {
		if strings.EqualFold(name, e.name) {
			return e.r, end + 2
		}
	}
	return 0, 0
}

// commentMark replaces the delimiters of a comment. No rule skips the control character, so none can match across
// it: a quote before the comment and its text do not belong together.
const commentMark = " \x1f "

// markComments keeps the content of comments and marks where they were. Empty comments become a space; MySQL
// executable comments are left to canonical.
func markComments(s string) string {
	var out strings.Builder
	for {
		i := strings.Index(s, "/*")
		if i < 0 {
			out.WriteString(s)
			return out.String()
		}
		out.WriteString(s[:i])
		s = s[i+2:]
		if strings.HasPrefix(s, "!") {
			out.WriteString("/*")
			continue
		}
		content, rest, _ := strings.Cut(s, "*/")
		s = rest
		if strings.TrimSpace(content) == "" {
			out.WriteByte(' ')
			continue
		}
		out.WriteString(commentMark)
		out.WriteString(strings.ReplaceAll(content, "/*", commentMark))
		out.WriteString(commentMark)
	}
}

func canonical(dst []byte, s string) []byte {
	w := canonWriter{out: dst}
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c == '\\' && i+1 < len(s) && (s[i+1] == 'u' || s[i+1] == 'U'):
			if r, ok := hex4(s[i+2:]); ok {
				w.rune(r)
				i += 6
				continue
			}
		case c == '\\' && i+3 < len(s) && (s[i+1] == 'x' || s[i+1] == 'X'):
			h, ok1 := unhex(s[i+2])
			l, ok2 := unhex(s[i+3])
			if ok1 && ok2 {
				w.rune(rune(h<<4 | l))
				i += 4
				continue
			}
		case c == '&':
			if r, n := entity(s[i:]); n > 0 {
				w.rune(r)
				i += n
				continue
			}
		case c == '/' && i+1 < len(s) && s[i+1] == '*':
			if i+2 < len(s) && s[i+2] == '!' {
				// MySQL executable comment: drop the markers and the version, keep the content.
				j := i + 3
				for j < len(s) && s[j] >= '0' && s[j] <= '9' {
					j++
				}
				w.byte(' ')
				i = j
				continue
			}
			w.byte(' ')
			end := strings.Index(s[i+2:], "*/")
			if end < 0 {
				return w.out
			}
			i += end + 4
			continue
		case c == '*' && i+1 < len(s) && s[i+1] == '/':
			w.byte(' ')
			i += 2
			continue
		}
		if c < utf8.RuneSelf {
			w.byte(c)
			i++
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		w.rune(r)
		i += size
	}
	return w.out
}

// ---------------------------------------------------------------- samples

const (
	sampleContext = 40
	sampleMax     = 160
)

// sample returns the match with a little context, without emails, long tokens or long digit runs, truncated.
// It allocates and is only called for detections.
func sample(text string, start, end int) string {
	a := max(start-sampleContext, 0)
	for a > 0 && !utf8.RuneStart(text[a]) {
		a--
	}
	b := min(end+sampleContext, len(text))
	for b < len(text) && !utf8.RuneStart(text[b]) {
		b++
	}
	// Widen to whole words so that redaction sees complete emails and tokens.
	for a > 0 && isWordChar(text[a-1]) {
		a--
	}
	for b < len(text) && isWordChar(text[b]) {
		b++
	}
	return redact(text[a:b], a > 0, b < len(text))
}

func redact(s string, cutLeft, cutRight bool) string {
	var out strings.Builder
	out.Grow(len(s) + 8)
	if cutLeft {
		out.WriteString("…")
	}
	n := 0
	for i := 0; i < len(s) && n < sampleMax; {
		c := s[i]
		if isTokenChar(c) {
			j := i
			for j < len(s) && (isTokenChar(s[j]) || s[j] == '.' || s[j] == '@' || s[j] == '%' || s[j] == '+') {
				j++
			}
			word := s[i:j]
			switch at := strings.IndexByte(word, '@'); {
			case at > 0 && strings.IndexByte(word[at:], '.') > 0:
				out.WriteString("***@***")
			default:
				writeMaskedWord(&out, word)
			}
			n += j - i
			i = j
			continue
		}
		if c < 0x20 || c == 0x7f {
			out.WriteByte(' ')
		} else {
			out.WriteByte(c)
		}
		n++
		i++
	}
	if cutRight || len(s) > n {
		out.WriteString("…")
	}
	return out.String()
}

func isWordChar(c byte) bool {
	return isTokenChar(c) || c == '.' || c == '@' || c == '%' || c == '+' || c >= 0x80
}

func isTokenChar(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-'
}

// writeMaskedWord masks long tokens (keys, session ids) and long digit runs (ids, card numbers).
func writeMaskedWord(out *strings.Builder, w string) {
	for i := 0; i < len(w); {
		j := i
		for j < len(w) && isTokenChar(w[j]) {
			j++
		}
		run := w[i:j]
		allDigits := run != "" && strings.Trim(run, "0123456789") == ""
		switch {
		case allDigits && len(run) >= 6:
			out.WriteString(run[:2])
			out.WriteString("****")
		case len(run) >= 24:
			out.WriteString(run[:4])
			out.WriteString("***")
		default:
			out.WriteString(run)
		}
		if j < len(w) {
			out.WriteByte(w[j])
			j++
		}
		i = j
	}
}
