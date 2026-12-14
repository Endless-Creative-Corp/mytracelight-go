package rasp

import (
	"context"
	"strings"
)

// SQL sink: a request input that appears in a statement must stay inside one token (a string literal, a
// number, an identifier). When it spans several tokens and one of them is an operator, a comment, a broken
// string literal or a dangerous keyword, the input changed the statement's structure: SQL injection. This
// is the classic RASP approach and is far more precise than pattern matching on the request.

type sqlTok uint8

const (
	tkSpace sqlTok = iota
	tkComment
	tkString
	tkQuoted // "ident" or `ident`
	tkNumber
	tkIdent
	tkParam
	tkPunct
)

// sqlNext returns the kind and end of the token at i.
func sqlNext(q string, i int) (sqlTok, int) {
	c := q[i]
	switch {
	case c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f':
		j := i + 1
		for j < len(q) && (q[j] == ' ' || q[j] == '\t' || q[j] == '\n' || q[j] == '\r' || q[j] == '\f') {
			j++
		}
		return tkSpace, j
	case c == '-' && i+1 < len(q) && q[i+1] == '-', c == '#':
		j := strings.IndexByte(q[i:], '\n')
		if j < 0 {
			return tkComment, len(q)
		}
		return tkComment, i + j
	case c == '/' && i+1 < len(q) && q[i+1] == '*':
		j := strings.Index(q[i+2:], "*/")
		if j < 0 {
			return tkComment, len(q)
		}
		return tkComment, i + 2 + j + 2
	case c == '\'' || c == '"' || c == '`':
		j := i + 1
		for j < len(q) {
			if q[j] == '\\' && c != '`' {
				j += 2
				continue
			}
			if q[j] == c {
				if j+1 < len(q) && q[j+1] == c { // doubled quote
					j += 2
					continue
				}
				j++
				break
			}
			j++
		}
		if j > len(q) {
			j = len(q)
		}
		if c == '\'' {
			return tkString, j
		}
		return tkQuoted, j
	case c == '$' && i+1 < len(q) && isDigitByte(q[i+1]):
		j := i + 1
		for j < len(q) && isDigitByte(q[j]) {
			j++
		}
		return tkParam, j
	case c == '$':
		// Dollar-quoted string: $tag$ ... $tag$
		k := i + 1
		for k < len(q) && (isAlnumByte(q[k]) || q[k] == '_') {
			k++
		}
		if k < len(q) && q[k] == '$' {
			tag := q[i : k+1]
			if e := strings.Index(q[k+1:], tag); e >= 0 {
				return tkString, k + 1 + e + len(tag)
			}
			return tkString, len(q)
		}
		return tkPunct, i + 1
	case c == '?':
		return tkParam, i + 1
	case (c == ':' || c == '@') && i+1 < len(q) && (isAlnumByte(q[i+1]) || q[i+1] == '_'):
		if c == ':' && i > 0 && q[i-1] == ':' {
			return tkPunct, i + 1
		}
		j := i + 1
		for j < len(q) && (isAlnumByte(q[j]) || q[j] == '_') {
			j++
		}
		return tkParam, j
	case isDigitByte(c) || (c == '.' && i+1 < len(q) && isDigitByte(q[i+1])):
		j := i + 1
		for j < len(q) && (isAlnumByte(q[j]) || q[j] == '.') {
			j++
		}
		return tkNumber, j
	case isAlnumByte(c) || c == '_' || c >= 0x80:
		j := i + 1
		for j < len(q) && (isAlnumByte(q[j]) || q[j] == '_' || q[j] == '$' || q[j] >= 0x80) {
			j++
		}
		return tkIdent, j
	}
	return tkPunct, i + 1
}

func isDigitByte(c byte) bool { return c >= '0' && c <= '9' }
func isAlnumByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}

var dangerousSQLWords = []string{
	"or", "and", "xor", "not", "union", "select", "insert", "update", "delete", "drop", "truncate", "alter",
	"create", "exec", "execute", "sleep", "pg_sleep", "benchmark", "waitfor", "delay", "having", "from", "where",
	"into", "load_file", "outfile", "dumpfile", "information_schema", "case", "when", "then", "if", "like", "rlike",
	"regexp", "is", "null", "true", "false", "declare", "shutdown", "grant", "revoke", "limit", "offset", "procedure",
	"call", "handler", "set",
}

func dangerousWord(w string) bool {
	for _, d := range dangerousSQLWords {
		if strings.EqualFold(w, d) {
			return true
		}
	}
	return false
}

// sqlInjected reports whether the occurrence [s, e) of an input in q crosses token boundaries in a way that
// changes the statement.
func sqlInjected(q string, s, e int) bool {
	tokens := 0
	dangerous := false
	for i := 0; i < len(q) && i < e; {
		kind, end := sqlNext(q, i)
		if end > s { // overlaps [s, e)
			tokens++
			whole := i >= s && end <= e
			switch kind {
			case tkComment, tkParam:
				dangerous = true
			case tkString, tkQuoted:
				if !whole {
					dangerous = true
				}
			case tkPunct:
				if c := q[i]; c != ',' && c != '.' {
					dangerous = true
				}
			case tkIdent:
				if dangerousWord(q[i:end]) {
					dangerous = true
				}
			}
		}
		i = end
	}
	return tokens > 1 && dangerous
}

// CheckSQL checks a statement about to be executed against the inputs of the current request (ctx must carry
// the request, see the middlewares). In block mode it returns an error matching ErrBlocked; otherwise nil.
func CheckSQL(ctx context.Context, query string) error {
	a, r := agentFor(ctx)
	if r == nil || len(r.inputs) == 0 || query == "" {
		return nil
	}
	return a.checkSQL(ctx, r, query)
}

func (a *Agent) checkSQL(ctx context.Context, r *Request, query string) error {
	for i := range r.inputs {
		v := r.inputValue(i)
		if len(v) < 2 || isPlain(v) {
			continue
		}
		off, n := 0, 0
		for n < 16 {
			k := strings.Index(query[off:], v)
			if k < 0 {
				break
			}
			s := off + k
			if sqlInjected(query, s, s+len(v)) {
				return a.sinkCheck(ctx, r, rSinkSQL, r.inputs[i].loc, r.inputName(i), sample(query, s, s+len(v)), "sql")
			}
			off, n = s+1, n+1
		}
	}
	return nil
}
