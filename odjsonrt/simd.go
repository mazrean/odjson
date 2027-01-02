package odjsonrt

import (
	"slices"
	"strings"
)

// What the SIMD kernels of simd_amd64.go share with the code that calls them,
// and with the stubs of simd_none.go where they do not exist.

const (
	// simdBody is the length from which a string body goes to a kernel.
	simdBody = 32
	// simdSlack is the room past the source's length a kernel stores into: a
	// vector, and an escape sequence.
	simdSlack = 32 + 8
)

// bodyStatus says why [appendBodySIMD] returned.
type bodyStatus uint8

const (
	bodyDone    bodyStatus = iota // all of the source is written
	bodyGrow                      // escapes have used up the slack
	bodyScalar                    // the scalar loop has to take it from here
	bodyInvalid                   // the source is not valid UTF-8
)

// escapeSeq and escapeLen are appendEscape as a table: the sequence for an
// ASCII byte JSON does not allow in a string, in the low bytes of a word.
var escapeSeq, escapeLen = func() (seq [128]uint64, n [128]uint8) {
	for c := range seq {
		if c >= 0x20 && !strings.ContainsRune(`"\<>&`, rune(c)) {
			continue
		}
		b := appendEscape(nil, byte(c))
		n[c] = uint8(len(b))
		seq[c] = load64(append(b, make([]byte, 8)...), 0)
	}
	return
}()

// appendBodyWhole appends src, which is not empty, as a string body under
// the escaping html and sep select (see [appendBodySIMD]), and reports whether
// it did. It does not when src is not valid UTF-8, and under sep when it holds
// a line separator: what the
// modes do about those differs, and is left to their own loops, which start
// again from the beginning. dst is then as it was.
func appendBodyWhole(dst, src []byte, html, sep bool) ([]byte, bool) {
	n, i := len(dst), 0
	if len(src) <= 2*simdBody {
		if cap(dst)-n < 2*simdBody {
			dst = slices.Grow(dst, 2*simdBody)
		}
		if appendPlainSIMD(dst[:cap(dst)], n, src, html) {
			return dst[:n+len(src)], true
		}
	}
	if len(src) <= simdBody {
		if appendShortSIMD(dst[:cap(dst)], n, src, html, sep) != bodyDone {
			return dst, false
		}
		return dst[:n+len(src)], true
	}
	mark := n
	for {
		if cap(dst)-n < len(src)-i+simdSlack {
			dst = slices.Grow(dst[:n], len(src)-i+2*simdSlack)
		}
		var st bodyStatus
		n, i, st = appendBodySIMD(dst[:cap(dst)], n, src, i, html, sep)
		switch st {
		case bodyDone:
			return dst[:n], true
		case bodyScalar, bodyInvalid:
			return dst[:mark], false
		}
	}
}
