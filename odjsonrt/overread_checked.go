//go:build race || asan || msan

package odjsonrt

// overread is off in a build that watches every load.
const overread = false
