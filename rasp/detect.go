package rasp

import "strings"

// Detectors run on normalized text (see normalize): ASCII lowercase, decoded, SQL comments folded, whitespace
// collapsed to ' ' or '\n'. Each returns the [start, end) of its first match, or (-1, -1). They are kept narrow:
// a rule needs syntax that ordinary text does not have (quote + operator, tag + handler, separator + command).

func isLetter(c byte) bool { return c >= 'a' && c <= 'z' }
func isDigit(c byte) bool  { return c >= '0' && c <= '9' }
func isIdent(c byte) bool  { return isLetter(c) || isDigit(c) || c == '_' }

func skipWS(t string, i int) int {
	for i < len(t) && (t[i] == ' ' || t[i] == '\n' || t[i] == '\t') {
		i++
	}
	return i
}

func skipWSParen(t string, i int) int {
	for i < len(t) && (t[i] == ' ' || t[i] == '\n' || t[i] == '(') {
		i++
	}
	return i
}

// wordAt reports whether w starts at i and is not followed by an identifier character.
func wordAt(t string, i int, w string) bool {
	if i > len(t) || !strings.HasPrefix(t[i:], w) {
		return false
	}
	e := i + len(w)
	return e == len(t) || !isIdent(t[e])
}

func boundaryBefore(t string, i int) bool { return i == 0 || !isIdent(t[i-1]) }

func firstWord(t string, i int, words []string) int {
	for _, w := range words {
		if wordAt(t, i, w) {
			return len(w)
		}
	}
	return 0
}

func hasPrefixAny(t string, i int, ps []string) int {
	if i > len(t) {
		return 0
	}
	for _, p := range ps {
		if strings.HasPrefix(t[i:], p) {
			return len(p)
		}
	}
	return 0
}

// eachIndex calls f with every start of sub in t until f returns true.
func eachIndex(t, sub string, f func(i int) bool) bool {
	off := 0
	for off <= len(t) {
		k := strings.Index(t[off:], sub)
		if k < 0 {
			return false
		}
		if f(off + k) {
			return true
		}
		off += k + 1
	}
	return false
}

// ---------------------------------------------------------------- SQL injection

func detSQLiUnion(t string) (s, e int) {
	s, e = -1, -1
	eachIndex(t, "union", func(i int) bool {
		if !boundaryBefore(t, i) {
			return false
		}
		j := skipWSParen(t, i+5)
		if j == i+5 {
			return false
		}
		if wordAt(t, j, "all") {
			j = skipWSParen(t, j+3)
		} else if wordAt(t, j, "distinct") {
			j = skipWSParen(t, j+8)
		}
		if wordAt(t, j, "select") {
			s, e = i, j+6
			return true
		}
		return false
	})
	return
}

const (
	opNone = iota
	opStr
	opNum
	opIdent
)

// operand parses a quoted string (possibly left open at the end of input), a number or an identifier.
func operand(t string, i int) (end, kind int) {
	if i >= len(t) {
		return i, opNone
	}
	switch c := t[i]; {
	case c == '\'' || c == '"':
		for k := i + 1; k < len(t) && k <= i+24; k++ {
			if t[k] == c {
				return k + 1, opStr
			}
		}
		if len(t)-i <= 24 {
			return len(t), opStr
		}
	case isDigit(c):
		k := i
		for k < len(t) && isDigit(t[k]) {
			k++
		}
		return k, opNum
	case isLetter(c) || c == '_':
		k := i
		for k < len(t) && isIdent(t[k]) && k-i < 30 {
			k++
		}
		return k, opIdent
	}
	return i, opNone
}

var comparators = []string{"!=", "<>", "<=", ">=", "==", "=", "<", ">"}

func comparator(t string, i int) int {
	if n := hasPrefixAny(t, i, comparators); n > 0 {
		return n
	}
	if wordAt(t, i, "like") {
		return 4
	}
	return 0
}

func unquote(s string) string {
	if len(s) >= 2 && (s[0] == '\'' || s[0] == '"') && s[len(s)-1] == s[0] {
		return s[1 : len(s)-1]
	}
	if len(s) >= 1 && (s[0] == '\'' || s[0] == '"') {
		return s[1:]
	}
	return s
}

// comparison parses "a <op> b" from i and reports where it ends and whether it is a tautology-shaped test.
func comparison(t string, i int, needEqual bool) (int, bool) {
	a1, k1 := operand(t, i)
	if k1 == opNone {
		return 0, false
	}
	j := skipWS(t, a1)
	m := comparator(t, j)
	if m == 0 {
		return 0, false
	}
	j = skipWS(t, j+m)
	a2, k2 := operand(t, j)
	if k2 == opNone {
		return 0, false
	}
	left, right := t[i:a1], t[j:a2]
	if k1 == opIdent || k2 == opIdent || needEqual {
		// Identifiers compared with each other are only a test when both sides are the same (`x=x`).
		if unquote(left) != unquote(right) {
			return 0, false
		}
	}
	return a2, true
}

var boolOps = []string{"or", "and", "xor"}

func detSQLiTautology(t string) (int, int) {
	for i := 0; i < len(t); i++ {
		c := t[i]
		if c != '\'' && c != '"' && c != ')' && c != '`' {
			continue
		}
		j := skipWS(t, i+1)
		n := firstWord(t, j, boolOps)
		if n == 0 {
			n = hasPrefixAny(t, j, []string{"||", "&&"})
		}
		if n == 0 {
			continue
		}
		k := skipWSParen(t, j+n)
		if end, ok := comparison(t, k, false); ok {
			return i, end
		}
	}
	// Unquoted numeric context: `1 or 1=1`, `x or true--`.
	s, e := -1, -1
	eachIndex(t, "or", func(i int) bool {
		if !boundaryBefore(t, i) || !wordAt(t, i, "or") {
			return false
		}
		j := skipWS(t, i+2)
		if j == i+2 {
			return false
		}
		if wordAt(t, j, "true") {
			k := skipWS(t, j+4)
			if k == len(t) || hasPrefixAny(t, k, []string{"--", "#", ";"}) > 0 {
				s, e = i, k
				return true
			}
			return false
		}
		if j < len(t) && isDigit(t[j]) {
			if end, ok := comparison(t, j, true); ok {
				s, e = i, end
				return true
			}
		}
		return false
	})
	return s, e
}

func detSQLiComment(t string) (int, int) {
	for i := 1; i < len(t); i++ {
		if (t[i] != '\'' && t[i] != '"') || !(isIdent(t[i-1]) || t[i-1] == ')') {
			continue
		}
		j := i + 1
		for j < len(t) && (t[j] == ' ' || t[j] == ')' || t[j] == ';') {
			j++
		}
		var rest int
		switch {
		case strings.HasPrefix(t[j:], "--") && (j+2 == len(t) || t[j+2] == ' ' || t[j+2] == '\n' || t[j+2] == '-'):
			rest = len(t) - (j + 2)
		case strings.HasPrefix(t[j:], "#"):
			rest = len(t) - (j + 1)
		default:
			continue
		}
		// A real terminator comments out the rest of the statement: little or nothing follows it.
		if rest <= 16 {
			return i, len(t)
		}
	}
	return -1, -1
}

var stackedVerbs = []string{"drop", "truncate", "alter"}

func detSQLiStacked(t string) (int, int) {
	for i := 0; i < len(t); i++ {
		c := t[i]
		if c != ';' && c != '\'' && c != '"' {
			continue
		}
		j := skipWS(t, i+1)
		if n := firstWord(t, j, stackedVerbs); n > 0 {
			k := skipWS(t, j+n)
			if k > j+n {
				if m := firstWord(t, k, []string{"table", "database", "schema"}); m > 0 {
					return i, k + m
				}
			}
		}
		if c != ';' {
			continue
		}
		switch {
		case wordAt(t, j, "shutdown"):
			return i, j + 8
		case wordAt(t, j, "exec") || wordAt(t, j, "execute"):
			k := skipWS(t, j+4)
			for k < len(t) && (isLetter(t[k]) || t[k] == '(' || t[k] == ' ') && k < j+12 {
				if strings.HasPrefix(t[k:], "xp_") {
					return i, k + 3
				}
				k++
			}
		case wordAt(t, j, "insert"):
			if k := skipWS(t, j+6); k > j+6 && wordAt(t, k, "into") {
				return i, k + 4
			}
		case wordAt(t, j, "delete"):
			if k := skipWS(t, j+6); k > j+6 && wordAt(t, k, "from") {
				return i, k + 4
			}
		case wordAt(t, j, "update"):
			k := skipWS(t, j+6)
			if end, kind := operand(t, k); kind == opIdent {
				if m := skipWS(t, end); m > end && wordAt(t, m, "set") {
					return i, m + 3
				}
			}
		}
	}
	return -1, -1
}

var timeContext = []string{"and", "or", "select", "if", "xor", "then", "else", "when"}

func detSQLiTime(t string) (s, e int) {
	s, e = -1, -1
	eachIndex(t, "sleep", func(i int) bool {
		j := skipWS(t, i+5)
		if j >= len(t) || t[j] != '(' {
			return false
		}
		k := skipWS(t, j+1)
		if k >= len(t) || !isDigit(t[k]) {
			return false
		}
		if i >= 3 && t[i-3:i] == "pg_" {
			s, e = i-3, k+1
			return true
		}
		if !boundaryBefore(t, i) {
			return false
		}
		p := i - 1
		for p >= 0 && (t[p] == ' ' || t[p] == '(' || t[p] == '\n') {
			p--
		}
		if p < 0 || strings.IndexByte("'\";|,=", t[p]) >= 0 {
			s, e = i, k+1
			return true
		}
		q := p
		for q >= 0 && isLetter(t[q]) {
			q--
		}
		for _, w := range timeContext {
			if t[q+1:p+1] == w {
				s, e = i, k+1
				return true
			}
		}
		return false
	})
	if s >= 0 {
		return
	}
	eachIndex(t, "benchmark", func(i int) bool {
		j := skipWS(t, i+9)
		if j >= len(t) || t[j] != '(' {
			return false
		}
		k := skipWS(t, j+1)
		d := k
		for d < len(t) && isDigit(t[d]) {
			d++
		}
		if d-k >= 4 {
			if m := skipWS(t, d); m < len(t) && t[m] == ',' {
				s, e = i, m+1
				return true
			}
		}
		return false
	})
	if s >= 0 {
		return
	}
	eachIndex(t, "waitfor", func(i int) bool {
		j := skipWS(t, i+7)
		if j > i+7 && wordAt(t, j, "delay") {
			k := skipWS(t, j+5)
			if k < len(t) && t[k] == '\'' {
				s, e = i, k+1
				return true
			}
		}
		return false
	})
	if s >= 0 {
		return
	}
	if i := strings.Index(t, "dbms_pipe.receive_message"); i >= 0 {
		return i, i + 25
	}
	return
}

var schemaTables = []string{"tables", "columns", "schemata", "routines"}
var systemTables = []string{"mysql.user", "pg_shadow", "pg_user", "pg_authid", "sqlite_master", "sqlite_schema", "sys.sysobjects", "sysobjects", "all_tables"}

func detSQLiSchema(t string) (s, e int) {
	s, e = -1, -1
	eachIndex(t, "information_schema", func(i int) bool {
		j := skipWS(t, i+18)
		if j < len(t) && t[j] == '.' {
			k := skipWS(t, j+1)
			if n := firstWord(t, k, schemaTables); n > 0 {
				s, e = i, k+n
				return true
			}
		}
		return false
	})
	if s >= 0 {
		return
	}
	eachIndex(t, "from", func(i int) bool {
		if !boundaryBefore(t, i) {
			return false
		}
		j := skipWS(t, i+4)
		if j == i+4 {
			return false
		}
		for _, w := range systemTables {
			if wordAt(t, j, w) {
				s, e = i, j+len(w)
				return true
			}
		}
		return false
	})
	if s >= 0 {
		return
	}
	eachIndex(t, "load_file", func(i int) bool {
		if j := skipWS(t, i+9); j < len(t) && t[j] == '(' {
			s, e = i, j+1
			return true
		}
		return false
	})
	if s >= 0 {
		return
	}
	eachIndex(t, "into", func(i int) bool {
		j := skipWS(t, i+4)
		if j > i+4 && boundaryBefore(t, i) && (wordAt(t, j, "outfile") || wordAt(t, j, "dumpfile")) {
			s, e = i, j+7
			return true
		}
		return false
	})
	if s >= 0 {
		return
	}
	if i := strings.Index(t, "@@version"); i >= 0 {
		return i, i + 9
	}
	if i := strings.Index(t, "@@datadir"); i >= 0 {
		return i, i + 9
	}
	return
}

// ---------------------------------------------------------------- XSS

func detXSSScript(t string) (s, e int) {
	s, e = -1, -1
	eachIndex(t, "<", func(i int) bool {
		j := skipWS(t, i+1)
		if j < len(t) && t[j] == '/' {
			j = skipWS(t, j+1)
		}
		if strings.HasPrefix(t[j:], "script") && (j+6 == len(t) || !isLetter(t[j+6])) {
			s, e = i, j+6
			return true
		}
		return false
	})
	return
}

func detXSSHandler(t string) (s, e int) {
	s, e = -1, -1
	eachIndex(t, "<", func(i int) bool {
		j := i + 1
		if j >= len(t) || !isLetter(t[j]) {
			return false
		}
		for j < len(t) && (isIdent(t[j]) || t[j] == '-' || t[j] == ':') {
			j++
		}
		end := len(t)
		if k := strings.IndexByte(t[j:], '>'); k >= 0 {
			end = j + k
		}
		if end > j+1024 {
			end = j + 1024
		}
		for k := j; k+2 < end; k++ {
			if t[k] != 'o' || t[k+1] != 'n' || strings.IndexByte(" /\"'\n\t", t[k-1]) < 0 {
				continue
			}
			m := k + 2
			for m < end && isLetter(t[m]) {
				m++
			}
			if n := m - (k + 2); n >= 3 && n <= 24 {
				if q := skipWS(t, m); q < end && t[q] == '=' {
					s, e = i, q+1
					return true
				}
			}
		}
		return false
	})
	return
}

var jsCalls = []string{
	"alert", "prompt", "confirm", "eval", "fetch", "document.", "window.", "top.", "this.", "self.", "parent.",
	"location", "atob", "import(", "settimeout", "setinterval", "[", "(", "'", "\"", "`", "/", "void",
}

func detXSSJSURI(t string) (s, e int) {
	s, e = -1, -1
	eachIndex(t, "javascript", func(i int) bool {
		j := skipWS(t, i+10)
		if j < len(t) && t[j] == ':' {
			k := skipWS(t, j+1)
			if n := hasPrefixAny(t, k, jsCalls); n > 0 {
				s, e = i, k+n
				return true
			}
		}
		return false
	})
	if s >= 0 {
		return
	}
	eachIndex(t, "vbscript", func(i int) bool {
		if j := skipWS(t, i+8); j < len(t) && t[j] == ':' {
			s, e = i, j+1
			return true
		}
		return false
	})
	if s >= 0 {
		return
	}
	eachIndex(t, "srcdoc", func(i int) bool {
		if j := skipWS(t, i+6); j < len(t) && t[j] == '=' && strings.Contains(t[:i], "<iframe") {
			s, e = i, j+1
			return true
		}
		return false
	})
	return
}

func detXSSDOM(t string) (s, e int) {
	s, e = -1, -1
	eachIndex(t, "document", func(i int) bool {
		j := skipWS(t, i+8)
		if j < len(t) && t[j] == '.' {
			k := skipWS(t, j+1)
			if wordAt(t, k, "cookie") || wordAt(t, k, "domain") {
				s, e = i, k+6
				return true
			}
			if strings.HasPrefix(t[k:], "write") {
				if m := skipWS(t, k+5); m < len(t) && t[m] == '(' {
					s, e = i, m+1
					return true
				}
			}
		}
		return false
	})
	if s >= 0 {
		return
	}
	eachIndex(t, "fromcharcode", func(i int) bool {
		if j := skipWS(t, i+12); j < len(t) && t[j] == '(' {
			p := i - 1
			for p >= 0 && t[p] == ' ' {
				p--
			}
			if p >= 0 && t[p] == '.' {
				s, e = i, j+1
				return true
			}
		}
		return false
	})
	return
}

func detXSSDataURI(t string) (int, int) {
	if i := strings.Index(t, "data:text/html"); i >= 0 {
		return i, i + 14
	}
	if i := strings.Index(t, "data:image/svg+xml"); i >= 0 {
		return i, i + 18
	}
	if i := strings.Index(t, "data:application/x-javascript"); i >= 0 {
		return i, i + 29
	}
	return -1, -1
}

// ---------------------------------------------------------------- path traversal

var sensitiveFiles = []string{
	"etc/passwd", "etc/shadow", "etc/group", "etc/hosts", "proc/self/environ", "proc/self/cmdline", "proc/self/maps",
	"windows/win.ini", "windows/system32/", "boot.ini", ".ssh/id_rsa", ".ssh/id_ed25519", ".ssh/id_ecdsa",
	".ssh/authorized_keys", ".aws/credentials", ".git/config", "web-inf/web.xml", ".htpasswd",
}

func slashes(t string) string {
	if strings.IndexByte(t, '\\') < 0 {
		return t
	}
	return strings.ReplaceAll(t, "\\", "/")
}

func detTravSensitive(t string) (int, int) {
	if strings.IndexByte(t, '/') < 0 && strings.IndexByte(t, '\\') < 0 && !strings.Contains(t, "boot.ini") && !strings.Contains(t, ".htpasswd") {
		return -1, -1
	}
	u := slashes(t)
	for _, f := range sensitiveFiles {
		s, e := -1, -1
		eachIndex(u, f, func(i int) bool {
			end := i + len(f)
			if f[len(f)-1] != '/' && end < len(u) && isIdent(u[end]) {
				return false
			}
			p := i
			if p > 0 && u[p-1] == '/' {
				p--
			}
			if p == 0 || strings.IndexByte("/=: \n.", u[p-1]) >= 0 {
				s, e = i, end
				return true
			}
			return false
		})
		if s >= 0 {
			return s, e
		}
	}
	return -1, -1
}

func detTravDeep(t string) (int, int) {
	u := slashes(t)
	if i := strings.Index(u, "../../../"); i >= 0 {
		return i, i + 9
	}
	if i := strings.Index(u, "..;/..;/"); i >= 0 {
		return i, i + 8
	}
	return -1, -1
}

func detTravNull(t string) (int, int) {
	if i := strings.IndexByte(t, 0); i >= 0 {
		return i, i + 1
	}
	return -1, -1
}

// ---------------------------------------------------------------- command injection

// shellCommand returns the length of a recognizable attack command at i, or 0. noURL is the end of the options
// that an earlier curl or wget already skipped without finding a URL: skipping them again for every command in
// between would cost quadratic time.
func shellCommand(t string, i int, noURL *int) int {
	if i >= len(t) || !isLetter(t[i]) {
		return 0
	}
	flag := func(j int, flags ...string) int {
		k := skipWS(t, j)
		if k == j {
			return 0
		}
		for _, f := range flags {
			if wordAt(t, k, f) {
				return k + len(f) - i
			}
		}
		return 0
	}
	switch {
	case wordAt(t, i, "cat"):
		k := skipWS(t, i+3)
		if k > i+3 && (strings.HasPrefix(t[k:], "/etc/") || strings.HasPrefix(t[k:], "/proc/")) {
			return k + 5 - i
		}
	case wordAt(t, i, "id"):
		if i+2 == len(t) || strings.IndexByte(";`)&", t[i+2]) >= 0 {
			return 2
		}
	case wordAt(t, i, "whoami"):
		return 6
	case wordAt(t, i, "ifconfig"), wordAt(t, i, "ipconfig"):
		return 8
	case wordAt(t, i, "uname"):
		if k := skipWS(t, i+5); k > i+5 && k+1 < len(t) && t[k] == '-' && isLetter(t[k+1]) {
			return k + 2 - i
		}
	case wordAt(t, i, "wget"), wordAt(t, i, "curl"):
		k := skipWS(t, i+4)
		if k < *noURL && t[k] == '-' {
			return 0
		}
		for k > i+4 && k < len(t) && t[k] == '-' {
			for k < len(t) && t[k] != ' ' {
				k++
			}
			k = skipWS(t, k)
		}
		if n := hasPrefixAny(t, k, []string{"http://", "https://", "ftp://"}); n > 0 {
			return k + n - i
		}
		*noURL = max(*noURL, k)
	case wordAt(t, i, "nc"), wordAt(t, i, "ncat"), wordAt(t, i, "netcat"):
		k := i
		for k < len(t) && isLetter(t[k]) {
			k++
		}
		if m := skipWS(t, k); m > k && m+1 < len(t) && t[m] == '-' && isLetter(t[m+1]) {
			return m + 2 - i
		}
	case wordAt(t, i, "bash"), wordAt(t, i, "sh"), wordAt(t, i, "zsh"), wordAt(t, i, "dash"):
		n := 2
		for i+n < len(t) && isLetter(t[i+n]) {
			n++
		}
		return flag(i+n, "-c", "-i")
	case strings.HasPrefix(t[i:], "powershell") || strings.HasPrefix(t[i:], "pwsh"):
		k := i
		for k < len(t) && (isIdent(t[k]) || t[k] == '.') {
			k++
		}
		if m := skipWS(t, k); m > k && m < len(t) && t[m] == '-' {
			return m + 1 - i
		}
	case wordAt(t, i, "cmd") || strings.HasPrefix(t[i:], "cmd.exe"):
		k := i + 3
		if strings.HasPrefix(t[i:], "cmd.exe") {
			k = i + 7
		}
		return flag(k, "/c", "/k")
	case wordAt(t, i, "ping"):
		if n := flag(i+4, "-c", "-n"); n > 0 {
			if k := skipWS(t, i+n); k < len(t) && isDigit(t[k]) {
				return k + 1 - i
			}
		}
	case wordAt(t, i, "sleep"):
		if k := skipWS(t, i+5); k > i+5 && k < len(t) && isDigit(t[k]) {
			return k + 1 - i
		}
	case wordAt(t, i, "python"), wordAt(t, i, "python3"), wordAt(t, i, "perl"), wordAt(t, i, "ruby"), wordAt(t, i, "php"), wordAt(t, i, "node"):
		k := i
		for k < len(t) && isIdent(t[k]) {
			k++
		}
		return flag(k, "-c", "-e", "-r")
	case wordAt(t, i, "rm"):
		return flag(i+2, "-rf", "-fr")
	}
	return 0
}

func detCmdChain(t string) (int, int) {
	noURL := 0
	for i := 0; i < len(t); i++ {
		n := 0
		switch t[i] {
		case ';', '`':
			n = 1
		case '|', '&':
			n = 1
			if i+1 < len(t) && t[i+1] == t[i] {
				n = 2
			}
		case '$':
			if i+1 < len(t) && t[i+1] == '(' {
				n = 2
			}
		}
		if n == 0 {
			continue
		}
		j := skipWS(t, i+n)
		if m := shellCommand(t, j, &noURL); m > 0 {
			return i, j + m
		}
		i += n - 1
	}
	return -1, -1
}

func detCmdReverse(t string) (int, int) {
	for _, p := range []string{"/dev/tcp/", "/dev/udp/"} {
		if i := strings.Index(t, p); i >= 0 && i+9 < len(t) && isDigit(t[i+9]) {
			return i, i + 10
		}
	}
	if i := strings.Index(t, "${ifs}"); i >= 0 {
		return i, i + 6
	}
	if i := strings.Index(t, "$ifs$9"); i >= 0 {
		return i, i + 6
	}
	if i := strings.Index(t, "mkfifo"); i >= 0 {
		if j := skipWS(t, i+6); j > i+6 && strings.HasPrefix(t[j:], "/tmp/") {
			return i, j + 5
		}
	}
	return -1, -1
}

func detShellshock(t string) (s, e int) {
	s, e = -1, -1
	eachIndex(t, "()", func(i int) bool {
		j := skipWS(t, i+2)
		if j >= len(t) || t[j] != '{' {
			return false
		}
		j = skipWS(t, j+1)
		if j < len(t) && t[j] == ':' {
			j = skipWS(t, j+1)
		}
		if j >= len(t) || t[j] != ';' {
			return false
		}
		j = skipWS(t, j+1)
		if j >= len(t) || t[j] != '}' {
			return false
		}
		j = skipWS(t, j+1)
		if j < len(t) && t[j] == ';' {
			s, e = i, j+1
			return true
		}
		return false
	})
	return
}

// ---------------------------------------------------------------- SSRF

var metadataNeedles = []string{
	"169.254.169.254", "169.254.170.2", "metadata.google.internal", "100.100.100.200", "fd00:ec2::254",
	"2852039166", "0xa9fea9fe", "0251.0376.0251.0376", "instance-data.ec2.internal",
}

func detSSRFMetadata(t string) (int, int) {
	for _, n := range metadataNeedles {
		s, e := -1, -1
		eachIndex(t, n, func(i int) bool {
			end := i + len(n)
			if (i > 0 && isDigit(t[i-1])) || (end < len(t) && isDigit(t[end])) {
				return false
			}
			s, e = i, end
			return true
		})
		if s >= 0 {
			return s, e
		}
	}
	return -1, -1
}

var dangerousSchemes = []string{"gopher://", "dict://", "tftp://", "file://", "jar:http", "jar:file", "netdoc:", "ldap://", "ldaps://", "rmi://", "expect://", "phar://"}

func detSSRFScheme(t string) (int, int) {
	if strings.Index(t, ":") < 0 {
		return -1, -1
	}
	for _, n := range dangerousSchemes {
		if i := strings.Index(t, n); i >= 0 && boundaryBefore(t, i) {
			return i, i + len(n)
		}
	}
	return -1, -1
}

// detSSRFInternal fires when the whole value is a URL whose host is loopback, private, link-local or local.
func detSSRFInternal(t string) (int, int) {
	host, s, e := urlHost(t)
	if s < 0 {
		return -1, -1
	}
	if internal, _ := classifyHost(host); internal {
		return s, e
	}
	return -1, -1
}

// urlHost extracts the host of a value that is a single absolute or scheme-relative URL.
func urlHost(t string) (host string, s, e int) {
	t = strings.TrimRight(t, " \n")
	if strings.IndexAny(t, " \n") >= 0 {
		return "", -1, -1
	}
	var hs int
	if p := strings.Index(t, "://"); p > 0 && p <= 12 {
		for i := 0; i < p; i++ {
			if c := t[i]; !isLetter(c) && !isDigit(c) && c != '+' && c != '.' && c != '-' {
				return "", -1, -1
			}
		}
		hs = p + 3
	} else if strings.HasPrefix(t, "//") {
		hs = 2
	} else {
		return "", -1, -1
	}
	rest := t[hs:]
	end := strings.IndexAny(rest, "/?#\\")
	if end < 0 {
		end = len(rest)
	}
	host = rest[:end]
	if at := strings.LastIndexByte(host, '@'); at >= 0 {
		host = host[at+1:]
	}
	host = stripPort(host)
	if host == "" {
		return "", -1, -1
	}
	return host, 0, hs + end
}

func stripPort(h string) string {
	if strings.HasPrefix(h, "[") {
		if i := strings.IndexByte(h, ']'); i > 0 {
			return h[1:i]
		}
		return h[1:]
	}
	if strings.Count(h, ":") == 1 {
		return h[:strings.IndexByte(h, ':')]
	}
	return h
}

// ---------------------------------------------------------------- Log4Shell

// resolveLookups folds Log4j lookups that only produce text (`${lower:j}`, `${::-n}`, `${env:X:-d}`) so that
// obfuscated `${jndi:` appears verbatim. a and b are scratch buffers.
func resolveLookups(t string, a, b []byte) (string, []byte, []byte) {
	src := t
	for pass := 0; pass < 6; pass++ {
		out := a[:0]
		changed := false
		for i := 0; i < len(src); {
			if src[i] == '$' && i+1 < len(src) && src[i+1] == '{' {
				k := i + 2
				for k < len(src) && src[k] != '}' && src[k] != '{' && src[k] != '$' {
					k++
				}
				if k < len(src) && src[k] == '}' {
					if rep, ok := lookupValue(src[i+2 : k]); ok {
						out = append(out, rep...)
						i = k + 1
						changed = true
						continue
					}
				}
			}
			out = append(out, src[i])
			i++
		}
		a, b = b, out
		src = b2s(out)
		if !changed {
			break
		}
	}
	return src, a, b
}

func lookupValue(inner string) (string, bool) {
	switch {
	case strings.HasPrefix(inner, "lower:"), strings.HasPrefix(inner, "upper:"):
		return inner[6:], true
	case strings.HasPrefix(inner, "date:'") && strings.HasSuffix(inner, "'") && len(inner) > 7:
		return inner[6 : len(inner)-1], true
	}
	if i := strings.Index(inner, ":-"); i >= 0 {
		return inner[i+2:], true
	}
	return "", false
}

// ---------------------------------------------------------------- template injection

// hasArith finds `7*7`, `7 * '7'`: the canonical template probe.
func hasArith(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] != '*' {
			continue
		}
		p := i - 1
		for p >= 0 && (s[p] == ' ' || s[p] == '\'' || s[p] == '"') {
			p--
		}
		q := i + 1
		for q < len(s) && (s[q] == ' ' || s[q] == '\'' || s[q] == '"') {
			q++
		}
		if p >= 0 && isDigit(s[p]) && q < len(s) && isDigit(s[q]) {
			return true
		}
	}
	return false
}

var sstiJinja = []string{"__", "config", "self.", "request.", "lipsum", "cycler", "joiner", "namespace", ".constructor", "|attr", "getattr", "popen", "subprocess", "_self.env", "registerundefinedfiltercallback", "range.constructor"}
var sstiEL = []string{"t(java", "java.lang", "runtime", "getclass", "forname", "processbuilder", "new java", "@java", "freemarker"}
var sstiERB = []string{"system", "`", "exec", "eval", "popen", "file.read", "io.", "runtime", "%x"}

func containsAny(s string, subs []string) bool {
	for _, x := range subs {
		if strings.Contains(s, x) {
			return true
		}
	}
	return false
}

func detSSTI(t string) (s, e int) {
	s, e = -1, -1
	try := func(open, close string, max int, keys []string, skip string) {
		if s >= 0 {
			return
		}
		eachIndex(t, open, func(i int) bool {
			body := t[i+len(open):]
			k := strings.Index(body, close)
			if k < 0 || k > max {
				return false
			}
			inner := body[:k]
			if skip != "" && strings.HasPrefix(strings.TrimLeft(inner, " "), skip) {
				return false
			}
			if hasArith(inner) || containsAny(inner, keys) {
				s, e = i, i+len(open)+k+len(close)
				return true
			}
			return false
		})
	}
	try("{{", "}}", 120, sstiJinja, "")
	try("{%", "%}", 120, sstiJinja, "")
	try("${", "}", 120, sstiEL, "jndi")
	try("#{", "}", 120, sstiEL, "")
	try("*{", "}", 120, sstiEL, "")
	try("<%", "%>", 200, sstiERB, "")
	if s >= 0 {
		return
	}
	if i := strings.Index(t, "freemarker.template.utility.execute"); i >= 0 {
		return i, i + 35
	}
	if i := strings.Index(t, "?new("); i >= 0 {
		return i, i + 5
	}
	return
}

// ---------------------------------------------------------------- XXE

func detXXE(t string) (s, e int) {
	s, e = -1, -1
	eachIndex(t, "<!entity", func(i int) bool {
		end := i + 400
		if end > len(t) {
			end = len(t)
		}
		decl := t[i:end]
		if k := strings.IndexByte(decl, '>'); k >= 0 {
			decl = decl[:k]
		}
		for _, w := range []string{" system", " public"} {
			if k := strings.Index(decl, w); k >= 0 {
				s, e = i, i+k+len(w)
				return true
			}
		}
		return false
	})
	return
}

// ---------------------------------------------------------------- scanners

var scannerAgents = []string{
	"sqlmap", "nikto", "nmap scripting engine", "masscan", "zgrab", "nuclei", "wpscan", "acunetix", "netsparker",
	"dirbuster", "gobuster", "feroxbuster", "fuzz faster u fool", "openvas", "w3af", "arachni", "jaeles", "commix",
	"xsstrike", "wfuzz", "whatweb", "havij", "appscan", "burpcollaborator", "dirsearch", "nessus", "qualys", "skipfish",
}

func detScanner(t string) (int, int) {
	for _, a := range scannerAgents {
		if i := strings.Index(t, a); i >= 0 {
			return i, i + len(a)
		}
	}
	return -1, -1
}
