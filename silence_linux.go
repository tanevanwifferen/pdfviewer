//go:build linux

package main

import (
	"os"

	"golang.org/x/sys/unix"
)

// quietCStderr redirects OS file descriptor 2 to /dev/null for the duration of
// the interactive session and returns a function that restores it.
//
// MuPDF (linked C code) writes warnings — e.g. "format error: object out of
// range" for PDFs with a damaged xref table — straight to stderr. tcell renders
// via /dev/tty, but stderr still points at the same terminal, so those writes
// would otherwise corrupt the screen. Redirecting the underlying fd (not just
// os.Stderr) is required because the writes originate in C.
func quietCStderr() func() {
	devnull, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		return func() {}
	}
	saved, err := unix.Dup(unix.Stderr)
	if err != nil {
		devnull.Close()
		return func() {}
	}
	if err := unix.Dup3(int(devnull.Fd()), unix.Stderr, 0); err != nil {
		unix.Close(saved)
		devnull.Close()
		return func() {}
	}
	return func() {
		_ = unix.Dup3(saved, unix.Stderr, 0)
		_ = unix.Close(saved)
		_ = devnull.Close()
	}
}
