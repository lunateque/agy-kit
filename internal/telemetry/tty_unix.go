//go:build !windows

package telemetry

import (
	"os"
	"syscall"
	"unsafe"
)

type winsize struct {
	Row    uint16
	Col    uint16
	Xpixel uint16
	Ypixel uint16
}

func ioctlTTYWidth(fd uintptr) int {
	var ws winsize
	_, _, errno := syscall.Syscall(
		syscall.SYS_IOCTL,
		fd,
		uintptr(syscall.TIOCGWINSZ),
		uintptr(unsafe.Pointer(&ws)),
	)
	if errno != 0 {
		return 0
	}
	return int(ws.Col)
}

func detectTTYWidth() int {
	if f, err := os.Open("/dev/tty"); err == nil {
		w := ioctlTTYWidth(f.Fd())
		_ = f.Close()
		if w > 0 {
			return w
		}
	}
	if w := ioctlTTYWidth(os.Stdout.Fd()); w > 0 {
		return w
	}
	return ioctlTTYWidth(os.Stderr.Fd())
}
