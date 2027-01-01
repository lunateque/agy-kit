//go:build !windows

package auth

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTokenFilePathOverrideAndDefault(t *testing.T) {
	fakeHome := t.TempDir()
	t.Setenv("HOME", fakeHome)
	t.Setenv("AGY_TOKEN_FILE", "")

	gotDefault, err := tokenFilePath()
	if err != nil {
		t.Fatalf("tokenFilePath default failed: %v", err)
	}
	wantDefault := filepath.Join(fakeHome, ".gemini", "antigravity-cli", "antigravity-oauth-token-unified")
	if gotDefault != wantDefault {
		t.Fatalf("default tokenFilePath = %q, want %q", gotDefault, wantDefault)
	}

	custom := filepath.Join(t.TempDir(), "custom-token")
	t.Setenv("AGY_TOKEN_FILE", custom)
	gotCustom, err := tokenFilePath()
	if err != nil {
		t.Fatalf("tokenFilePath override failed: %v", err)
	}
	if gotCustom != custom {
		t.Fatalf("override tokenFilePath = %q, want %q", gotCustom, custom)
	}
}

func TestUnixLiveCredReadWritePermissionsAndAtomicity(t *testing.T) {
	tmp := t.TempDir()
	authDir := filepath.Join(tmp, "profiles")
	parentDir := filepath.Join(tmp, "gemini-dir", "antigravity-cli")
	tokenPath := filepath.Join(parentDir, "antigravity-oauth-token-unified")

	t.Setenv("AGY_AUTH_DIR", authDir)
	t.Setenv("AGY_TOKEN_FILE", tokenPath)

	if name := liveCredBackendName(); strings.Contains(strings.ToLower(name), "wincred") {
		t.Fatalf("Unix backend name must not mention wincred, got %q", name)
	}

	// Missing live token file returns wrapped os.ErrNotExist.
	if _, err := readLiveCred(); err == nil || !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected wrapped os.ErrNotExist for missing token file, got %v", err)
	}

	// Invalid JSON is rejected before touching disk.
	if err := writeLiveCred([]byte("{broken")); err == nil {
		t.Fatal("expected writeLiveCred to reject invalid JSON")
	}
	if _, err := os.Stat(tokenPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("token file should not be created on invalid JSON, stat err=%v", err)
	}

	// Valid unified JSON with extra fields writes atomically with 0700 dir and 0600 file.
	payload := []byte("{\n  \"token\": {\"access_token\": \"ya29.test\", \"token_type\": \"Bearer\", \"refresh_token\": \"1//r\", \"expiry\": \"2026-12-01T00:00:00Z\"},\n  \"auth_method\": \"oauth\",\n  \"unified\": true,\n  \"id_token_email\": \"linux@example.com\",\n  \"custom_meta\": [1, 2, 3]\n}\n")
	if err := writeLiveCred(payload); err != nil {
		t.Fatalf("writeLiveCred failed: %v", err)
	}

	dirInfo, err := os.Stat(parentDir)
	if err != nil {
		t.Fatalf("Stat(%s) failed: %v", parentDir, err)
	}
	if perm := dirInfo.Mode().Perm(); perm != 0o700 {
		t.Fatalf("parent dir perm = %04o, want 0700", perm)
	}

	fileInfo, err := os.Stat(tokenPath)
	if err != nil {
		t.Fatalf("Stat(%s) failed: %v", tokenPath, err)
	}
	if perm := fileInfo.Mode().Perm(); perm != 0o600 {
		t.Fatalf("live token file perm = %04o, want 0600", perm)
	}

	got, err := readLiveCred()
	if err != nil {
		t.Fatalf("readLiveCred failed: %v", err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("readLiveCred bytes mismatch:\ngot:  %q\nwant: %q", got, payload)
	}

	// Save profile and verify 0700 authDir and 0600 saved profile permissions.
	if _, err := Save("work"); err != nil {
		t.Fatalf("Save(work) failed: %v", err)
	}

	authDirInfo, err := os.Stat(authDir)
	if err != nil {
		t.Fatalf("Stat(%s) failed: %v", authDir, err)
	}
	if perm := authDirInfo.Mode().Perm(); perm != 0o700 {
		t.Fatalf("authDir perm = %04o, want 0700", perm)
	}

	profPath := filepath.Join(authDir, "work.json")
	profInfo, err := os.Stat(profPath)
	if err != nil {
		t.Fatalf("Stat(%s) failed: %v", profPath, err)
	}
	if perm := profInfo.Mode().Perm(); perm != 0o600 {
		t.Fatalf("saved profile perm = %04o, want 0600", perm)
	}

	// Verify Use keeps 0600 even if the existing token file had looser permissions.
	if err := os.Chmod(tokenPath, 0o644); err != nil {
		t.Fatalf("Chmod(0644) failed: %v", err)
	}
	if _, err := Use("work"); err != nil {
		t.Fatalf("Use(work) failed: %v", err)
	}
	fileInfoAfter, err := os.Stat(tokenPath)
	if err != nil {
		t.Fatalf("Stat after Use failed: %v", err)
	}
	if perm := fileInfoAfter.Mode().Perm(); perm != 0o600 {
		t.Fatalf("live token file perm after Use = %04o, want 0600", perm)
	}

	// Verify no temporary files were left behind in either directory.
	for _, d := range []string{parentDir, authDir} {
		entries, err := os.ReadDir(d)
		if err != nil {
			t.Fatalf("ReadDir(%s) failed: %v", d, err)
		}
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), ".agy-auth-tmp-") {
				t.Fatalf("leftover temp file in %s: %s", d, e.Name())
			}
		}
	}
}
