// Package terminal tells a terminal from a pipe, a file, or /dev/null, and measures its width.
package terminal

import (
	"os"
	"syscall"
	"unsafe"
)

// Is reports whether f is a terminal.
func Is(f *os.File) bool {
	_, ok := Width(f)
	return ok
}

// Width returns the number of columns in f, and whether f is a terminal at all. Only a
// terminal has a window size. The file mode is not enough: /dev/null is a character device
// too. A terminal that doesn't know its size reports 0 columns.
func Width(f *os.File) (cols int, ok bool) {
	var size struct{ row, col, xpixel, ypixel uint16 }
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), syscall.TIOCGWINSZ, uintptr(unsafe.Pointer(&size)))
	return int(size.col), errno == 0
}
