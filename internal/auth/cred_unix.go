//go:build !windows

package auth

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

func liveCredBackendName() string {
	return "token file"
}

func tokenFilePath() (string, error) {
	if env := os.Getenv("AGY_TOKEN_FILE"); env != "" {
		return env, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("cannot determine home directory: %w", err)
	}
	return filepath.Join(home, ".gemini", "antigravity-cli", "antigravity-oauth-token-unified"), nil
}

func readLiveCredRaw() ([]byte, string, error) {
	path, err := tokenFilePath()
	if err != nil {
		return nil, "", err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, path, fmt.Errorf("token file not found at %s (sign in with agy first): %w", path, err)
		}
		return nil, path, fmt.Errorf("cannot read token file %s: %w", path, err)
	}
	return data, path, nil
}

func readLiveCred() ([]byte, error) {
	data, path, err := readLiveCredRaw()
	if err != nil {
		return nil, err
	}
	if err := validateCredJSON(data); err != nil {
		return nil, fmt.Errorf("invalid token file %s: %w", path, err)
	}
	return data, nil
}

func writeLiveCred(raw []byte) error {
	if err := validateCredJSON(raw); err != nil {
		return err
	}
	path, err := tokenFilePath()
	if err != nil {
		return err
	}
	return writePrivateAtomic(path, raw)
}

func readSysCredential(target string) (*RawCredential, error) {
	data, _, err := readLiveCredRaw()
	if err != nil {
		return nil, err
	}
	return &RawCredential{
		Target: target,
		User:   "antigravity",
		Blob:   data,
	}, nil
}

func writeSysCredential(raw *RawCredential) error {
	if raw == nil {
		return errors.New("nil credential")
	}
	return writeLiveCred(raw.Blob)
}
