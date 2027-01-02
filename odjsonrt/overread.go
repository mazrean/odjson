//go:build !race && !asan && !msan

package odjsonrt

// overread is whether [loadUpTo32] may read past the end of what it is given,
// inside the page. It is what bytealg's assembly does too, and what a
// sanitizer, which sees only Go code here, would report.
const overread = true
