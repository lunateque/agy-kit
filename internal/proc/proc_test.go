package proc

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestResolveExecutable(t *testing.T) {
	dir := t.TempDir()
	binName := "agy-kit-test-bin"
	if runtime.GOOS == "windows" {
		binName += ".exe"
	}
	binPath := filepath.Join(dir, binName)
	if err := os.WriteFile(binPath, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

	got, err := ResolveExecutable("agy-kit-test-bin")
	if err != nil {
		t.Fatalf("ResolveExecutable failed: %v", err)
	}
	if !strings.EqualFold(filepath.Clean(got), filepath.Clean(binPath)) {
		t.Fatalf("ResolveExecutable = %q, want %q", got, binPath)
	}

	if runtime.GOOS == "windows" {
		shimDir := t.TempDir()
		shimPath := filepath.Join(shimDir, "only-shim.cmd")
		if err := os.WriteFile(shimPath, []byte("@echo off\r\n"), 0o644); err != nil {
			t.Fatalf("WriteFile shim failed: %v", err)
		}
		t.Setenv("PATH", shimDir+string(os.PathListSeparator)+os.Getenv("PATH"))
		if _, err := ResolveExecutable("only-shim"); err == nil {
			t.Fatal("expected ResolveExecutable to reject .cmd shim on Windows")
		}
	}
}
