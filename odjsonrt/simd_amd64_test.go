//go:build go1.28 && goexperiment.simdstable && amd64 && !odjson_safe

package odjsonrt

import (
	"compress/gzip"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"slices"
	"strings"
	"testing"
)

// The scalar code is what the rest of the suite holds to encoding/json and
// json/v2, and it is still there behind the kernels; so it is the oracle here.
// Every test runs its inputs through each tier the machine has.

// tiers calls f under every set of kernels this CPU can run, and restores the
// selection. want is what the scalar code answered.
func tiers(f func() string) (want string, got map[string]string) {
	s, s512 := useSIMD, useSIMD512
	defer func() { useSIMD, useSIMD512 = s, s512 }()
	useSIMD, useSIMD512 = false, false
	want = f()
	got = map[string]string{}
	if s {
		useSIMD = true
		got["avx2"] = f()
	}
	if s512 {
		useSIMD512 = true
		got["avx512"] = f()
	}
	return want, got
}

func sameTiers(t *testing.T, input []byte, what string, f func() string) {
	t.Helper()
	want, got := tiers(f)
	for tier, g := range got {
		if g != want {
			t.Fatalf("%s on %q:\n%s: %s\nscalar: %s", what, input, tier, g, want)
		}
	}
}

func needSIMD(t *testing.T) {
	t.Helper()
	if !useSIMD {
		t.Skip("no AVX2")
	}
}

// pieces are what the random texts are made of: enough plain ASCII that runs
// cross vectors, and one of everything the kernels look for.
var pieces = [][]string{
	{"a", "bc", "hello ", "the quick brown fox ", "0123456789abcdef", "/", "~\x7f"},
	{"é", "д", "ﬀ", "日本", "語", "한글", "😀", "\U0010ffff", "\u07ff", "\u0800", "\uffff", "\u2027", "\u202a"},
	{`"`, `\`, "<", ">", "&", "\n", "\t", "\x00", "\x1f", "\u2028", "\u2029"},
	{"\x80", "\xbf", "\xc0\xaf", "\xc3", "\xe0\x80\x80", "\xe2\x80", "\xed\xa0\x80", "\xf0\x9f\x98", "\xf4\x90\x80\x80", "\xf5", "\xff"},
}

// randText returns about n bytes, drawing the further groups of pieces the
// less often the larger rare is; kinds is how many groups take part.
func randText(r *rand.Rand, n, kinds, rare int) []byte {
	var b []byte
	for len(b) < n {
		g := 0
		if r.IntN(rare) == 0 {
			g = r.IntN(kinds)
		}
		b = append(b, pieces[g][r.IntN(len(pieces[g]))]...)
	}
	return b[:n]
}

func TestSIMDAppendMatchesScalar(t *testing.T) {
	needSIMD(t)
	r := rand.New(rand.NewPCG(1, 2))
	modes := []StringMode{ModeHTML, ModePlain, ModeStream, ModeV2, ModeV2HTML}
	for n := range 200 {
		for range 60 {
			src := randText(r, n, 1+r.IntN(4), 1+r.IntN(12))
			prefix := randText(r, r.IntN(5), 4, 1)
			spare := r.IntN(100)
			for _, m := range modes {
				sameTiers(t, src, fmt.Sprintf("append mode %d after %q", m, prefix), func() string {
					dst := append(make([]byte, 0, len(prefix)+spare), prefix...)
					out, err := AppendStringChecked(dst, string(src), m)
					return fmt.Sprintf("%q %v", out, err)
				})
			}
			for _, html := range []bool{false, true} {
				sameTiers(t, src, "appendQuotedStream", func() string {
					return fmt.Sprintf("%q", appendQuotedStream(slices.Clip(prefix), src, html))
				})
			}
		}
	}
}

// randLiteral returns a string literal, escapes included, that is valid most
// of the time.
func randLiteral(r *rand.Rand, n int) []byte {
	escapes := []string{`\"`, `\\`, `\/`, `\b`, `\f`, `\n`, `\r`, `\t`, `\u0041`, `\u00e9`, `\u65E5`, `\ud83d\ude00`, `\u0000`}
	bad := []string{`\x`, `\u12g4`, `\ud800`, `\udc00`, `\ud800\u0041`, `\ud800\ud800`, `\u12`, "\n", "\x01"}
	b := []byte{'"'}
	rare, kinds := 1+r.IntN(12), 1+r.IntN(2)
	for len(b) < n {
		switch {
		case r.IntN(rare) != 0:
			b = append(b, pieces[0][r.IntN(len(pieces[0]))]...)
		case r.IntN(200) == 0:
			b = append(b, bad[r.IntN(len(bad))]...)
		case r.IntN(200) == 0:
			b = append(b, pieces[3][r.IntN(len(pieces[3]))]...)
		case r.IntN(2) == 0:
			b = append(b, escapes[r.IntN(len(escapes))]...)
		default:
			g := r.IntN(kinds)
			b = append(b, pieces[g][r.IntN(len(pieces[g]))]...)
		}
	}
	return append(b, '"')
}

func TestSIMDParseStringMatchesScalar(t *testing.T) {
	needSIMD(t)
	r := rand.New(rand.NewPCG(3, 4))
	for n := range 260 {
		for range 60 {
			lead := strings.Repeat(" ", r.IntN(4))
			doc := append([]byte(lead), randLiteral(r, n)...)
			doc = append(doc, `, "after": [1, 2, 3], "and": "some more text"}`[:r.IntN(46)]...)
			if r.IntN(10) == 0 {
				doc = doc[:len(lead)+r.IntN(len(doc)-len(lead))]
			}
			p := len(lead)
			for _, strict := range []bool{true, false} {
				sameTiers(t, doc, fmt.Sprintf("ParseStringV2 strict=%v", strict), func() string {
					sc := &StringCache{}
					// The first call makes the slab, the second is served by it.
					a, ae, aerr := ParseStringV2(doc, p, sc, strict)
					b, be, berr := ParseStringV2(doc, p, sc, strict)
					if a != b || ae != be || fmt.Sprint(aerr) != fmt.Sprint(berr) {
						return "unstable"
					}
					return fmt.Sprintf("%q %d %v", a, ae, aerr)
				})
			}
			sameTiers(t, doc, "ParseStringStrict", func() string {
				s, end, err := ParseStringStrict(doc, p, nil)
				return fmt.Sprintf("%q %d %v", s, end, err)
			})
			sameTiers(t, doc, "ParseString", func() string {
				s, end, err := ParseString(doc, p)
				return fmt.Sprintf("%q %d %v", s, end, err)
			})
			for _, strict := range []bool{true, false} {
				sameTiers(t, doc, fmt.Sprintf("SkipValueV2 strict=%v", strict), func() string {
					end, err := SkipValueV2(doc, p, strict)
					return fmt.Sprintf("%d %v", end, err)
				})
			}
		}
	}
}

// randValue appends a JSON value with every kind of token and spacing.
func randValue(r *rand.Rand, b []byte, depth int) []byte {
	space := func() {
		switch r.IntN(8) {
		case 0:
			b = append(b, ' ')
		case 1:
			b = append(append(b, '\n'), strings.Repeat(" ", r.IntN(70))...)
		case 2:
			b = append(b, "\t\r\n "[:r.IntN(5)]...)
		}
	}
	space()
	kind := r.IntN(9)
	if depth <= 0 {
		kind = r.IntN(6)
	}
	switch kind {
	case 0:
		b = append(b, "true"...)
	case 1:
		b = append(b, "false"...)
	case 2:
		b = append(b, "null"...)
	case 3:
		nums := []string{"0", "-0", "1", "42", "-17", "3.25", "1e9", "-1.5E-7", "123456789012345678901234567890", "0.1"}
		b = append(b, nums[r.IntN(len(nums))]...)
	case 4, 5:
		b = append(b, randLiteral(r, r.IntN(90))...)
	case 6:
		b = append(b, '[')
		for i := range r.IntN(6) {
			if i > 0 {
				b = append(b, ',')
			}
			b = randValue(r, b, depth-1)
			space()
		}
		b = append(b, ']')
	default:
		b = append(b, '{')
		for i := range r.IntN(24) {
			if i > 0 {
				b = append(b, ',')
			}
			space()
			switch r.IntN(12) {
			case 0:
				b = append(b, randLiteral(r, r.IntN(40))...)
			case 1:
				// Now and then the same name twice in an object.
				b = append(b, `"name"`...)
			default:
				b = fmt.Appendf(b, "%q", fmt.Sprintf("%s_%d", "profile_background_image"[:r.IntN(24)], r.IntN(5000)))
			}
			space()
			b = append(b, ':')
			b = randValue(r, b, depth-1)
			space()
		}
		b = append(b, '}')
	}
	return b
}

func TestSIMDSkipMatchesScalar(t *testing.T) {
	needSIMD(t)
	r := rand.New(rand.NewPCG(5, 6))
	check := func(doc []byte, p int) {
		t.Helper()
		for _, strict := range []bool{true, false} {
			sameTiers(t, doc, fmt.Sprintf("SkipValueV2 at %d strict=%v", p, strict), func() string {
				end, err := SkipValueV2(doc, p, strict)
				return fmt.Sprintf("%d %v", end, err)
			})
		}
	}
	took := 0
	n := 4000
	if testing.Short() {
		n = 500
	}
	for range n {
		doc := []byte(strings.Repeat("x", r.IntN(3)))
		p := len(doc)
		open, end := "[", "]"
		if r.IntN(2) == 0 {
			open, end = `{"k":`, "}"
		}
		doc = append(randValue(r, append(doc, open...), 4), end...)
		if r.IntN(2) == 0 {
			doc = append(doc, `, "after": "it", "x": [1,2,3,4,5,6,7,8,9]}`...)
		}
		check(doc, p)
		if skipCompoundSIMD(doc, p, true) >= 0 {
			took++
		}
		// The same document with something wrong in it, or merely different.
		for range 6 {
			bad := append([]byte(nil), doc...)
			i := p + r.IntN(len(bad)-p)
			switch r.IntN(4) {
			case 0:
				bad = bad[:i]
			case 1:
				const bytes = "\"\\{}[],: \n0-etfn\x00\x80\xff"
				bad[i] = bytes[r.IntN(len(bytes))]
			case 2:
				bad = append(bad[:i], bad[i+1:]...)
			case 3:
				bad = append(bad[:i:i], append([]byte{"\"\\{}[],:"[r.IntN(8)]}, bad[i:]...)...)
			}
			if p < len(bad) {
				check(bad, p)
			}
		}
	}
	// A comparison with the scalar code says nothing if the kernel declines.
	if took < n/8 {
		t.Errorf("the kernel took %d of %d documents", took, n)
	}
}

// TestSIMDSkipConformance runs the JSON Test Suite through the kernel, each
// document padded with whitespace to the size it takes.
func TestSIMDSkipConformance(t *testing.T) {
	needSIMD(t)
	f, err := os.Open("testdata/JSONTestSuite/testdata.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	var cases map[string]string
	if err := json.NewDecoder(zr).Decode(&cases); err != nil || len(cases) == 0 {
		t.Fatal(len(cases), err)
	}
	for name, data := range cases {
		if len(data) > 1<<16 {
			continue
		}
		for pad := 0; pad < 140; pad += 7 {
			for _, doc := range [][]byte{
				[]byte("[" + strings.Repeat(" ", pad) + data + "]" + strings.Repeat(" ", 64)),
				[]byte("[" + data + strings.Repeat(" ", pad) + "]"),
			} {
				for _, strict := range []bool{true, false} {
					sameTiers(t, doc, name, func() string {
						end, err := SkipValueV2(doc, 0, strict)
						return fmt.Sprintf("%d %v", end, err)
					})
				}
			}
		}
	}
}

func TestSIMDSkipSpace(t *testing.T) {
	needSIMD(t)
	r := rand.New(rand.NewPCG(7, 8))
	for range 20000 {
		b := make([]byte, r.IntN(100))
		for i := range b {
			b[i] = " \n\t\r"[r.IntN(4)]
		}
		b = append(b, "x\x00\x0b\x0c\x1f\x80\xa0\"{1"[r.IntN(10)])
		b = append(b, strings.Repeat(" ", r.IntN(40))...)
		sameTiers(t, b, "SkipSpace", func() string { return fmt.Sprint(SkipSpace(b, 0)) })
	}
}

// TestSIMDCutCharacters ends a string inside a character at every length: the
// byte that would show it is the one after the last vector.
func TestSIMDCutCharacters(t *testing.T) {
	needSIMD(t)
	for n := range 140 {
		for _, c := range []string{"é", "日", "😀"} {
			for cut := 1; cut <= len(c); cut++ {
				src := strings.Repeat("a", n) + c[:cut]
				for _, m := range []StringMode{ModeHTML, ModePlain, ModeStream, ModeV2, ModeV2HTML} {
					sameTiers(t, []byte(src), fmt.Sprintf("append mode %d", m), func() string {
						out, err := AppendStringChecked([]byte("abc"), src, m)
						if m == ModeV2 && (err != nil) != (cut < len(c)) {
							t.Fatalf("%q: %v", src, err)
						}
						return fmt.Sprintf("%q %v", out, err)
					})
				}
				doc := []byte(`"` + src + `"` + strings.Repeat(" ", 70))
				sameTiers(t, doc, "ParseStringV2", func() string {
					s, end, err := ParseStringV2(doc, 0, &StringCache{}, true)
					return fmt.Sprintf("%q %d %v", s, end, err)
				})
			}
		}
	}
}

// TestSIMDParseStringSlab decodes strings one after another out of the same
// slab, across its end, and checks that none is written over by a later one.
func TestSIMDParseStringSlab(t *testing.T) {
	needSIMD(t)
	r := rand.New(rand.NewPCG(9, 10))
	pad := strings.Repeat(" ", 200)
	for range 30 {
		sc := &StringCache{}
		var got, want []string
		for range 400 {
			s := strings.Repeat(string(rune('a'+r.IntN(26))), 1+r.IntN(150))
			v, end, err := ParseStringV2([]byte(`"`+s+`"`+pad), 0, sc, true)
			if err != nil || end != len(s)+2 {
				t.Fatal(end, err)
			}
			got, want = append(got, v), append(want, s)
		}
		for i := range got {
			if got[i] != want[i] {
				t.Fatalf("string %d is %q, want %q", i, got[i], want[i])
			}
		}
	}
}

// TestSIMDSkipEscapedNames spells the same name twice, once with an escape,
// at every place in a name longer than the kernel's blocks.
func TestSIMDSkipEscapedNames(t *testing.T) {
	needSIMD(t)
	for _, n := range []int{1, 10, 60, 130, 200, 300} {
		name := strings.Repeat("n", n)
		for i := 0; i < n; i += 1 + n/60 {
			for pad := range 3 {
				doc := []byte(fmt.Sprintf(`{%s"%s":1,"%s\u006e%s":2,"other":3,"and":"more of it, to make it long enough"}`,
					strings.Repeat(" ", 21*pad), name, name[:i], name[i+1:]))
				sameTiers(t, doc, "SkipValueStrict", func() string {
					end, err := SkipValueStrict(doc, 0)
					if err == nil {
						t.Fatalf("%q accepted", doc)
					}
					return fmt.Sprintf("%d %v", end, err)
				})
			}
		}
	}
}

// TestSIMDAppendTinyStrings runs every string of up to two bytes, and every
// one of three and four made of the bytes that matter to UTF-8.
func TestSIMDAppendTinyStrings(t *testing.T) {
	needSIMD(t)
	check := func(src []byte) {
		for _, m := range []StringMode{ModeHTML, ModeStream, ModeV2, ModeV2HTML} {
			sameTiers(t, src, fmt.Sprintf("append mode %d", m), func() string {
				out, err := AppendStringChecked([]byte(`{"k":`), string(src), m)
				return string(out) + fmt.Sprint(err != nil)
			})
		}
	}
	for a := range 256 {
		check([]byte{byte(a)})
		for b := range 256 {
			check([]byte{byte(a), byte(b)})
		}
	}
	edge := []byte{'a', 0x7f, 0x80, 0x8f, 0x90, 0x9f, 0xa0, 0xa8, 0xbf, 0xc1, 0xc2, 0xdf, 0xe0, 0xe2, 0xed, 0xef, 0xf0, 0xf4, 0xf5, 0xff}
	for _, a := range edge {
		for _, b := range edge {
			for _, c := range edge {
				check([]byte{a, b, c})
				for _, d := range edge {
					check([]byte{a, b, c, d})
				}
			}
		}
	}
}

// TestSIMDNeedsOnlyAVX2 reads the machine code of this package: outside of the
// functions behind useSIMD512, no kernel may hold an instruction that takes
// AVX-512, which on the machine this most likely runs on would execute and
// say nothing. archsimd's documentation names the feature each method needs,
// and some of the ones for 256 bit vectors need that one.
func TestSIMDNeedsOnlyAVX2(t *testing.T) {
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, s := range info.Settings {
			if s.Key == "GOAMD64" && s.Value == "v4" {
				t.Skip("GOAMD64=v4 lets the compiler use AVX-512 anywhere")
			}
		}
	}
	if testing.Short() {
		t.Skip("builds a binary")
	}
	// The binary go test runs is stripped of the symbols objdump needs.
	exe := filepath.Join(t.TempDir(), "odjsonrt.test")
	if out, err := exec.Command("go", "test", "-c", "-o", exe, ".").CombinedOutput(); err != nil {
		t.Fatalf("go test -c: %v\n%s", err, out)
	}
	out, err := exec.Command("go", "tool", "objdump", "-s", `odjsonrt\.`, exe).Output()
	if err != nil {
		t.Fatalf("go tool objdump: %v", err)
	}
	evex := regexp.MustCompile(`\bK[0-7]\b|\bZ[0-9]+\b|\b[XY](1[6-9]|2[0-9]|3[01])\b`)
	kernels, fn := 0, ""
	for line := range strings.Lines(string(out)) {
		if strings.HasPrefix(line, "TEXT ") {
			fn = strings.Fields(line)[1]
			if strings.Contains(fn, "appendPlainSIMD") || strings.Contains(fn, "repeated") {
				kernels++
			}
			continue
		}
		f := strings.Fields(line)
		if len(f) < 4 || strings.Contains(fn, "tokenize512") {
			continue
		}
		// Every EVEX instruction begins with 62, whatever its registers.
		if evex.MatchString(strings.Join(f[3:], " ")) || (strings.HasPrefix(f[2], "62") && strings.HasPrefix(f[3], "V")) {
			t.Errorf("%s needs AVX-512: %s", fn, strings.TrimSpace(line))
		}
	}
	if kernels < 2 {
		t.Error("the kernels are not in the disassembly")
	}
}
