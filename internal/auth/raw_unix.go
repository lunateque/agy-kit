//go:build (linux && (amd64 || arm64 || 386 || arm || riscv64 || loong64 || s390x)) || darwin || freebsd || openbsd || netbsd || dragonfly

package auth

import (
	"os"
	"syscall"
	"unsafe"
)

func prepareMenuOutput() func() {
	return func() {}
}

// readSingleKey switches stdin into non-canonical raw input mode when attached
// to a TTY so arrow keys, Esc, and single-key shortcuts work without Enter.
// Falls back to unbuffered line reading when stdin is piped.
func readSingleKey() (string, error) {
	fd := os.Stdin.Fd()
	var orig syscall.Termios
	_, _, errno := syscall.Syscall(
		syscall.SYS_IOCTL,
		fd,
		uintptr(ioctlGetTermios),
		uintptr(unsafe.Pointer(&orig)),
	)
	if errno != 0 {
		return readLineKeyFallback()
	}

	raw := orig
	raw.Lflag &^= syscall.ICANON | syscall.ECHO | syscall.ISIG
	raw.Cc[syscall.VMIN] = 1
	raw.Cc[syscall.VTIME] = 0
	_, _, setErr := syscall.Syscall(
		syscall.SYS_IOCTL,
		fd,
		uintptr(ioctlSetTermios),
		uintptr(unsafe.Pointer(&raw)),
	)
	if setErr != 0 {
		return readLineKeyFallback()
	}
	defer func() {
		_, _, _ = syscall.Syscall(
			syscall.SYS_IOCTL,
			fd,
			uintptr(ioctlSetTermios),
			uintptr(unsafe.Pointer(&orig)),
		)
	}()

	var buf [8]byte
	n, err := os.Stdin.Read(buf[:])
	if err != nil || n == 0 {
		return "", err
	}
	return parseKeyBytes(buf[:n]), nil
}
