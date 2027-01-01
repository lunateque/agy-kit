//go:build darwin || freebsd || openbsd || netbsd || dragonfly

package auth

import "syscall"

const (
	ioctlGetTermios = syscall.TIOCGETA
	ioctlSetTermios = syscall.TIOCSETA
)
