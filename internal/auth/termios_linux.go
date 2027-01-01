//go:build linux && (amd64 || arm64 || 386 || arm || riscv64 || loong64 || s390x)

package auth

const (
	// Standard Linux asm-generic ioctl numbers for struct termios.
	ioctlGetTermios = 0x5401 // TCGETS
	ioctlSetTermios = 0x5402 // TCSETS
)
