package fsutil

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestValidateStrictID(t *testing.T) {
	valid := []string{"abc", "conv-123_XYZ", "7118de27-628a-4069-b388-c856a6749fe6"}
	for _, id := range valid {
		if err := ValidateStrictID(id); err != nil {
			t.Fatalf("expected valid id %q, got err: %v", id, err)
		}
	}
	invalid := []string{"", "../evil", "a/b", "a\\b", "conv id", "conv.json"}
	for _, id := range invalid {
		if err := ValidateStrictID(id); err == nil {
			t.Fatalf("expected invalid id %q to fail", id)
		}
	}
}

func TestValidateSafeArg(t *testing.T) {
	valid := []string{"", "anthropic/claude-opus-5-5", "sess-123_abc", "high", "openai-codex/gpt-6.2-sol"}
	for _, v := range valid {
		if err := ValidateSafeArg(v); err != nil {
			t.Fatalf("expected valid arg %q, got err: %v", v, err)
		}
	}
	invalid := []string{
		"--dangerously-skip-permissions",
		"-r",
		"-",
		"foo bar",
		"foo;bar",
		"$(whoami)",
	}
	for _, v := range invalid {
		if err := ValidateSafeArg(v); err == nil {
			t.Fatalf("expected invalid arg %q to fail", v)
		}
	}
}

func TestKernelLockMutualExclusionAndRelease(t *testing.T) {
	lockPath := filepath.Join(t.TempDir(), "worker.lock")
	lk1, err := TryLockFile(lockPath)
	if err != nil {
		t.Fatalf("first TryLockFile failed: %v", err)
	}
	if _, err := TryLockFile(lockPath); err == nil {
		lk1.Unlock()
		t.Fatal("expected second TryLockFile to fail while lock held")
	}
	lk1.Unlock()

	lk2, err := TryLockFile(lockPath)
	if err != nil {
		t.Fatalf("TryLockFile after Unlock failed: %v", err)
	}
	lk2.Unlock()
}

func TestWriteAndReadSharedAtomic(t *testing.T) {
	p := filepath.Join(t.TempDir(), "sub", "data.json")
	if _, err := ReadFileShared(p); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("ReadFileShared missing = %v, want os.ErrNotExist", err)
	}
	if err := WriteBytesAtomic(p, []byte(`{"v":1}`)); err != nil {
		t.Fatalf("WriteBytesAtomic failed: %v", err)
	}
	if err := WriteBytesAtomic(p, []byte(`{"v":2}`)); err != nil {
		t.Fatalf("WriteBytesAtomic overwrite failed: %v", err)
	}
	got, err := ReadFileShared(p)
	if err != nil || string(got) != `{"v":2}` {
		t.Fatalf("ReadFileShared = %q, err=%v", string(got), err)
	}
}
