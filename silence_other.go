//go:build !linux

package main

// quietCStderr is a no-op on platforms where we do not redirect the C stderr.
// (The Linux build silences MuPDF's direct stderr writes; see silence_linux.go.)
func quietCStderr() func() { return func() {} }
