//go:build go1.28 && goexperiment.simdstable && amd64 && !odjson_safe

package odjsonrt

import (
	"bytes"
	"syscall"
	"testing"
)

// TestSIMDPageEnd puts every kernel's input right against a page nothing may
// read: a load past the end of a string has to stay in the string's own page.
func TestSIMDPageEnd(t *testing.T) {
	needSIMD(t)
	page := syscall.Getpagesize()
	mem, err := syscall.Mmap(-1, 0, 2*page, syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_ANON|syscall.MAP_PRIVATE)
	if err != nil {
		t.Skip(err)
	}
	defer syscall.Munmap(mem)
	if err := syscall.Mprotect(mem[page:], syscall.PROT_NONE); err != nil {
		t.Skip(err)
	}
	text := bytes.Repeat([]byte("aé日b😀c0123456789\n<"), 20)
	for n := 1; n < 200; n++ {
		for _, src := range [][]byte{bytes.Repeat([]byte("a"), n), text[:n]} {
			at := mem[page-n : page : page]
			copy(at, src)
			for _, m := range []StringMode{ModeHTML, ModePlain, ModeStream, ModeV2, ModeV2HTML} {
				appendStringBodyChecked([]byte(`{"k":"`), at, m)
			}
		}
		if n < 2 {
			continue
		}
		lit := mem[page-n : page : page]
		copy(lit, text)
		lit[0], lit[n-1] = '"', '"'
		ParseStringV2(lit, 0, &StringCache{slab: &slab{free: make([]byte, 1024)}}, true)
		SkipValueStrict(lit, 0)
		for i := range lit {
			lit[i] = ' '
		}
		SkipSpace(lit, 0)
		lit[0], lit[n-1] = '[', ']'
		if end, err := SkipValueStrict(lit, 0); err != nil || end != n {
			t.Fatal(n, end, err)
		}
	}
}
