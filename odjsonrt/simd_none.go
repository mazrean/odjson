//go:build !(go1.28 && goexperiment.simdstable && amd64) || odjson_safe

package odjsonrt

// No kernels: useSIMD is a constant, so every branch on it disappears.
const useSIMD = false

func appendBodySIMD(d []byte, n int, src []byte, i int, html, sep bool) (int, int, bodyStatus) {
	return n, i, bodyScalar
}

func appendShortSIMD(d []byte, n int, src []byte, html, sep bool) bodyStatus { return bodyScalar }

func appendPlainSIMD(d []byte, n int, src []byte, html bool) bool { return false }

func unescapeSIMD(data []byte, i int, out []byte) (int, []byte) { return i, out }

func skipCompoundSIMD(data []byte, p int, strict bool) int { return -1 }

func skipText(data []byte, i int) int { return i }

// ParseStringV2 is [ParseStringStrict] under strict and [ParseStringWith]
// otherwise.
func ParseStringV2(data []byte, p int, c *StringCache, strict bool) (string, int, error) {
	return parseStringV2(data, p, c, strict)
}

func skipSpaceSlow(data []byte, p int) int { return skipSpaceWords(data, p) }
