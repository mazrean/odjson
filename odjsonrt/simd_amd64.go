//go:build go1.28 && goexperiment.simdstable && amd64 && !odjson_safe

package odjsonrt

import (
	"math/bits"
	"simd/archsimd"
	"slices"
	"unicode/utf16"
	"unicode/utf8"
	"unsafe"
)

// SIMD kernels, on simd/archsimd (Go 1.28).
//
// They need AVX2 and are selected at run time by [useSIMD]; everything they
// replace stays as the word-at-a-time code it was, for an older toolchain, an
// older CPU, another architecture, GOEXPERIMENT=nosimdstable and the
// odjson_safe tag. A kernel never reports an error of its own: whatever it does
// not accept it hands back, and the scalar code judges the same bytes again
// and names the error and its offset.
//
// archsimd rather than the portable simd package, because simd selects its
// vector width behind a wrapper call that cannot be inlined, and most of the
// strings in a document are shorter than what that call costs.

// useSIMD is a variable rather than a call so that the tests can run both
// sides of every dispatch on one machine.
var useSIMD = archsimd.X86.AVX2()

func load128(b []byte, i int) archsimd.Uint8x16 {
	return archsimd.LoadUint8x16Array((*[16]byte)(b[i : i+16]))
}

func load256(b []byte, i int) archsimd.Uint8x32 {
	return archsimd.LoadUint8x32Array((*[32]byte)(b[i : i+32]))
}

func store128(b []byte, i int, v archsimd.Uint8x16) {
	v.StoreArray((*[16]byte)(b[i : i+16]))
}

func store256(b []byte, i int, v archsimd.Uint8x32) {
	v.StoreArray((*[32]byte)(b[i : i+32]))
}

// The three tables of the lookup UTF-8 validation of Keiser and Lemire
// (Validating UTF-8 In Less Than One Instruction Per Byte, 2020), each
// repeated for the two 128 bit halves a 256 bit shuffle works in. A bit names
// one way two consecutive bytes can be wrong, and is set in all three lookups
// exactly when they are.
const (
	utf8TooShort     = 1 << 0
	utf8TooLong      = 1 << 1
	utf8Overlong3    = 1 << 2
	utf8TooLarge     = 1 << 3
	utf8Surrogate    = 1 << 4
	utf8Overlong2    = 1 << 5
	utf8TooLarge1000 = 1 << 6
	utf8Overlong4    = 1 << 6
	utf8TwoConts     = 1 << 7
	utf8Carry        = utf8TooShort | utf8TooLong | utf8TwoConts
)

func twice(t [16]byte) (r [32]byte) {
	copy(r[:], t[:])
	copy(r[16:], t[:])
	return r
}

var (
	utf8Byte1High = twice([16]byte{
		utf8TooLong, utf8TooLong, utf8TooLong, utf8TooLong,
		utf8TooLong, utf8TooLong, utf8TooLong, utf8TooLong,
		utf8TwoConts, utf8TwoConts, utf8TwoConts, utf8TwoConts,
		utf8TooShort | utf8Overlong2,
		utf8TooShort,
		utf8TooShort | utf8Overlong3 | utf8Surrogate,
		utf8TooShort | utf8TooLarge | utf8TooLarge1000 | utf8Overlong4,
	})
	utf8Byte1Low = twice([16]byte{
		utf8Carry | utf8Overlong3 | utf8Overlong2 | utf8Overlong4,
		utf8Carry | utf8Overlong2,
		utf8Carry,
		utf8Carry,
		utf8Carry | utf8TooLarge,
		utf8Carry | utf8TooLarge | utf8TooLarge1000,
		utf8Carry | utf8TooLarge | utf8TooLarge1000,
		utf8Carry | utf8TooLarge | utf8TooLarge1000,
		utf8Carry | utf8TooLarge | utf8TooLarge1000,
		utf8Carry | utf8TooLarge | utf8TooLarge1000,
		utf8Carry | utf8TooLarge | utf8TooLarge1000,
		utf8Carry | utf8TooLarge | utf8TooLarge1000,
		utf8Carry | utf8TooLarge | utf8TooLarge1000,
		utf8Carry | utf8TooLarge | utf8TooLarge1000 | utf8Surrogate,
		utf8Carry | utf8TooLarge | utf8TooLarge1000,
		utf8Carry | utf8TooLarge | utf8TooLarge1000,
	})
	utf8Byte2High = twice([16]byte{
		utf8TooShort, utf8TooShort, utf8TooShort, utf8TooShort,
		utf8TooShort, utf8TooShort, utf8TooShort, utf8TooShort,
		utf8TooLong | utf8Overlong2 | utf8TwoConts | utf8Overlong3 | utf8TooLarge1000 | utf8Overlong4,
		utf8TooLong | utf8Overlong2 | utf8TwoConts | utf8Overlong3 | utf8TooLarge,
		utf8TooLong | utf8Overlong2 | utf8TwoConts | utf8Surrogate | utf8TooLarge,
		utf8TooLong | utf8Overlong2 | utf8TwoConts | utf8Surrogate | utf8TooLarge,
		utf8TooShort, utf8TooShort, utf8TooShort, utf8TooShort,
	})
)

// cutShort reports whether b[:i], valid up to there, ends inside a sequence.
// i must be at least 3.
func cutShort(b []byte, i int) bool {
	t := b[i-3 : i]
	return t[2] >= 0xC0 || t[1] >= 0xE0 || t[0] >= 0xF0
}

// copyTail copies the last r < 32 bytes of src, which is at least 32 bytes
// long, to d at n, where there is room for 32.
func copyTail(d []byte, n int, src []byte, r int) {
	end := len(src)
	switch {
	case r >= 16:
		store128(d, n, load128(src, end-r))
		store128(d, n+r-16, load128(src, end-16))
	case r >= 8:
		store64(d, n, load64(src, end-r))
		store64(d, n+r-8, load64(src, end-8))
	default:
		store64(d, n, load64(src, end-8)>>(uint(8-r)*8&63))
	}
}

// appendBodySIMD writes src[i:] to d at n as a ModeV2 string body and returns
// how far it got in both. src must be at least simdBody bytes long and i at a
// character boundary, and d must have room for what is left of src and
// simdSlack bytes more.
//
// Every vector is stored before it is judged, as in the scalar loop: source and
// destination advance together between two escapes, so what lands past the
// first byte that needs attention is overwritten by the next store. An escape
// is written here too, from a table, so that nothing in the loops is a call and
// the constants stay in their registers for the whole string.
//
// html adds '<', '>' and '&' to the bytes that are escaped, and sep has a
// U+2028 or U+2029 handed back as bodyScalar. Quote, backslash, '&' and '>'
// differ in their low nibble, so one shuffle looks up which of them a byte
// could be and one compare says whether it is; '<' shares the backslash's
// nibble and has a compare of its own, which the plain modes spend on a second
// look for the quote.
func appendBodySIMD(d []byte, n int, src []byte, i int, html, sep bool) (int, int, bodyStatus) {
	tab, lt := &escapeNibble, byte('"')
	if html {
		tab, lt = &escapeNibbleHTML, '<'
	}
	et := archsimd.LoadUint8x32Array(tab)
	q := archsimd.BroadcastUint8x32(lt)
	sp := archsimd.BroadcastUint8x32(0x1F)
	ss := archsimd.BroadcastInt8x32(0x20)
	// slack is the room d has beyond what is left of src.
	slack := len(d) - n - (len(src) - i)

	// ASCII, a vector a turn.
	for i < len(src) {
		var m uint32
		k := 32
		if i+32 <= len(src) {
			v := load256(src, i)
			store256(d, n, v)
			m = ss.Greater(v.BitsToInt8()).Or(et.LookupModOrZeroGrouped(v.BitsToInt8()).Equal(v)).Or(v.Equal(q)).ToBits()
		} else {
			k = len(src) - i
			v := loadUpTo32(src[i:])
			store256(d, n, v)
			m = ss.Greater(v.BitsToInt8()).Or(et.LookupModOrZeroGrouped(v.BitsToInt8()).Equal(v)).Or(v.Equal(q)).ToBits() << (uint(32-k) & 31) >> (uint(32-k) & 31)
		}
		if m == 0 {
			n += k
			i += k
			continue
		}
		k = bits.TrailingZeros32(m)
		n += k
		i += k
		c := src[i]
		if c >= 0x80 {
			goto text
		}
		store64(d, n, escapeSeq[c&0x7F])
		w := int(escapeLen[c&0x7F])
		n += w
		i++
		if slack -= w - 1; slack < simdSlack {
			return n, i, bodyGrow
		}
	}
	return n, i, bodyDone

text:
	// Text, in any script. It is judged in whole vectors against the ones that
	// start one, two and three bytes back, which are loaded, a load being
	// cheaper here than the two shuffles that would shift them together. The
	// end of a string too short to be reached that way is the scalar code's.
	if len(src) < 35 {
		return n, i, bodyScalar
	}
	t1h := archsimd.LoadUint8x32Array(&utf8Byte1High)
	t1l := archsimd.LoadUint8x32Array(&utf8Byte1Low)
	t2h := archsimd.LoadUint8x32Array(&utf8Byte2High)
	low := archsimd.BroadcastUint8x32(0x0F)
	e0 := archsimd.BroadcastUint8x32(0xE0 - 0x80)
	f0 := archsimd.BroadcastUint8x32(0xF0 - 0x80)
	hi := archsimd.BroadcastUint8x32(0x80)
	// U+2028 and U+2029 are E2 80 A8 and E2 80 A9.
	e2 := archsimd.BroadcastUint8x32(0xE2)
	a9 := archsimd.BroadcastUint8x32(0xA9)
	one := archsimd.BroadcastUint8x32(1)
	for i < 3 {
		// The string's first bytes have nothing before them to load, so its
		// first sixteen are judged from zero on with the bytes before them
		// shifted in: zeros, which are ASCII, as src[:i] is.
		store128(d, n, load128(src, i))
		v := load128(src, 0)
		var zero archsimd.Uint8x16
		p1, p2, p3 := zero.ConcatWindow(v, 15), zero.ConcatWindow(v, 14), zero.ConcatWindow(v, 13)
		sc := t1h.Lo().LookupModOrZero(p1.ReshapeToUint16s().ShiftAllRight(4).ReshapeToUint8s().And(low.Lo()).BitsToInt8()).
			And(t1l.Lo().LookupModOrZero(p1.And(low.Lo()).BitsToInt8())).
			And(t2h.Lo().LookupModOrZero(v.ReshapeToUint16s().ShiftAllRight(4).ReshapeToUint8s().And(low.Lo()).BitsToInt8()))
		must := p2.SubSaturated(e0.Lo()).Or(p3.SubSaturated(f0.Lo())).And(hi.Lo())
		bad := uint32(^must.Equal(sc).ToBits()) >> uint(i&31)
		if sep && p2.Equal(e2.Lo()).And(p1.Equal(hi.Lo())).And(v.Or(one.Lo()).Equal(a9.Lo())).ToBits() != 0 {
			return n, i, bodyScalar
		}
		m := uint32(v.Min(sp.Lo()).Equal(v).Or(et.Lo().LookupModOrZero(v.BitsToInt8()).Equal(v)).Or(v.Equal(q.Lo())).ToBits()) >> uint(i&31)
		if m == 0 {
			if bad != 0 {
				return n, i, bodyInvalid
			}
			n += 16 - i
			i = 16
			break
		}
		k := bits.TrailingZeros32(m)
		if bad&(2<<(uint(k)&31)-1) != 0 {
			return n, i, bodyInvalid
		}
		n += k
		i += k
		c := src[i] & 0x7F
		store64(d, n, escapeSeq[c])
		w := int(escapeLen[c])
		n += w
		i++
		if slack -= w - 1; slack < simdSlack {
			return n, i, bodyGrow
		}
	}
	for i < len(src) {
		at, k, shift := i, 32, uint(0)
		if i+32 > len(src) {
			at = len(src) - 32
			k = len(src) - i
			shift = uint(32-k) & 31
			copyTail(d, n, src, k)
		}
		v := load256(src, at)
		if shift == 0 {
			store256(d, n, v)
		}
		p1 := load256(src, at-1)
		sc := t1h.LookupModOrZeroGrouped(p1.ReshapeToUint16s().ShiftAllRight(4).ReshapeToUint8s().And(low).BitsToInt8()).
			And(t1l.LookupModOrZeroGrouped(p1.And(low).BitsToInt8())).
			And(t2h.LookupModOrZeroGrouped(v.ReshapeToUint16s().ShiftAllRight(4).ReshapeToUint8s().And(low).BitsToInt8()))
		p2 := load256(src, at-2)
		if sep && p2.Equal(e2).And(p1.Equal(hi)).And(v.Or(one).Equal(a9)).ToBits() != 0 {
			// A line separator, which may have begun in the last vector.
			for src[i]&0xC0 == 0x80 {
				n--
				i--
			}
			return n, i, bodyScalar
		}
		must := p2.SubSaturated(e0).Or(load256(src, at-3).SubSaturated(f0)).And(hi)
		bad := ^must.Equal(sc).ToBits() >> shift
		m := v.Min(sp).Equal(v).Or(et.LookupModOrZeroGrouped(v.BitsToInt8()).Equal(v)).Or(v.Equal(q)).ToBits() >> shift
		if m == 0 {
			if bad != 0 {
				return n, i, bodyInvalid
			}
			n += k
			i += k
			continue
		}
		// A sequence the escape cuts short is reported in the escape's own
		// lane; what is reported above it is judged again with what follows.
		k = bits.TrailingZeros32(m)
		if bad&(2<<(uint(k)&31)-1) != 0 {
			return n, i, bodyInvalid
		}
		n += k
		i += k
		c := src[i] & 0x7F
		store64(d, n, escapeSeq[c])
		w := int(escapeLen[c])
		n += w
		i++
		if slack -= w - 1; slack < simdSlack {
			return n, i, bodyGrow
		}
	}
	if cutShort(src, i) {
		return n, i, bodyInvalid
	}
	return n, i, bodyDone
}

// loadUpTo32 loads the first n bytes of b, 1 to 32 of them, into the low
// lanes of a vector. What the lanes above hold is anybody's: the caller masks
// it out of what it learns, and overwrites it where it stores it.
func loadUpTo32(b []byte) archsimd.Uint8x32 {
	if p := unsafe.Pointer(unsafe.SliceData(b)); overread && uintptr(p)&4095 <= 4096-32 {
		return archsimd.LoadUint8x32Array((*[32]byte)(p))
	}
	return loadUpTo32Copy(b)
}

//go:noinline
func loadUpTo32Copy(b []byte) archsimd.Uint8x32 {
	var t [32]byte
	copy(t[:], b)
	return archsimd.LoadUint8x32Array(&t)
}

// appendPlainSIMD stores src, 1 to 64 bytes long, to d at n and reports
// whether it is the string's body as it stands: ASCII with nothing to escape,
// as nearly all short strings are. There is one branch on the length, at 32:
// the lengths of a document's strings are spread around every smaller
// boundary, and a branch there is one mispredicted. d needs room for 32
// bytes, or for all of src.
func appendPlainSIMD(d []byte, n int, src []byte, html bool) bool {
	tab, lt := &escapeNibble, byte('"')
	if html {
		tab, lt = &escapeNibbleHTML, '<'
	}
	et := archsimd.LoadUint8x32Array(tab)
	q := archsimd.BroadcastUint8x32(lt)
	sp := archsimd.BroadcastInt8x32(0x20)
	if len(src) <= 32 {
		v := loadUpTo32(src)
		// What the load found past the string is nobody's to see in d.
		store256(d, n, v.And(load256(tailMask[:], 32-len(src))))
		m := sp.Greater(v.BitsToInt8()).Or(et.LookupModOrZeroGrouped(v.BitsToInt8()).Equal(v)).Or(v.Equal(q)).ToBits()
		return m<<(uint(32-len(src))&31) == 0
	}
	v, w := load256(src, 0), load256(src, len(src)-32)
	store256(d, n, v)
	store256(d, n+len(src)-32, w)
	return sp.Greater(v.BitsToInt8()).Or(et.LookupModOrZeroGrouped(v.BitsToInt8()).Equal(v)).Or(v.Equal(q)).
		Or(sp.Greater(w.BitsToInt8())).Or(et.LookupModOrZeroGrouped(w.BitsToInt8()).Equal(w)).Or(w.Equal(q)).
		ToBits() == 0
}

// unescapeSIMD decodes a string's text into out from i, a backslash, for as
// long as it is ASCII and the escapes stand for one character of their own,
// and returns where it stopped: at the closing quote, or at anything the
// scalar loop has to judge. Runs between escapes are short where there are
// many, so each is one vector stored whole, whatever its length.
func unescapeSIMD(data []byte, i int, out []byte) (int, []byte) {
	et := archsimd.LoadUint8x32Array(&escapeNibble)
	sp := archsimd.BroadcastInt8x32(0x20)
	n := len(out)
	for i+32 <= len(data) {
		if cap(out)-n < 40 {
			out = slices.Grow(out[:n], max(256, cap(out)))
		}
		d := out[:cap(out)]
		if data[i] == '\\' {
			if e := data[i+1]; e != 'u' {
				c := unescapeByte[e]
				if c == 0 {
					break
				}
				d[n] = c
				n++
				i += 2
			} else {
				r, bad := hex4(data, i+2)
				if bad >= 0 || utf16.IsSurrogate(r) {
					break
				}
				n = len(utf8.AppendRune(d[:n], r))
				i += 6
			}
			// Escapes come in pairs ("\r\n") often enough to look.
			if data[i] == '\\' {
				continue
			}
			if i+32 > len(data) {
				break
			}
		}
		v := load256(data, i)
		store256(d, n, v)
		m := sp.Greater(v.BitsToInt8()).Or(et.LookupModOrZeroGrouped(v.BitsToInt8()).Equal(v)).ToBits()
		if m == 0 {
			n += 32
			i += 32
			continue
		}
		k := bits.TrailingZeros32(m)
		n += k
		i += k
		if data[i] != '\\' {
			break
		}
	}
	return i, out[:n]
}

// unescapeByte is what a two character escape stands for, by its second.
var unescapeByte = [256]byte{'"': '"', '\\': '\\', '/': '/', 'b': '\b', 'f': '\f', 'n': '\n', 'r': '\r', 't': '\t'}

// appendShortSIMD is [appendBodySIMD] for a string of 1 to 32 bytes that
// [appendPlainSIMD] has stored to d at n and declined, which leaves text that
// is not ASCII, mostly. The lanes past the string are cleared, so its length
// costs no branch here either, and a character cut short at its end is one
// followed by a zero. The bytes before each byte are read back from d, where
// the quote stands before the string; whatever is further back can only make
// the judgement stricter. bodyDone means there was nothing to escape and the
// text is valid; anything else leaves the string to the scalar code from its
// start.
func appendShortSIMD(d []byte, n int, src []byte, html, sep bool) bodyStatus {
	if n < 3 {
		return bodyScalar
	}
	tab, lt := &escapeNibble, byte('"')
	if html {
		tab, lt = &escapeNibbleHTML, '<'
	}
	v := loadUpTo32(src).And(load256(tailMask[:], 32-len(src)))
	et := archsimd.LoadUint8x32Array(tab)
	stop := v.Min(archsimd.BroadcastUint8x32(0x1F)).Equal(v).
		Or(et.LookupModOrZeroGrouped(v.BitsToInt8()).Equal(v)).
		Or(v.Equal(archsimd.BroadcastUint8x32(lt)))
	if stop.ToBits()<<(uint(32-len(src))&31) != 0 {
		return bodyScalar
	}
	store256(d, n, v)
	p1, p2, p3 := load256(d, n-1), load256(d, n-2), load256(d, n-3)
	hi := archsimd.BroadcastUint8x32(0x80)
	if sep && p2.Equal(archsimd.BroadcastUint8x32(0xE2)).And(p1.Equal(hi)).
		And(v.Or(archsimd.BroadcastUint8x32(1)).Equal(archsimd.BroadcastUint8x32(0xA9))).ToBits() != 0 {
		return bodyScalar
	}
	low := archsimd.BroadcastUint8x32(0x0F)
	sc := archsimd.LoadUint8x32Array(&utf8Byte1High).LookupModOrZeroGrouped(p1.ReshapeToUint16s().ShiftAllRight(4).ReshapeToUint8s().And(low).BitsToInt8()).
		And(archsimd.LoadUint8x32Array(&utf8Byte1Low).LookupModOrZeroGrouped(p1.And(low).BitsToInt8())).
		And(archsimd.LoadUint8x32Array(&utf8Byte2High).LookupModOrZeroGrouped(v.ReshapeToUint16s().ShiftAllRight(4).ReshapeToUint8s().And(low).BitsToInt8()))
	must := p2.SubSaturated(archsimd.BroadcastUint8x32(0xE0 - 0x80)).
		Or(p3.SubSaturated(archsimd.BroadcastUint8x32(0xF0 - 0x80))).And(hi)
	if ^must.Equal(sc).ToBits() != 0 || (len(src) == 32 && cutShort(src, 32)) {
		return bodyScalar
	}
	return bodyDone
}

// tailMask, read from 32-n, keeps the first n lanes of a vector.
var tailMask = func() (t [64]byte) {
	for i := range 32 {
		t[i] = 0xFF
	}
	return
}()

// escapeNibble holds, at the low nibble of each byte it stands for, a byte
// that ends a run in a string, and elsewhere a byte that no byte with that low
// nibble equals.
var escapeNibble, escapeNibbleHTML = func() (plain, html [32]byte) {
	var t [16]byte
	for i := range t {
		t[i] = 0xFF
	}
	t[0xF] = 0
	t['"'&0xF], t['\\'&0xF] = '"', '\\'
	plain = twice(t)
	t['&'&0xF], t['>'&0xF] = '&', '>'
	return plain, twice(t)
}()

// skipText returns how far data is a string's text from i on, a character
// boundary inside a literal: the bytes before the index it returns hold no
// quote, backslash or control byte and are valid UTF-8, and the index is a
// character boundary again. It is the first byte that ends the run whenever
// that is more than a vector away from the end of the input, and may be
// earlier otherwise, or when the text is not valid: the scalar scan goes on
// from there either way, and is what reports an error.
func skipText(data []byte, i int) int {
	if i < 3 {
		return i
	}
	et := archsimd.LoadUint8x32Array(&escapeNibble)
	ss := archsimd.BroadcastInt8x32(0x20)
	for {
		if i+32 > len(data) {
			return i
		}
		v := load256(data, i)
		m := ss.Greater(v.BitsToInt8()).Or(et.LookupModOrZeroGrouped(v.BitsToInt8()).Equal(v)).ToBits()
		if m != 0 {
			i += bits.TrailingZeros32(m)
			if data[i] < 0x80 {
				return i
			}
			break
		}
		i += 32
	}
	// The judgement of appendBodySIMD's text loop. What stands before the
	// literal's first byte is its quote and what may precede a value, or the
	// escape the scan has just passed: ASCII as far back as it matters.
	t1h := archsimd.LoadUint8x32Array(&utf8Byte1High)
	t1l := archsimd.LoadUint8x32Array(&utf8Byte1Low)
	t2h := archsimd.LoadUint8x32Array(&utf8Byte2High)
	low := archsimd.BroadcastUint8x32(0x0F)
	e0 := archsimd.BroadcastUint8x32(0xE0 - 0x80)
	f0 := archsimd.BroadcastUint8x32(0xF0 - 0x80)
	hi := archsimd.BroadcastUint8x32(0x80)
	sp := archsimd.BroadcastUint8x32(0x1F)
	start := i
	for i+32 <= len(data) {
		v := load256(data, i)
		p1 := load256(data, i-1)
		sc := t1h.LookupModOrZeroGrouped(p1.ReshapeToUint16s().ShiftAllRight(4).ReshapeToUint8s().And(low).BitsToInt8()).
			And(t1l.LookupModOrZeroGrouped(p1.And(low).BitsToInt8())).
			And(t2h.LookupModOrZeroGrouped(v.ReshapeToUint16s().ShiftAllRight(4).ReshapeToUint8s().And(low).BitsToInt8()))
		must := load256(data, i-2).SubSaturated(e0).Or(load256(data, i-3).SubSaturated(f0)).And(hi)
		bad := ^must.Equal(sc).ToBits()
		m := v.Min(sp).Equal(v).Or(et.LookupModOrZeroGrouped(v.BitsToInt8()).Equal(v)).ToBits()
		if m != 0 {
			k := bits.TrailingZeros32(m)
			if bad&(2<<(uint(k)&31)-1) != 0 {
				break
			}
			return i + k
		}
		if bad != 0 {
			break
		}
		i += 32
	}
	// Back onto the lead of the character the last vector cut, if it did.
	for i > start && data[i-1] >= 0x80 {
		i--
		if data[i] >= 0xC0 {
			break
		}
	}
	return i
}

// ParseStringV2 is [ParseStringStrict] under strict and [ParseStringWith]
// otherwise. It is one body rather than a call to either, so that a string
// on the direct path costs the generated decoder a single call.
func ParseStringV2(data []byte, p int, c *StringCache, strict bool) (string, int, error) {
	// A string of up to 31 plain bytes, which most values are, is one vector:
	// stored at the slab's tail as it is loaded, and kept if the first byte of
	// interest in it is the closing quote. There is no length to branch on.
	if useSIMD && c != nil && uint(p+33) <= uint(len(data)) && data[p] == '"' {
		if sl := c.slab; sl != nil && len(sl.free) >= 32 {
			v := load256(data, p+1)
			store256(sl.free, 0, v)
			et := archsimd.LoadUint8x32Array(&escapeNibble)
			m := archsimd.BroadcastInt8x32(0x20).Greater(v.BitsToInt8()).
				Or(et.LookupModOrZeroGrouped(v.BitsToInt8()).Equal(v)).ToBits()
			if m != 0 {
				if k := bits.TrailingZeros32(m); data[p+1+k] == '"' {
					s := unsafe.String(unsafe.SliceData(sl.free), k)
					sl.free = sl.free[k:]
					return s, p + 2 + k, nil
				}
			} else if s := parseLong(data, p+33, sl); s != "" {
				return s, p + 2 + len(s), nil
			}
		}
	}
	return parseStringV2(data, p, c, strict)
}

// parseLong goes on with a string whose first 32 bytes, those before i, are
// plain and stored at the slab's tail, the same way, and returns "" when the
// slab has no room for it or anything but its quote ends it.
func parseLong(data []byte, i int, sl *slab) string {
	et := archsimd.LoadUint8x32Array(&escapeNibble)
	sp := archsimd.BroadcastInt8x32(0x20)
	free := sl.free
	for at := 32; at+32 <= len(free) && at < slabMax && i+32 <= len(data); at += 32 {
		v := load256(data, i)
		store256(free, at, v)
		if m := sp.Greater(v.BitsToInt8()).Or(et.LookupModOrZeroGrouped(v.BitsToInt8()).Equal(v)).ToBits(); m != 0 {
			k := bits.TrailingZeros32(m)
			if data[i+k] != '"' {
				break
			}
			sl.free = free[at+k:]
			return unsafe.String(unsafe.SliceData(free), at+k)
		}
		i += 32
	}
	return ""
}

// skipSpaceSlow consumes an actual run of whitespace: a vector holds the
// newline and the indentation of nearly every line, whatever its depth, and
// its length is counted rather than branched on.
func skipSpaceSlow(data []byte, p int) int {
	if useSIMD {
		for uint(p+32) <= uint(len(data)) {
			v := load256(data, p)
			m := ^archsimd.LoadUint8x32Array(&spaceNibble).LookupModOrZeroGrouped(v.BitsToInt8()).Equal(v).ToBits()
			if m != 0 {
				return p + bits.TrailingZeros32(m)
			}
			p += 32
		}
	}
	return skipSpaceWords(data, p)
}
