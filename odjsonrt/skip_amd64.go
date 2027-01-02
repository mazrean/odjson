//go:build go1.28 && goexperiment.simdstable && amd64 && !odjson_safe

package odjsonrt

import (
	"math/bits"
	"simd/archsimd"
	"slices"
	"sync"
	"unsafe"
)

// Skipping an object or an array by its token positions.
//
// The scalar skip walks the bytes, and every token it passes is a scan whose
// start waits on the end of the one before. Here the document is read sixty
// four bytes at a time without regard to what is in it, as simdjson's first
// stage reads it (Langdale and Lemire, Parsing Gigabytes of JSON per Second,
// 2019): a vector comparison per class of byte gives a bit per byte, the
// unescaped quotes give the bytes inside strings, and what is left is the
// position of every token. The grammar and the member names are then judged
// over those positions, which hold no whitespace and nothing from inside a
// string.
//
// It runs over the document a chunk at a time, a small one first, so that a
// small value is not made to pay for what follows it. It accepts or it
// declines; declining, on anything malformed and on the few well formed things
// it does not handle, sends the caller to the scalar skip from the start.

const (
	skipChunkMin = 128
	skipChunkMax = 1024
	// skipAhead is how many tokens the loop below looks at between two
	// checks that they are there: a name's two quotes, its colon, its value's
	// two quotes, and what follows.
	skipAhead = 8
)

// skipLevel is an open object or array.
type skipLevel struct {
	mark   int // where the object's names start
	object bool
}

type skipName struct{ start, end uint32 }

type skipState struct {
	tokens [skipAhead + skipChunkMax + 64 + skipAhead]uint32
	// slashes has a bit per byte of the last blocks read, set at a backslash.
	// It is a ring over the block numbers, counted from first, and reaches back
	// further than any token still in the list.
	slashes [2 * skipChunkMax / 64]uint64
	first   int
	levels  []skipLevel
	// names are the member names of every open object, back to back, and
	// hashes theirs, which is what is compared first.
	names  []skipName
	hashes []uint16

	// The tokenizer's position and what it carries from block to block.
	next     int    // offset of the next block
	chunk    int    // how much to read at the next refill
	inString uint64 // all ones inside a string
	escaped  uint64 // one when the next block's first byte is escaped
	low      int    // where the \u of a low surrogate is due, or 0
	done     bool   // the input is exhausted
}

var skipPool = sync.Pool{New: func() any {
	return &skipState{levels: make([]skipLevel, 0, 32), names: make([]skipName, 0, 128), hashes: make([]uint16, 0, 128)}
}}

// structNibble holds, at the low nibble of each of ':', '{', ',' and '}', that
// byte; '[' and ']' are the braces with bit five clear. spaceNibble holds
// JSON's four whitespace bytes the same way.
var structNibble, spaceNibble = func() (s, w [32]byte) {
	var a, b [16]byte
	for i := range a {
		a[i], b[i] = 0xFF, 0xFF
	}
	a[0xF], b[0xF] = 0, 0
	a[0xA], a[0xB], a[0xC], a[0xD] = ':', '{', ',', '}'
	b[0x0], b[0x9], b[0xA], b[0xD] = ' ', '\t', '\n', '\r'
	return twice(a), twice(b)
}()

// tokenize appends the positions of the tokens in the next chunk of data to
// st.tokens at n and returns their new number, or -1 to decline. A string is
// two tokens, its quotes; a number or a literal is one, its first byte.
func (st *skipState) tokenize(data []byte, n int, strict bool) int {
	structs := archsimd.LoadUint8x32Array(&structNibble)
	spaces := archsimd.LoadUint8x32Array(&spaceNibble)
	bit5 := archsimd.BroadcastUint8x32(0x20)
	quote := archsimd.BroadcastUint8x32('"')
	slash := archsimd.BroadcastUint8x32('\\')
	ctrl := archsimd.BroadcastUint8x32(0x1F)
	t1h := archsimd.LoadUint8x32Array(&utf8Byte1High)
	t1l := archsimd.LoadUint8x32Array(&utf8Byte1Low)
	t2h := archsimd.LoadUint8x32Array(&utf8Byte2High)
	nib := archsimd.BroadcastUint8x32(0x0F)
	e0 := archsimd.BroadcastUint8x32(0xE0 - 0x80)
	f0 := archsimd.BroadcastUint8x32(0xF0 - 0x80)
	top := archsimd.BroadcastUint8x32(0x80)

	limit := st.next + st.chunk
	if st.chunk < skipChunkMax {
		st.chunk *= 2
	}
	var last [3 + 64]byte
	prevScalar := uint64(0)
	if st.next > 0 {
		// Whether the byte before the block continues into it as a scalar.
		if st.inString == 0 && !endsScalar[data[st.next-1]] {
			prevScalar = 1
		}
	}
	for st.next < limit {
		at := st.next
		src := data
		i := at
		if at < 3 || at+64 > len(data) {
			// The first block and the last, with spaces for the bytes they
			// look at that are not there.
			last = blankBlock
			from := min(at, 3)
			copy(last[3-from:], data[at-from:])
			src, i = last[:], 3
			st.done = at+64 >= len(data)
		}
		a, b := load256(src, i), load256(src, i+32)
		pair := func(x, y archsimd.Mask8x32) uint64 {
			return uint64(x.ToBits()) | uint64(y.ToBits())<<32
		}
		q := pair(a.Equal(quote), b.Equal(quote))
		bs := pair(a.Equal(slash), b.Equal(slash))
		sc := pair(structs.LookupModOrZeroGrouped(a.BitsToInt8()).Equal(a.Or(bit5)), structs.LookupModOrZeroGrouped(b.BitsToInt8()).Equal(b.Or(bit5)))
		ws := pair(spaces.LookupModOrZeroGrouped(a.BitsToInt8()).Equal(a), spaces.LookupModOrZeroGrouped(b.BitsToInt8()).Equal(b))
		ct := pair(a.Min(ctrl).Equal(a), b.Min(ctrl).Equal(b))

		st.slashes[uint(at-st.first)/64%uint(len(st.slashes))] = bs
		if bs|st.escaped != 0 {
			// Which bytes a backslash escapes: the ones after a run of an
			// odd number of them.
			const even = 0x5555555555555555
			run := bs &^ st.escaped
			follows := run<<1 | st.escaped
			sum, carry := bits.Add64(run&^even&^follows, run, 0)
			st.escaped = carry
			esc := (even ^ sum<<1) & follows
			q &^= esc
			for m := esc; m != 0; m &= m - 1 {
				if !st.escape(data, at+bits.TrailingZeros64(m), strict) {
					return -1
				}
			}
		}
		// The bytes from each opening quote up to its closing one.
		in := q ^ q<<1
		in ^= in << 2
		in ^= in << 4
		in ^= in << 8
		in ^= in << 16
		in ^= in << 32
		in ^= st.inString
		st.inString = uint64(int64(in) >> 63)
		if ct&in != 0 {
			return -1
		}
		if strict {
			if high := a.Or(b).And(top); !high.IsZero() || src[i-1] >= 0x80 {
				p1, r1 := load256(src, i-1), load256(src, i+31)
				sa := t1h.LookupModOrZeroGrouped(p1.ReshapeToUint16s().ShiftAllRight(4).ReshapeToUint8s().And(nib).BitsToInt8()).
					And(t1l.LookupModOrZeroGrouped(p1.And(nib).BitsToInt8())).
					And(t2h.LookupModOrZeroGrouped(a.ReshapeToUint16s().ShiftAllRight(4).ReshapeToUint8s().And(nib).BitsToInt8()))
				sb := t1h.LookupModOrZeroGrouped(r1.ReshapeToUint16s().ShiftAllRight(4).ReshapeToUint8s().And(nib).BitsToInt8()).
					And(t1l.LookupModOrZeroGrouped(r1.And(nib).BitsToInt8())).
					And(t2h.LookupModOrZeroGrouped(b.ReshapeToUint16s().ShiftAllRight(4).ReshapeToUint8s().And(nib).BitsToInt8()))
				ma := load256(src, i-2).SubSaturated(e0).Or(load256(src, i-3).SubSaturated(f0)).And(top)
				mb := load256(src, i+30).SubSaturated(e0).Or(load256(src, i+29).SubSaturated(f0)).And(top)
				if !ma.Xor(sa).Or(mb.Xor(sb)).IsZero() {
					return -1
				}
			}
		}
		scalar := ^(sc | ws | in | q)
		m := sc&^in | q | scalar&^(scalar<<1|prevScalar)
		prevScalar = scalar >> 63

		// The positions, eight at a time whether there are eight or not: how
		// many there are is only known from the data.
		cnt := bits.OnesCount64(m)
		out := st.tokens[n : n+64]
		base := uint32(at)
		for k := 0; k < cnt; k += 8 {
			o := out[k&56 : k&56+8]
			o[0] = base + uint32(bits.TrailingZeros64(m))
			m &= m - 1
			o[1] = base + uint32(bits.TrailingZeros64(m))
			m &= m - 1
			o[2] = base + uint32(bits.TrailingZeros64(m))
			m &= m - 1
			o[3] = base + uint32(bits.TrailingZeros64(m))
			m &= m - 1
			o[4] = base + uint32(bits.TrailingZeros64(m))
			m &= m - 1
			o[5] = base + uint32(bits.TrailingZeros64(m))
			m &= m - 1
			o[6] = base + uint32(bits.TrailingZeros64(m))
			m &= m - 1
			o[7] = base + uint32(bits.TrailingZeros64(m))
			m &= m - 1
		}
		n += cnt
		st.next = at + 64
		if st.done {
			break
		}
	}
	return n
}

// escape judges the byte at i, which a backslash precedes: the escape has to
// be one JSON knows, its digits have to be digits and, under json/v2's rules,
// a surrogate has to be half of a pair.
func (st *skipState) escape(data []byte, i int, strict bool) bool {
	if uint(i+4) >= uint(len(data)) {
		return false
	}
	switch data[i] {
	case '"', '\\', '/', 'b', 'f', 'n', 'r', 't':
		return true
	case 'u':
	default:
		return false
	}
	r, bad := hex4(data, i+1)
	if bad >= 0 {
		return false
	}
	if !strict || r < 0xD800 || r > 0xDFFF {
		return true
	}
	if r >= 0xDC00 {
		return st.low == i
	}
	if uint(i+6) >= uint(len(data)) || data[i+5] != '\\' || data[i+6] != 'u' {
		return false
	}
	// The low half is judged when its own turn comes, right after this.
	st.low = i + 6
	return lowSurrogateAt(data, i+7)
}

func lowSurrogateAt(data []byte, i int) bool {
	if uint(i+3) >= uint(len(data)) {
		return false
	}
	r, bad := hex4(data, i)
	return bad < 0 && r >= 0xDC00 && r <= 0xDFFF
}

// endsScalar marks the bytes that may follow a number or a literal.
var endsScalar = func() (t [256]bool) {
	for _, c := range " \t\r\n,:{}[]\"" {
		t[c] = true
	}
	return
}()

// skipCompoundSIMD returns the end of the object or array at p, or -1 for the
// scalar skip to judge it.
func skipCompoundSIMD(data []byte, p int, strict bool) int {
	if len(data)-p < 64 || len(data) >= 1<<31 {
		return -1
	}
	st := skipPool.Get().(*skipState)
	st.next, st.first, st.chunk = p, p, skipChunkMin
	st.inString, st.escaped, st.low, st.done = 0, 0, 0, false
	end := st.skip(data, strict)
	skipPool.Put(st)
	return end
}

// refill moves the tokens from k on to the front of the list and reads on
// until there are skipAhead of them, and returns their number, or -1. At the
// end of the input it fills the list up with the position of the value's own
// first byte, which is a token again nowhere and which skip looks out for. It
// also makes room for the names those tokens may hold.
func (st *skipState) refill(data []byte, k, n int, strict bool) int {
	copy(st.tokens[:skipAhead], st.tokens[k:n])
	n -= k
	for n < skipAhead {
		if st.done {
			if n == 0 {
				return -1
			}
			for ; n < skipAhead; n++ {
				st.tokens[n] = uint32(st.first)
			}
			return n
		}
		if useSIMD512 {
			n = st.tokenize512(data, n, strict)
		} else {
			n = st.tokenize(data, n, strict)
		}
		if n < 0 {
			return -1
		}
	}
	st.names = slices.Grow(st.names, n)
	st.hashes = slices.Grow(st.hashes, n+16)
	return n
}

// skipHash hashes a member name's first sixteen bytes, its last eight and its
// length. The words are loaded whole and masked, so that names of every length
// take the same path; p must have sixteen bytes to read.
func skipHash(p unsafe.Pointer, n uint) uint16 {
	mk := &skipMask[min(n, 16)]
	a := *(*uint64)(p) & mk[0]
	b := *(*uint64)(unsafe.Add(p, 8)) & mk[1]
	c := *(*uint64)(unsafe.Add(p, max(n, 8)-8)) & mk[0]
	h := (a+uint64(n))*0x9e3779b97f4a7c15 ^ (b^bits.RotateLeft64(c, 29))*0xff51afd7ed558ccd
	return uint16(h >> 48)
}

// repeated reports whether two of the names from mark on are the same. Every
// hash is compared with all the ones after it, sixteen at a time: most objects
// have a dozen names, and a filter costs each of them a load and a store that
// wait on the name before. hashes must have room for sixteen more.
func repeated(data []byte, names []skipName, hashes []uint16, mark int) bool {
	n := len(hashes)
	hs := hashes[mark : n+16 : cap(hashes)]
	n -= mark
	// What lies past the end is left from objects already closed, whose names
	// are often the very same.
	// A vector and not a mask: moving a mask of sixteen bit lanes into a
	// register takes AVX-512.
	var same archsimd.Int16x16
	archsimd.Uint16x16{}.StoreArray((*[16]uint16)(hs[n:]))
	for i := 1; i < n; i++ {
		h := archsimd.BroadcastUint16x16(hs[i-1])
		for j := i; j < n; j += 16 {
			same = same.Or(archsimd.LoadUint16x16Array((*[16]uint16)(hs[j : j+16])).Equal(h).ToInt16x16())
		}
	}
	return !same.IsZero() && repeatedSlow(data, names[mark:], hs[:n])
}

// repeatedSlow settles by the names what repeated found among the hashes.
func repeatedSlow(data []byte, names []skipName, hashes []uint16) bool {
	for i, h := range hashes {
		for j := i + 1; j < len(hashes); j++ {
			if a, b := names[i], names[j]; h == hashes[j] && string(data[a.start:a.end]) == string(data[b.start:b.end]) {
				return true
			}
		}
	}
	return false
}

// blankBlock is what the tokenizers fill a block up with.
var blankBlock = func() (t [3 + 64]byte) {
	for i := range t {
		t[i] = ' '
	}
	return
}()

var skipMask = func() (t [17][2]uint64) {
	for n := range t {
		for k := range n {
			t[n][k/8] |= 0xFF << (k % 8 * 8)
		}
	}
	return
}()

// members passes over the members of an object from token k on for as long as
// their values are strings, numbers and literals with a comma after them, and
// returns where it stopped: at a member's first token, whatever it is. It is
// the loop the skip spends its time in, and a function of its own to keep what
// it works on in registers.
//
// Every token is a position inside data (see refill), which is what lets the
// bytes there be read without a test each.
func (st *skipState) members(data []byte, k, n int, strict bool) int {
	dp := unsafe.Pointer(unsafe.SliceData(data))
	nn := len(st.names)
	names, hashes := unsafe.Pointer(unsafe.SliceData(st.names)), unsafe.Pointer(unsafe.SliceData(st.hashes))
	end := uint(len(data) - 32)
	for k+skipAhead <= n {
		tk := (*[skipAhead]uint32)(unsafe.Add(unsafe.Pointer(&st.tokens), uintptr(k)*4))
		s, e, v := uint(tk[0])+1, uint(tk[1]), uint(tk[3])
		if *(*byte)(unsafe.Add(dp, s-1)) != '"' || *(*byte)(unsafe.Add(dp, tk[2])) != ':' || v >= end {
			break
		}
		step := 5
		after := tk[4]
		switch c := *(*byte)(unsafe.Add(dp, v)); {
		case c == '"':
			step = 6
			after = tk[5]
		case c >= 'f':
			l := &skipLiterals[c>>2&7]
			w := *(*uint64)(unsafe.Add(dp, v))
			if w&l.mask != l.word || !endsScalar[byte(w>>(l.size&63))] {
				goto out
			}
		case c-'0' <= 9 && endsScalar[*(*byte)(unsafe.Add(dp, v+1))]:
		case c == '-' || c-'0' <= 9:
			i, ok := scanNumberIn(data, int(v))
			if !ok || uint(i) >= uint(len(data)) || !endsScalar[data[i]] {
				goto out
			}
		default:
			goto out
		}
		if *(*byte)(unsafe.Add(dp, after)) != ',' {
			break
		}
		if strict {
			if st.slashed(s, e) && !plainName(data[s:e]) {
				break
			}
			*(*uint16)(unsafe.Add(hashes, uintptr(nn)*2)) = skipHash(unsafe.Add(dp, s), e-s)
			*(*skipName)(unsafe.Add(names, uintptr(nn)*8)) = skipName{uint32(s), uint32(e)}
			nn++
		}
		k += step
	}
out:
	st.names, st.hashes = st.names[:nn], st.hashes[:nn]
	return k
}

// slashed reports whether a backslash may stand between two tokens.
func (st *skipState) slashed(s, e uint) bool {
	b0, b1 := (s-uint(st.first))/64, (e-uint(st.first))/64
	const ring = uint(len(st.slashes))
	return st.slashes[b0%ring]|st.slashes[b1%ring] != 0 || b1-b0 > 1
}

func (st *skipState) skip(data []byte, strict bool) int {
	st.levels, st.names, st.hashes = st.levels[:0], st.names[:0], st.hashes[:0]
	k, n := 0, 0
	object := false
	for {
		// A value, after its name in an object.
		if n-k < skipAhead {
			if n = st.refill(data, k, n, strict); n < 0 {
				return -1
			}
			k = 0
		}
		if object {
			if k = st.members(data, k, n, strict); n-k < skipAhead {
				if n = st.refill(data, k, n, strict); n < 0 {
					return -1
				}
				k = 0
			}
			s, e := int(st.tokens[k])+1, int(st.tokens[k+1])
			if data[s-1] != '"' || data[st.tokens[k+2]] != ':' || e < s {
				return -1
			}
			k += 3
			if strict {
				if st.slashed(uint(s), uint(e)) && !plainName(data[s:e]) {
					return -1
				}
				var h uint16
				if s+16 <= len(data) {
					h = skipHash(unsafe.Pointer(&data[s]), uint(e-s))
				} else {
					var b [16]byte
					copy(b[:], data[s:])
					h = skipHash(unsafe.Pointer(&b), uint(e-s))
				}
				st.hashes = append(st.hashes, h)
				st.names = append(st.names, skipName{uint32(s), uint32(e)})
			}
		}
		t := int(st.tokens[k])
		switch c := data[t]; c {
		case '"':
			k += 2
		case '{', '[':
			if len(st.levels) >= MaxDepth || (t == st.first && len(st.levels) > 0) {
				return -1
			}
			k++
			if next := st.tokens[k]; data[next] == c+2 {
				// Empty; '}' and ']' are two past their openers.
				k++
				if len(st.levels) == 0 {
					return int(next) + 1
				}
				break
			}
			object = c == '{'
			st.levels = append(st.levels, skipLevel{mark: len(st.names), object: object})
			continue
		default:
			if e := skipScalar(data, t); e < 0 || (e < len(data) && !endsScalar[data[e]]) {
				return -1
			}
			k++
		}
		// What follows it: a comma, or the end of as many containers as end.
		for {
			if n-k < skipAhead {
				if n = st.refill(data, k, n, strict); n < 0 {
					return -1
				}
				k = 0
			}
			t := int(st.tokens[k])
			c := data[t]
			k++
			if c == ',' {
				break
			}
			closer := byte(']')
			if object {
				closer = '}'
			}
			if c != closer {
				return -1
			}
			if mark := st.levels[len(st.levels)-1].mark; mark < len(st.names) {
				if repeated(data, st.names, st.hashes, mark) {
					return -1
				}
				st.names, st.hashes = st.names[:mark], st.hashes[:mark]
			}
			st.levels = st.levels[:len(st.levels)-1]
			if len(st.levels) == 0 {
				return t + 1
			}
			object = st.levels[len(st.levels)-1].object
		}
	}
}

// skipScalar returns the end of the number or the literal at p, or -1.
func skipScalar(data []byte, p int) int {
	switch {
	case isTrue(data, p), isNull(data, p):
		return p + 4
	case isFalse(data, p):
		return p + 5
	}
	if e, ok := scanNumberIn(data, p); ok {
		return e
	}
	return -1
}

// skipLiterals are true, false and null, as the words they are loaded in, at
// bits two to four of their first byte.
var skipLiterals = func() (t [8]struct {
	word, mask uint64
	size       uint8
}) {
	for _, s := range []string{"true", "false", "null"} {
		l := &t[s[0]>>2&7]
		l.size = uint8(8 * len(s))
		l.mask = 1<<l.size - 1
		l.word = load64(append([]byte(s), make([]byte, 8)...), 0)
	}
	return
}()

// plainName reports whether a member name is spelled without an escape.
func plainName(b []byte) bool { return !slices.Contains(b, '\\') }

// useSIMD512 selects tokenize512, for AVX-512 with the byte permutations and
// compressions of Ice Lake and Zen 4.
var useSIMD512 = useSIMD && archsimd.X86.AVX512() && archsimd.X86.AVX512VBMI() && archsimd.X86.AVX512VBMI2()

func quad(t [32]byte) (r [64]byte) {
	copy(r[:], t[:])
	copy(r[32:], t[:])
	return r
}

var (
	structNibble512  = quad(structNibble)
	spaceNibble512   = quad(spaceNibble)
	utf8Byte1High512 = quad(utf8Byte1High)
	utf8Byte1Low512  = quad(utf8Byte1Low)
	utf8Byte2High512 = quad(utf8Byte2High)
	iota512          = func() (t [64]byte) {
		for i := range t {
			t[i] = byte(i)
		}
		return
	}()
)

// tokenize512 is [skipState.tokenize] with the block in one register, the
// comparisons straight into bit masks, and the positions taken from the mask
// by one compression instead of a bit at a time.
func (st *skipState) tokenize512(data []byte, n int, strict bool) int {
	structs := archsimd.LoadUint8x64Array(&structNibble512)
	spaces := archsimd.LoadUint8x64Array(&spaceNibble512)
	iota := archsimd.LoadUint8x64Array(&iota512)
	bit5 := archsimd.BroadcastUint8x64(0x20)
	quote := archsimd.BroadcastUint8x64('"')
	slash := archsimd.BroadcastUint8x64('\\')
	sixteen := archsimd.BroadcastUint8x64(16)

	limit := st.next + st.chunk
	if st.chunk < skipChunkMax {
		st.chunk *= 2
	}
	var last [3 + 64]byte
	inString, escaped, prevScalar := st.inString, st.escaped, uint64(0)
	if st.next > 0 && inString == 0 && !endsScalar[data[st.next-1]] {
		prevScalar = 1
	}
	for at := st.next; at < limit && !st.done; at += 64 {
		src, i := data, at
		if at < 3 || at+64 > len(data) {
			last = blankBlock
			from := min(at, 3)
			copy(last[3-from:], data[at-from:])
			src, i = last[:], 3
			st.done = at+64 >= len(data)
		}
		v := archsimd.LoadUint8x64Array((*[64]byte)(src[i : i+64]))
		q := v.Equal(quote).ToBits()
		bs := v.Equal(slash).ToBits()
		sc := structs.LookupModOrZeroGrouped(v.BitsToInt8()).Equal(v.Or(bit5)).ToBits()
		ws := spaces.LookupModOrZeroGrouped(v.BitsToInt8()).Equal(v).ToBits()
		ct := v.Less(bit5).ToBits()

		st.slashes[uint(at-st.first)/64%uint(len(st.slashes))] = bs
		if bs|escaped != 0 {
			const even = 0x5555555555555555
			run := bs &^ escaped
			follows := run<<1 | escaped
			sum, carry := bits.Add64(run&^even&^follows, run, 0)
			escaped = carry
			esc := (even ^ sum<<1) & follows
			q &^= esc
			for m := esc; m != 0; m &= m - 1 {
				if !st.escape(data, at+bits.TrailingZeros64(m), strict) {
					return -1
				}
			}
		}
		in := q ^ q<<1
		in ^= in << 2
		in ^= in << 4
		in ^= in << 8
		in ^= in << 16
		in ^= in << 32
		in ^= inString
		inString = uint64(int64(in) >> 63)
		if ct&in != 0 {
			return -1
		}
		if strict && (v.GreaterEqual(archsimd.BroadcastUint8x64(0x80)).ToBits() != 0 || src[i-1] >= 0x80) {
			nib := archsimd.BroadcastUint8x64(0x0F)
			p1 := archsimd.LoadUint8x64Array((*[64]byte)(src[i-1 : i+63]))
			p2 := archsimd.LoadUint8x64Array((*[64]byte)(src[i-2 : i+62]))
			p3 := archsimd.LoadUint8x64Array((*[64]byte)(src[i-3 : i+61]))
			look := archsimd.LoadUint8x64Array(&utf8Byte1High512).LookupModOrZeroGrouped(p1.ReshapeToUint16s().ShiftAllRight(4).ReshapeToUint8s().And(nib).BitsToInt8()).
				And(archsimd.LoadUint8x64Array(&utf8Byte1Low512).LookupModOrZeroGrouped(p1.And(nib).BitsToInt8())).
				And(archsimd.LoadUint8x64Array(&utf8Byte2High512).LookupModOrZeroGrouped(v.ReshapeToUint16s().ShiftAllRight(4).ReshapeToUint8s().And(nib).BitsToInt8()))
			must := p2.SubSaturated(archsimd.BroadcastUint8x64(0xE0 - 0x80)).
				Or(p3.SubSaturated(archsimd.BroadcastUint8x64(0xF0 - 0x80))).
				And(archsimd.BroadcastUint8x64(0x80))
			if must.NotEqual(look).ToBits() != 0 {
				return -1
			}
		}
		scalar := ^(sc | ws | in | q)
		m := sc&^in | q | scalar&^(scalar<<1|prevScalar)
		prevScalar = scalar >> 63

		cnt := bits.OnesCount64(m)
		pos := iota.Compress(archsimd.Mask8x64FromBits(m))
		out := st.tokens[n : n+64]
		base := archsimd.BroadcastUint32x16(uint32(at))
		pos.ExtendToUint32().Add(base).StoreArray((*[16]uint32)(out[:16]))
		for k := 16; k < cnt; k += 16 {
			pos = pos.LookupMod(iota.Add(sixteen))
			pos.ExtendToUint32().Add(base).StoreArray((*[16]uint32)(out[k&48 : k&48+16]))
		}
		n += cnt
		st.next = at + 64
	}
	st.inString, st.escaped = inString, escaped
	return n
}
