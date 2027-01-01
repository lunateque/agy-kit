//go:build !windows && !(linux && (amd64 || arm64 || 386 || arm || riscv64 || loong64 || s390x)) && !darwin && !freebsd && !openbsd && !netbsd && !dragonfly

package auth

func prepareMenuOutput() func() {
	return func() {}
}

func readSingleKey() (string, error) {
	return readLineKeyFallback()
}
