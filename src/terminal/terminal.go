// Package terminal tells a terminal from a pipe, a file, or /dev/null.
package terminal

import (
	"os"
	"syscall"
	"unsafe"
)

// Is reports whether f is a terminal. It asks for a window size, which only a terminal
// has. The file mode is not enough: /dev/null is a character device too.
func Is(f *os.File) bool {
	var size struct{ row, col, xpixel, ypixel uint16 }
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), syscall.TIOCGWINSZ, uintptr(unsafe.Pointer(&size)))
	return errno == 0
}
