package rasp

import "unicode/utf8"

const (
	maxJSONDepth = 512
	// maxNameLength bounds the key path, which is copied for every value.
	maxNameLength = 256
)

// inspectJSON walks a (possibly truncated) JSON document and inspects its string values, named by their key
// path ("post.body", array indexes omitted). It never fails: malformed input ends the walk. A document that is
// nested too deeply is inspected as text.
func (r *Request) inspectJSON(b []byte) {
	type frame struct {
		object    bool
		expectKey bool
		keyOff    uint32 // current key in the arena
		keyEnd    uint32
	}
	var stack [maxJSONDepth]frame
	depth := -1
	for i := 0; i < len(b); i++ {
		c := b[i]
		switch c {
		case ' ', '\t', '\r', '\n', ':':
			continue
		case '{', '[':
			if depth+1 >= maxJSONDepth {
				r.value(LocationBody, "body", b2s(b))
				return
			}
			depth++
			stack[depth] = frame{object: c == '{', expectKey: c == '{'}
		case '}', ']':
			if depth < 0 {
				return
			}
			depth--
		case ',':
			if depth >= 0 && stack[depth].object {
				stack[depth].expectKey = true
			}
		case '"':
			end, esc := jsonStringEnd(b, i+1)
			raw := b[i+1 : end]
			isKey := depth >= 0 && stack[depth].object && stack[depth].expectKey
			if isKey {
				f := &stack[depth]
				f.expectKey = false
				f.keyOff = uint32(len(r.arena))
				if esc {
					r.arena = appendJSONUnescaped(r.arena, raw)
				} else {
					r.arena = append(r.arena, raw...)
				}
				f.keyEnd = uint32(len(r.arena))
			} else if esc || !isPlain(b2s(raw)) || (len(raw) >= minDecoyValue && r.checksDecoyValues()) {
				no := uint32(len(r.arena))
				first := true
				for d := 0; d <= depth && len(r.arena)-int(no) < maxNameLength; d++ {
					if !stack[d].object || stack[d].keyEnd == stack[d].keyOff {
						continue
					}
					if !first {
						r.arena = append(r.arena, '.')
					}
					first = false
					r.arena = append(r.arena, r.arena[stack[d].keyOff:min(stack[d].keyEnd, stack[d].keyOff+maxNameLength)]...)
				}
				r.arena = r.arena[:min(len(r.arena), int(no)+maxNameLength)]
				ne := uint32(len(r.arena))
				if esc {
					r.arena = appendJSONUnescaped(r.arena, raw)
				} else {
					r.arena = append(r.arena, raw...)
				}
				ve := uint32(len(r.arena))
				isDecoy := r.isDecoyValue(LocationJSON, r.str(no, ne), r.str(ne, ve))
				if ve > ne && !isPlain(r.str(ne, ve)) {
					r.inputs = append(r.inputs, input{loc: LocationJSON, nameOff: no, nameEnd: ne, valueOff: ne, valueEnd: ve})
					if !isDecoy {
						r.scan(LocationJSON, r.str(no, ne), r.str(ne, ve), kindInput)
					}
				} else {
					r.arena = r.arena[:no]
				}
			}
			if end >= len(b) {
				return
			}
			i = end
		default:
			// Numbers, true, false, null: skip to the next delimiter.
			for i+1 < len(b) {
				switch b[i+1] {
				case ',', '}', ']', ' ', '\t', '\r', '\n':
				default:
					i++
					continue
				}
				break
			}
		}
	}
}

// jsonStringEnd returns the index of the closing quote of a string starting at i (or len(b)) and whether it
// contains escapes.
func jsonStringEnd(b []byte, i int) (int, bool) {
	esc := false
	for ; i < len(b); i++ {
		switch b[i] {
		case '\\':
			esc = true
			i++
		case '"':
			return i, esc
		}
	}
	return len(b), esc
}

func appendJSONUnescaped(dst, s []byte) []byte {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c != '\\' || i+1 >= len(s) {
			dst = append(dst, c)
			continue
		}
		i++
		switch s[i] {
		case 'n':
			dst = append(dst, '\n')
		case 't':
			dst = append(dst, '\t')
		case 'r':
			dst = append(dst, '\r')
		case 'b':
			dst = append(dst, '\b')
		case 'f':
			dst = append(dst, '\f')
		case 'u':
			if r, ok := hex4(b2s(s[i+1:])); ok {
				i += 4
				if r >= 0xD800 && r < 0xDC00 && i+6 < len(s) && s[i+1] == '\\' && s[i+2] == 'u' {
					if lo, ok := hex4(b2s(s[i+3:])); ok && lo >= 0xDC00 && lo < 0xE000 {
						r = (r-0xD800)<<10 | (lo - 0xDC00) + 0x10000
						i += 6
					}
				}
				dst = utf8.AppendRune(dst, r)
				continue
			}
			dst = append(dst, '\\', 'u')
		default:
			dst = append(dst, s[i])
		}
	}
	return dst
}
