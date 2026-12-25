package odjsonrt

import (
	"bytes"
	"encoding"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"unicode/utf16"
	"unicode/utf8"
	"unsafe"
)

// Strict parsing.
//
// The generated decoders behind UnmarshalJSONFrom parse bytes under
// encoding/json/v2's rules, and on the direct path (see direct.go) nobody has
// looked at those bytes before them. json/v2 rejects two things encoding/json
// tolerates: invalid UTF-8, which encoding/json replaces with U+FFFD, and a
// duplicate object member name, of which encoding/json keeps the last. The
// helpers here are the byte oriented parsers with those two rules added; the
// generated struct decoders enforce the duplicate rule for their own members
// with a bitset and hand everything they do not decode to [SkipValueStrict].

// errInvalidUTF8 is the error json/v2 reports for a string that is not UTF-8.
func errInvalidUTF8(data []byte, p int) error {
	return ErrSyntax(data, p, "invalid UTF-8 within string")
}

// ErrDuplicateName reports that an object holds name twice, which json/v2
// rejects and encoding/json does not.
func ErrDuplicateName(data []byte, p int, name []byte) error {
	return ErrSyntax(data, p, "duplicate object member name "+quoteName(name))
}

// ErrDuplicateNameAt is [ErrDuplicateName] for a name the generated decoder
// matched against the document's raw bytes at p and did not keep: the name
// is read back here, on the error path alone, so that the match itself
// stores nothing.
func ErrDuplicateNameAt(data []byte, p int) error {
	name, _, _, err := parseStringBytesStrict(data, p)
	if err != nil {
		// The match had already established the literal; this cannot
		// happen, and the raw bytes are the next best description.
		name = data[p:min(p+32, len(data))]
	}
	return ErrDuplicateName(data, p, name)
}

func quoteName(name []byte) string {
	b := appendQuoted(make([]byte, 0, len(name)+2), name, false, true)
	return string(b)
}

// shortString settles the string literal at p, which holds the opening
// quote, when its body is at most seven plain ASCII bytes: the closing
// quote is then in w, the word after the opening quote, and the word test
// the scan would start with is the whole scan. It returns the index past
// the closing quote, or 0 for any other literal, which the scan then
// takes; a string never ends at 0. Member names and short values are most
// of a document's strings, and each one was a call into scanStringStrict.
// The caller loads the word, after checking that it exists: with the load
// inside, the function is past the inliner's budget.
func shortString(w uint64, p int) int {
	if m := swarStringStop(w) | w&swarHi; m != 0 {
		// The lowest lane is at or before the first byte the scan would
		// stop on, so when it holds the quote nothing else stood before
		// it.
		if k := swarIndex(m); byte(w>>(8*uint(k))) == '"' {
			return p + 2 + k
		}
	}
	return 0
}

// shortName is [shortString] over two words, for member names: those of
// up to fifteen plain bytes are most of them (twitter: 26% within the
// first word, 43% within the second), and the scan takes the rest. The
// second word is only looked at when the first held nothing of interest,
// so shortString's reasoning about the lowest lane holds for it too. It
// is a call, and a cheaper one than the scan; with the loads inside it
// cannot inline.
func shortName(data []byte, p int) int {
	if uint(p+17) <= uint(len(data)) {
		w, q := load64(data, p+1), p
		if swarStringStop(w)|w&swarHi == 0 {
			w, q = load64(data, p+9), p+8
		}
		return shortString(w, q)
	}
	if uint(p+9) <= uint(len(data)) {
		return shortString(load64(data, p+1), p)
	}
	return 0
}

// parseStringBytesStrict is [ParseStringBytes] under json/v2's rules.
func parseStringBytesStrict(data []byte, p int) (s []byte, aliased bool, next int, err error) {
	if uint(p) >= uint(len(data)) {
		return nil, false, p, errUnexpectedEnd(p)
	}
	if data[p] != '"' {
		return nil, false, p, ErrType(data, p, "string")
	}
	if end := shortName(data, p); end > 0 {
		return data[p+1 : end-1], true, end, nil
	}
	body, aliased, _, end, err := scanStringStrictInto(data, p, nil)
	if err != nil {
		return nil, false, end, err
	}
	return body, aliased, end, nil
}

// skipStringStrict scans the string literal at p under json/v2's rules
// without producing it: the body must be UTF-8 and every \u escape must
// decode, which for a surrogate means being one half of a pair. It is what
// [SkipValueStrict] uses, so a skipped string with escapes is checked in
// place instead of being unescaped into a buffer nobody reads.
func skipStringStrict(data []byte, p int) (int, error) {
	// No shortString here: the values a skip meets are long more often
	// than the names are, and the test cost more on those than it saved
	// on the short ones (the retweeted_status skip +1.4%).
	end, hasEscape, _, err := scanStringStrict(data, p)
	if err != nil {
		return end, err
	}
	if hasEscape && !validEscapes(data[p+1:end-1]) {
		return p, ErrSyntax(data, p, "invalid string literal")
	}
	return end, nil
}

// scanStringStrict is [scanString] under json/v2's rules: the literal's
// non-ASCII bytes are validated as UTF-8 in the same pass, by skipNonASCII,
// instead of by a second pass over the body. err is [errInvalidUTF8], at p,
// for a body that is not UTF-8.
func scanStringStrict(data []byte, p int) (end int, hasEscape, nonASCII bool, err error) {
	i := p + 1
	if useSIMD {
		if i = skipText(data, i); uint(i) < uint(len(data)) && data[i] == '"' {
			return i + 1, false, false, nil
		}
	}
	for uint(i) < uint(len(data)) {
		// The run of ordinary ASCII is consumed a word at a time; the mask
		// also stops at the first non-ASCII byte, which starts a run for
		// skipNonASCII.
		for i+8 <= len(data) {
			w := load64(data, i)
			if m := swarStringStop(w) | w&swarHi; m != 0 {
				i += swarIndex(m)
				break
			}
			i += 8
		}
		if uint(i) >= uint(len(data)) {
			break
		}
		switch c := data[i]; {
		case c == '"':
			return i + 1, hasEscape, nonASCII, nil
		case c == '\\':
			hasEscape = true
			i++
			if uint(i) >= uint(len(data)) {
				return i, hasEscape, nonASCII, errUnexpectedEnd(i)
			}
			switch data[i] {
			case '"', '\\', '/', 'b', 'f', 'n', 'r', 't':
				i++
			case 'u':
				if uint(i+4) >= uint(len(data)) {
					return len(data), hasEscape, nonASCII, errUnexpectedEnd(len(data))
				}
				for k := 1; k <= 4; k++ {
					if !isHex(data[i+k]) {
						return i + k, hasEscape, nonASCII,
							errChar(data, i+k, "in \\u hexadecimal character escape")
					}
				}
				i += 5
			default:
				return i, hasEscape, nonASCII, errChar(data, i, "in string escape code")
			}
		case c < 0x20:
			return i, hasEscape, nonASCII, errChar(data, i, "in string literal")
		case c >= utf8.RuneSelf:
			nonASCII = true
			// A two byte sequence is settled here without the call, and
			// the words after it are taken whole while they are accented
			// Latin text (see swarLatin), which would otherwise stop the
			// scan at every letter.
			if c-0xC2 < 0x1E && uint(i+1) < uint(len(data)) && data[i+1]&0xC0 == 0x80 {
				i += 2
				if uint(i) < uint(len(data)) && data[i] >= utf8.RuneSelf {
					// A dense run (Cyrillic, Greek): skipNonASCII takes
					// it a word at a time; the ordinary path below
					// reports what it refuses.
				} else {
					for i+8 <= len(data) {
						w := load64(data, i)
						if w&swarHi == 0 || swarStringStop(w) != 0 || !swarLatin(w) {
							break
						}
						i += 8
					}
					continue
				}
			}
			if next := skipNonASCII(data, i); next >= 0 {
				i = next
			} else if bytes.IndexByte(data[i:], '"') < 0 {
				// The sequence is cut off by the end of the input, not
				// malformed: no closing quote follows it.
				return len(data), hasEscape, nonASCII, errUnexpectedEnd(len(data))
			} else {
				return p, hasEscape, nonASCII, errInvalidUTF8(data, p)
			}
		default:
			i++
		}
	}
	return i, hasEscape, nonASCII, errUnexpectedEnd(i)
}

// hexVal maps a byte to the value of the hexadecimal digit it is, and to
// 0xff for anything else, so that four lookups or-ed together say whether
// all four were digits with one test.
var hexVal = func() (t [256]uint8) {
	for i := range t {
		t[i] = 0xff
	}
	for c := '0'; c <= '9'; c++ {
		t[c] = uint8(c - '0')
	}
	for c := 'a'; c <= 'f'; c++ {
		t[c] = uint8(c-'a') + 10
		t[c-'a'+'A'] = uint8(c-'a') + 10
	}
	return t
}()

// hex4 decodes the four hexadecimal digits at s[i:i+4], which must exist,
// or reports the offset of the first byte that is not one.
func hex4(s []byte, i int) (r rune, bad int) {
	a, b, c, d := hexVal[s[i]], hexVal[s[i+1]], hexVal[s[i+2]], hexVal[s[i+3]]
	if a|b|c|d > 0xf {
		switch {
		case a > 0xf:
			return 0, i
		case b > 0xf:
			return 0, i + 1
		case c > 0xf:
			return 0, i + 2
		default:
			return 0, i + 3
		}
	}
	return rune(a)<<12 | rune(b)<<8 | rune(c)<<4 | rune(d), -1
}

// scanStringStrictInto is [scanStringStrict] that also produces the string:
// the body as a slice of data, aliased, when the literal has no escape, and
// otherwise its decoded bytes, built in the cache's scratch from the first
// escape on by unescapeStrictFrom, in the same pass that validates the
// literal. A string with escapes used to be scanned once and unescaped by
// a second walk that found each backslash again; here the scan is already
// standing on it. The loop here is scanStringStrict's, with nothing more
// in it: the copying loop lives in the function the first escape hands
// over to, so that the strings without one, which are most, cost what
// they did. The rules are json/v2's: the body must be UTF-8, every \u
// escape must decode, and a surrogate must be one half of a pair. err is
// at the byte it names.
func scanStringStrictInto(data []byte, p int, cache *StringCache) (body []byte, aliased, nonASCII bool, end int, err error) {
	i := p + 1
	if useSIMD {
		if i = skipText(data, i); uint(i) < uint(len(data)) && data[i] == '"' {
			return data[p+1 : i], true, false, i + 1, nil
		}
	}
	for uint(i) < uint(len(data)) {
		for i+8 <= len(data) {
			w := load64(data, i)
			if m := swarStringStop(w) | w&swarHi; m != 0 {
				i += swarIndex(m)
				break
			}
			i += 8
		}
		if uint(i) >= uint(len(data)) {
			break
		}
		switch c := data[i]; {
		case c == '"':
			return data[p+1 : i], true, nonASCII, i + 1, nil
		case c == '\\':
			return unescapeStrictFrom(data, p, i, nonASCII, cache)
		case c < 0x20:
			return nil, false, nonASCII, i, errChar(data, i, "in string literal")
		case c >= utf8.RuneSelf:
			nonASCII = true
			if c-0xC2 < 0x1E && uint(i+1) < uint(len(data)) && data[i+1]&0xC0 == 0x80 {
				i += 2
				if uint(i) < uint(len(data)) && data[i] >= utf8.RuneSelf {
					// A dense run: skipNonASCII takes it a word at a time.
				} else {
					for i+8 <= len(data) {
						w := load64(data, i)
						if w&swarHi == 0 || swarStringStop(w) != 0 || !swarLatin(w) {
							break
						}
						i += 8
					}
					continue
				}
			}
			if next := skipNonASCII(data, i); next >= 0 {
				i = next
			} else if bytes.IndexByte(data[i:], '"') < 0 {
				return nil, false, nonASCII, len(data), errUnexpectedEnd(len(data))
			} else {
				return nil, false, nonASCII, p, errInvalidUTF8(data, p)
			}
		default:
			i++
		}
	}
	return nil, false, nonASCII, i, errUnexpectedEnd(i)
}

// unescapeStrictFrom continues scanStringStrictInto from i, the first
// backslash of the literal at p: the bytes before it are copied to the
// cache's scratch, and from there every run and every decoded escape is
// appended as the scan passes it. Its result is the decoded body, in the
// scratch's array, which the caller carves from the slab.
//
//go:noinline
func unescapeStrictFrom(data []byte, p, i int, nonASCII bool, cache *StringCache) (body []byte, aliased, nonASCIIOut bool, end int, err error) {
	var out []byte
	if cache != nil {
		out = cache.scratch()
	}
	out = append(out, data[p+1:i]...)
	// run is where the bytes not yet copied to out start.
	run := i
	for uint(i) < uint(len(data)) {
		for i+8 <= len(data) {
			w := load64(data, i)
			if m := swarStringStop(w) | w&swarHi; m != 0 {
				i += swarIndex(m)
				break
			}
			i += 8
		}
		if uint(i) >= uint(len(data)) {
			break
		}
		switch c := data[i]; {
		case c == '"':
			return append(out, data[run:i]...), false, nonASCII, i + 1, nil
		case c == '\\':
			out = append(out, data[run:i]...)
			if useSIMD {
				if run, out = unescapeSIMD(data, i, out); run > i {
					i = run
					continue
				}
			}
			i++
			if uint(i) >= uint(len(data)) {
				return nil, false, nonASCII, i, errUnexpectedEnd(i)
			}
			switch e := data[i]; e {
			case '"', '\\', '/':
				out = append(out, e)
				i++
			case 'b':
				out = append(out, '\b')
				i++
			case 'f':
				out = append(out, '\f')
				i++
			case 'n':
				out = append(out, '\n')
				i++
			case 'r':
				out = append(out, '\r')
				i++
			case 't':
				out = append(out, '\t')
				i++
			case 'u':
				if uint(i+4) >= uint(len(data)) {
					return nil, false, nonASCII, len(data), errUnexpectedEnd(len(data))
				}
				r, bad := hex4(data, i+1)
				if bad >= 0 {
					return nil, false, nonASCII, bad, errChar(data, bad, "in \\u hexadecimal character escape")
				}
				i += 5
				if utf16.IsSurrogate(r) {
					// The other half has to follow, spelled the same way,
					// and the two have to be a high and a low in that
					// order: anything else is an unpaired surrogate.
					if uint(i+5) >= uint(len(data)) || data[i] != '\\' || data[i+1] != 'u' {
						return nil, false, nonASCII, p, ErrSyntax(data, p, "invalid string literal")
					}
					r2, bad := hex4(data, i+2)
					if bad >= 0 {
						return nil, false, nonASCII, bad, errChar(data, bad, "in \\u hexadecimal character escape")
					}
					if r = utf16.DecodeRune(r, r2); r == utf8.RuneError {
						return nil, false, nonASCII, p, ErrSyntax(data, p, "invalid string literal")
					}
					i += 6
				}
				out = utf8.AppendRune(out, r)
			default:
				return nil, false, nonASCII, i, errChar(data, i, "in string escape code")
			}
			run = i
		case c < 0x20:
			return nil, false, nonASCII, i, errChar(data, i, "in string literal")
		case c >= utf8.RuneSelf:
			nonASCII = true
			if useSIMD {
				if next := skipText(data, i); next > i {
					i = next
					continue
				}
			}
			if next := skipNonASCII(data, i); next >= 0 {
				i = next
			} else if bytes.IndexByte(data[i:], '"') < 0 {
				return nil, false, nonASCII, len(data), errUnexpectedEnd(len(data))
			} else {
				return nil, false, nonASCII, p, errInvalidUTF8(data, p)
			}
		default:
			i++
		}
	}
	return nil, false, nonASCII, i, errUnexpectedEnd(i)
}

// validEscapes reports whether every \u escape in a string body that
// scanString has accepted decodes under json/v2's rules. Only surrogates can
// fail: a high surrogate must be followed by a low one, and a low one may not
// stand alone. The other escapes were settled by scanString.
func validEscapes(s []byte) bool {
	for {
		n := bytes.IndexByte(s, '\\')
		if n < 0 {
			return true
		}
		s = s[n:]
		if len(s) < 2 {
			return false
		}
		if s[1] != 'u' {
			s = s[2:]
			continue
		}
		r := getu4(s)
		if r < 0 {
			return false
		}
		s = s[6:]
		if utf16.IsSurrogate(r) {
			if utf16.DecodeRune(r, getu4(s)) == utf8.RuneError {
				return false
			}
			s = s[6:]
		}
	}
}

// ParseStringStrict is [ParseString] under json/v2's rules: invalid UTF-8 and
// an unpaired surrogate escape are errors rather than U+FFFD. The result is
// carved from c's slab when c is not nil, and not interned: see
// [StringCache].
func ParseStringStrict(data []byte, p int, c *StringCache) (string, int, error) {
	if uint(p) >= uint(len(data)) {
		return "", p, errUnexpectedEnd(p)
	}
	if data[p] != '"' {
		return "", p, ErrType(data, p, "string")
	}
	if uint(p+9) <= uint(len(data)) {
		w := load64(data, p+1)
		if end := shortString(w, p); end > 0 {
			return c.allocWord(data[p+1:p+9], end-2-p), end, nil
		}
	}
	// A string with escapes is decoded in the scan's own pass, into the
	// cache's scratch buffer, and carved from its slab like any other.
	body, aliased, _, end, err := scanStringStrictInto(data, p, c)
	if err != nil {
		return "", end, err
	}
	if aliased {
		return c.alloc(body), end, nil
	}
	if c != nil && cap(body) > cap(c.slab.scratch) {
		c.slab.scratch = body[:0]
	}
	return c.alloc(body), end, nil
}

// ParseStringInnerStrict is [ParseStringInner] under json/v2's rules.
func ParseStringInnerStrict(data []byte, p int) ([]byte, int, error) {
	b, _, next, err := parseStringBytesStrict(data, p)
	return b, next, err
}

// ParseKeyStrict is [ParseKey] under json/v2's rules.
func ParseKeyStrict(data []byte, p int) (key []byte, next int, err error) {
	if uint(p) >= uint(len(data)) {
		return nil, p, errUnexpectedEnd(p)
	}
	if data[p] != '"' {
		return nil, p, errChar(data, p, "looking for beginning of object key string")
	}
	key, _, end, err := parseStringBytesStrict(data, p)
	if err != nil {
		return nil, end, err
	}
	if next = AfterName(data, end); next == 0 {
		if next, err = afterKeySlow(data, end); err != nil {
			return nil, next, err
		}
	}
	return key, next, nil
}

// ParseBase64Strict is [ParseBase64] under json/v2's rules.
func ParseBase64Strict(data []byte, p int) ([]byte, int, error) {
	s, _, next, err := parseStringBytesStrict(data, p)
	if err != nil {
		return nil, next, err
	}
	out := make([]byte, base64.StdEncoding.DecodedLen(len(s)))
	n, derr := base64.StdEncoding.Decode(out, s)
	if derr != nil {
		return nil, p, derr
	}
	return out[:n], next, nil
}

// ParseNumberStringStrict is [ParseNumberString] under json/v2's rules.
func ParseNumberStringStrict(data []byte, p int) (string, int, error) {
	if uint(p) < uint(len(data)) && data[p] == '"' {
		s, _, next, err := parseStringBytesStrict(data, p)
		if err != nil {
			return "", next, err
		}
		if end, ok := scanNumberIn(s, 0); !ok || end != len(s) {
			return "", p, &TypeError{Value: "string", Type: "json.Number", Offset: int64(p)}
		}
		return string(s), next, nil
	}
	return ParseNumberString(data, p)
}

// ParseTextUnmarshalerStrict is [ParseTextUnmarshaler] under json/v2's rules.
func ParseTextUnmarshalerStrict(data []byte, p int, u encoding.TextUnmarshaler) (int, error) {
	if uint(p) >= uint(len(data)) {
		return p, errUnexpectedEnd(p)
	}
	if data[p] != '"' {
		return p, ErrType(data, p, "encoding.TextUnmarshaler")
	}
	s, _, next, err := parseStringBytesStrict(data, p)
	if err != nil {
		return next, err
	}
	if err := u.UnmarshalText(s); err != nil {
		return next, err
	}
	return next, nil
}

// ParseRawStrict is [ParseRaw] under json/v2's rules: the value is checked
// for invalid UTF-8 and duplicate names before it is returned.
func ParseRawStrict(data []byte, p int) (raw []byte, next int, err error) {
	end, err := SkipValueStrict(data, p)
	if err != nil {
		return nil, end, err
	}
	return data[p:end], end, nil
}

// ParseUnmarshalerStrict is [ParseUnmarshaler] under json/v2's rules.
func ParseUnmarshalerStrict(data []byte, p int, u json.Unmarshaler) (int, error) {
	raw, next, err := ParseRawStrict(data, p)
	if err != nil {
		return next, err
	}
	if err := u.UnmarshalJSON(raw); err != nil {
		return next, err
	}
	return next, nil
}

// ParseIntoV2 is [ParseInto] with encoding/json/v2 as the fallback decoder.
func ParseIntoV2(data []byte, p int, v any, strict bool) (int, error) {
	raw, next, err := ParseRawV2(data, p, strict)
	if err != nil {
		return next, err
	}
	if err := jsonv2.Unmarshal(raw, v); err != nil {
		return next, err
	}
	return next, nil
}

// ParseAnyStrict is [ParseAny] under json/v2's rules, interning strings
// through c when it is not nil.
func ParseAnyStrict(data []byte, p int, c *StringCache) (any, int, error) {
	return parseAny(data, p, c, true, false)
}

// strictLevel is what [SkipValueStrict] keeps per open object: where that
// object's names start in the shared list, and a 256 bit filter over the
// names it has seen so far. A name whose filter bit is clear is known to be
// new, so only a hit pays for the scan; with a few dozen names per object
// that turns the k²/2 comparisons of a plain scan into a handful.
type strictLevel struct {
	mark   int
	filter [4]uint64
}

// nameHash is a cheap hash of a member name for [strictLevel]'s filter. The
// first and last words and the length are enough to keep sibling names that
// share a long prefix (profile_sidebar_fill_color, profile_sidebar_border_color)
// apart.
func nameHash(b []byte) uint64 {
	var h uint64
	switch n := len(b); {
	case n >= 8:
		h = binary.LittleEndian.Uint64(b) ^ binary.LittleEndian.Uint64(b[n-8:])*0x9e3779b97f4a7c15
	case n >= 4:
		h = uint64(binary.LittleEndian.Uint32(b)) ^ uint64(binary.LittleEndian.Uint32(b[n-4:]))*0x9e3779b97f4a7c15
	case n >= 2:
		h = uint64(binary.LittleEndian.Uint16(b)) ^ uint64(binary.LittleEndian.Uint16(b[n-2:]))*0x9e3779b97f4a7c15
	case n == 1:
		h = uint64(b[0]) * 0x9e3779b97f4a7c15
	}
	h ^= uint64(len(b)) * 0xff51afd7ed558ccd
	return h ^ h>>29
}

// strictKey parses the member name at p and appends it to names, unless the
// current object, whose names start at names[lv.mark:], already holds it.
func strictKey(data []byte, p int, names [][]byte, lv *strictLevel) ([][]byte, int, error) {
	// ParseKeyStrict's work, without its layers: the name is scanned in
	// place, and only an escaped one is decoded.
	if uint(p) >= uint(len(data)) {
		return names, p, errUnexpectedEnd(p)
	}
	if data[p] != '"' {
		return names, p, errChar(data, p, "looking for beginning of object key string")
	}
	// Two words settle the names of up to fifteen plain bytes, which are
	// most of them (twitter: 26% within the first word, 43% within the
	// second); the scan takes the rest. The second word is only looked
	// at when the first held nothing of interest, so shortString's
	// reasoning about the lowest lane holds for it too.
	end := shortName(data, p)
	hasEscape := false
	var err error
	if end == 0 {
		if end, hasEscape, _, err = scanStringStrict(data, p); err != nil {
			return names, end, err
		}
	}
	name := data[p+1 : end-1]
	if hasEscape {
		out, ok := unquote(name, true)
		if !ok {
			return names, p, ErrSyntax(data, p, "invalid string literal")
		}
		name = out
	}
	// The colon and the one space an indented document puts after it are
	// settled inline; anything else, including the errors, is a call.
	next := AfterName(data, end)
	if next == 0 {
		if next, err = afterKeySlow(data, end); err != nil {
			return names, next, err
		}
	}
	h := nameHash(name)
	w, bit := h>>62, uint64(1)<<(h>>56&63)
	if lv.filter[w]&bit != 0 {
		for _, n := range names[lv.mark:] {
			if string(n) == string(name) {
				return names, p, ErrDuplicateName(data, p, name)
			}
		}
	}
	lv.filter[w] |= bit
	return append(names, name), next, nil
}

// SkipValueStrict is [SkipValue] under json/v2's rules: strings must be valid
// UTF-8 and no object may hold a name twice, at any depth.
//
// A scalar is settled here, with nothing on the stack: most of the values
// a struct decoder skips are the strings and numbers of members it does
// not know, and the arrays an object or array needs would cost each of
// them two kilobytes of zeroing. Those live in [skipCompoundStrict].
func SkipValueStrict(data []byte, p int) (int, error) {
	if uint(p) >= uint(len(data)) {
		return p, errUnexpectedEnd(p)
	}
	switch c := data[p]; c {
	case '{', '[':
		if useSIMD {
			if end := skipCompoundSIMD(data, p, true); end > 0 {
				return end, nil
			}
		}
		return skipCompoundStrict(data, p)
	case '"':
		return skipStringStrict(data, p)
	case 't':
		if !isTrue(data, p) {
			return p, errBeginValue(data, p)
		}
		return p + 4, nil
	case 'f':
		if !isFalse(data, p) {
			return p, errBeginValue(data, p)
		}
		return p + 5, nil
	case 'n':
		if !isNull(data, p) {
			return p, errBeginValue(data, p)
		}
		return p + 4, nil
	default:
		if c != '-' && (c < '0' || c > '9') {
			return p, errBeginValue(data, p)
		}
		return scanNumber(data, p)
	}
}

// skipCompoundStrict is [SkipValueStrict] for the object or array at p.
//
// The names of every open object are kept back to back in one list, with a
// [strictLevel] per non-empty object saying where that object's names start
// and which of them might already be present. Both live in small arrays on
// the stack, so skipping a small object allocates nothing; only a wide or
// deep object spills them to the heap.
func skipCompoundStrict(data []byte, p int) (int, error) {
	var inline [inlineDepth]byte
	stack := inline[:0]
	var namesBuf [64][]byte
	var levelsBuf [16]strictLevel
	names := namesBuf[:0]
	levels := levelsBuf[:0]

	for {
		if uint(p) >= uint(len(data)) {
			return p, errUnexpectedEnd(p)
		}
		switch c := data[p]; c {
		case '{':
			if len(stack) >= MaxDepth {
				return p, ErrSyntax(data, p, "exceeded max depth")
			}
			stack = append(stack, '}')
			p = SkipSpace(data, p+1)
			if uint(p) < uint(len(data)) && data[p] == '}' {
				p++
				stack = stack[:len(stack)-1]
				break
			}
			levels = append(levels, strictLevel{mark: len(names)})
			var err error
			if names, p, err = strictKey(data, p, names, &levels[len(levels)-1]); err != nil {
				return p, err
			}
			continue
		case '[':
			if len(stack) >= MaxDepth {
				return p, ErrSyntax(data, p, "exceeded max depth")
			}
			stack = append(stack, ']')
			p = SkipSpace(data, p+1)
			if uint(p) < uint(len(data)) && data[p] == ']' {
				p++
				stack = stack[:len(stack)-1]
				break
			}
			continue
		case '"':
			end, err := skipStringStrict(data, p)
			if err != nil {
				return end, err
			}
			p = end
		case 't':
			if !isTrue(data, p) {
				return p, errBeginValue(data, p)
			}
			p += 4
		case 'f':
			if !isFalse(data, p) {
				return p, errBeginValue(data, p)
			}
			p += 5
		case 'n':
			if !isNull(data, p) {
				return p, errBeginValue(data, p)
			}
			p += 4
		default:
			if c != '-' && (c < '0' || c > '9') {
				return p, errBeginValue(data, p)
			}
			end, err := scanNumber(data, p)
			if err != nil {
				return end, err
			}
			p = end
		}

		for {
			if len(stack) == 0 {
				return p, nil
			}
			// An indented document has a newline and its indentation
			// before every member and after the last; both are
			// settled without the call (see SkipIndent).
			p = SkipSpace(data, SkipIndent(data, p))
			if uint(p) >= uint(len(data)) {
				return p, errUnexpectedEnd(p)
			}
			closer := stack[len(stack)-1]
			switch data[p] {
			case ',':
				p = SkipSpace(data, SkipIndent(data, p+1))
				if closer == '}' {
					var err error
					if names, p, err = strictKey(data, p, names, &levels[len(levels)-1]); err != nil {
						return p, err
					}
				}
			case closer:
				p++
				stack = stack[:len(stack)-1]
				if closer == '}' {
					names, levels = names[:levels[len(levels)-1].mark], levels[:len(levels)-1]
				}
				continue
			default:
				if closer == '}' {
					return p, errChar(data, p, "after object key:value pair")
				}
				return p, errChar(data, p, "after array element")
			}
			break
		}
	}
}

// The V2 helpers are what the generated odjsonParseV2 calls. Its strict
// argument says whether the bytes still need json/v2's checks: true on the
// direct path, where nothing has looked at them, and false when they came out
// of a jsontext.Decoder, which has already applied whatever the caller asked
// for, including AllowDuplicateNames and AllowInvalidUTF8. Checking again in
// that case would refuse what the caller explicitly allowed.

// parseStringV2 is [ParseStringV2] without the kernel simd_amd64.go puts in
// front of it. It is one body rather than a call to either of the two it
// chooses between, so that a string costs one call less.
func parseStringV2(data []byte, p int, c *StringCache, strict bool) (string, int, error) {
	// A short string — the closing quote inside the word after the
	// opening one, nothing to escape or validate before it — is the
	// common case in a document of member values, and it is taken here,
	// one call up, with the word it was found in stored as it is.
	if uint(p+9) <= uint(len(data)) && data[p] == '"' {
		if end := shortString(load64(data, p+1), p); end > 0 {
			// allocWord, written out: the call would not inline here.
			if c != nil {
				if sl := c.slab; sl != nil && len(sl.free) >= 8 {
					copy(sl.free[:8], data[p+1:p+9])
					s := unsafe.String(unsafe.SliceData(sl.free), end-2-p)
					sl.free = sl.free[end-2-p:]
					return s, end, nil
				}
			}
			return c.allocWordSlow(data[p+1:p+9], end-2-p), end, nil
		}
	}
	if strict {
		return ParseStringStrict(data, p, c)
	}
	return ParseStringWith(data, p, c)
}

// ParseStringInnerV2 is [ParseStringInnerStrict] under strict and
// [ParseStringInner] otherwise.
func ParseStringInnerV2(data []byte, p int, strict bool) ([]byte, int, error) {
	if strict {
		return ParseStringInnerStrict(data, p)
	}
	return ParseStringInner(data, p)
}

// ParseKeyV2 is [ParseKeyStrict] under strict and [ParseKey] otherwise.
func ParseKeyV2(data []byte, p int, strict bool) (key []byte, next int, err error) {
	if strict {
		return ParseKeyStrict(data, p)
	}
	key, _, next, err = ParseKey(data, p)
	return key, next, err
}

// ParseBase64V2 is [ParseBase64Strict] under strict and [ParseBase64]
// otherwise.
func ParseBase64V2(data []byte, p int, strict bool) ([]byte, int, error) {
	if strict {
		return ParseBase64Strict(data, p)
	}
	return ParseBase64(data, p)
}

// ParseNumberStringV2 is [ParseNumberStringStrict] under strict and
// [ParseNumberString] otherwise.
func ParseNumberStringV2(data []byte, p int, strict bool) (string, int, error) {
	if strict {
		return ParseNumberStringStrict(data, p)
	}
	return ParseNumberString(data, p)
}

// ParseTextUnmarshalerV2 is [ParseTextUnmarshalerStrict] under strict and
// [ParseTextUnmarshaler] otherwise.
func ParseTextUnmarshalerV2(data []byte, p int, u encoding.TextUnmarshaler, strict bool) (int, error) {
	if strict {
		return ParseTextUnmarshalerStrict(data, p, u)
	}
	return ParseTextUnmarshaler(data, p, u)
}

// ParseRawV2 is [ParseRawStrict] under strict and [ParseRaw] otherwise.
func ParseRawV2(data []byte, p int, strict bool) (raw []byte, next int, err error) {
	if strict {
		return ParseRawStrict(data, p)
	}
	return ParseRaw(data, p)
}

// ParseUnmarshalerV2 is [ParseUnmarshalerStrict] under strict and
// [ParseUnmarshaler] otherwise.
func ParseUnmarshalerV2(data []byte, p int, u json.Unmarshaler, strict bool) (int, error) {
	if strict {
		return ParseUnmarshalerStrict(data, p, u)
	}
	return ParseUnmarshaler(data, p, u)
}

// ParseAnyV2 is [ParseAnyStrict] under strict and [ParseAnyWith] otherwise.
func ParseAnyV2(data []byte, p int, c *StringCache, strict bool) (any, int, error) {
	return parseAny(data, p, c, strict, false)
}

// SkipValueV2 is [SkipValueStrict] under strict and [SkipValue] otherwise.
func SkipValueV2(data []byte, p int, strict bool) (int, error) {
	if strict {
		return SkipValueStrict(data, p)
	}
	return SkipValue(data, p)
}
