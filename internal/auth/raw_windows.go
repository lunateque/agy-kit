//go:build windows

package auth

import (
	"os"
	"syscall"
	"unsafe"
)

var (
	kernel32DLL        = syscall.NewLazyDLL("kernel32.dll")
	procGetConsoleMode = kernel32DLL.NewProc("GetConsoleMode")
	procSetConsoleMode = kernel32DLL.NewProc("SetConsoleMode")
)

const (
	enableProcessedInput            = 0x0001
	enableLineInput                 = 0x0002
	enableEchoInput                 = 0x0004
	enableVirtualTerminalInput      = 0x0200
	enableVirtualTerminalProcessing = 0x0004
)

// prepareMenuOutput enables ANSI escape sequence processing on Windows consoles
// (e.g. legacy conhost) and returns a restore function.
func prepareMenuOutput() func() {
	h := os.Stdout.Fd()
	var oldMode uint32
	r, _, _ := procGetConsoleMode.Call(h, uintptr(unsafe.Pointer(&oldMode)))
	if r == 0 {
		return func() {}
	}
	newMode := oldMode | enableVirtualTerminalProcessing
	if newMode == oldMode {
		return func() {}
	}
	r2, _, _ := procSetConsoleMode.Call(h, uintptr(newMode))
	if r2 == 0 {
		return func() {}
	}
	return func() {
		_, _, _ = procSetConsoleMode.Call(h, uintptr(oldMode))
	}
}

// readSingleKey reads one keypress from stdin in raw console mode (Windows).
// Returns: "up", "down", "enter", "esc", or the ASCII lowercase character.
func readSingleKey() (string, error) {
	h := os.Stdin.Fd()
	var oldMode uint32
	r, _, _ := procGetConsoleMode.Call(h, uintptr(unsafe.Pointer(&oldMode)))
	if r != 0 {
		// Disable processed input too so Ctrl+C arrives as 0x03 and defer always restores console mode.
		baseMode := oldMode &^ (enableLineInput | enableEchoInput | enableProcessedInput)
		vtMode := baseMode | enableVirtualTerminalInput
		if r2, _, _ := procSetConsoleMode.Call(h, uintptr(vtMode)); r2 == 0 {
			_, _, _ = procSetConsoleMode.Call(h, uintptr(baseMode))
		}
		defer procSetConsoleMode.Call(h, uintptr(oldMode))
	}

	var buf [8]byte
	n, err := os.Stdin.Read(buf[:])
	if err != nil || n == 0 {
		return "", err
	}
	return parseKeyBytes(buf[:n]), nil
}
