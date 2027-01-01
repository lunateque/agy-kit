package auth

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/lunateque/agy-kit/internal/fsutil"
)

// Package-level seams for deterministic testing on platforms without a file backend.
var (
	readCredFn  = readSysCredential
	writeCredFn = writeSysCredential
)

func baseDir() string {
	if env := os.Getenv("AGY_AUTH_DIR"); env != "" {
		return env
	}
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	return filepath.Join(home, ".agy-auth")
}

func ensureDir() (string, error) {
	d := baseDir()
	return d, os.MkdirAll(d, 0o700)
}

func validateCredJSON(raw []byte) error {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return errors.New("credential payload is empty")
	}
	if len(raw) > maxCredBlobSize {
		return fmt.Errorf("credential payload size %d exceeds maximum %d", len(raw), maxCredBlobSize)
	}
	if !json.Valid(trimmed) {
		return errors.New("credential payload is not valid JSON")
	}
	if trimmed[0] != '{' {
		return errors.New("credential payload must be a JSON object")
	}
	return nil
}

// writePrivateAtomic writes data to path via a 0600 temp file in the same
// directory, synced before rename so secret material is never world-readable.
func writePrivateAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".agy-auth-tmp-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmp)
		}
	}()

	if err := f.Chmod(0o600); err != nil {
		_ = f.Close()
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}

	var renameErr error
	for attempt := 0; attempt < 8; attempt++ {
		if renameErr = os.Rename(tmp, path); renameErr == nil {
			cleanup = false
			return nil
		}
		time.Sleep(time.Duration(5*(attempt+1)) * time.Millisecond)
	}
	return renameErr
}

func extractMeta(rawJSON string) (email, expiry, refreshFP string) {
	var p oauthPayload
	if err := json.Unmarshal([]byte(rawJSON), &p); err == nil {
		email = strings.TrimSpace(p.IDTokenEmail)
		expiry = strings.TrimSpace(p.Token.Expiry)
		if rt := strings.TrimSpace(p.Token.RefreshToken); rt != "" {
			sum := sha256.Sum256([]byte(rt))
			refreshFP = hex.EncodeToString(sum[:6]) // 12 hex chars
		}
	}
	return email, expiry, refreshFP
}

func storedMeta(sc StoredCred) (email, expiry, fp string) {
	email, expiry, fp = sc.Email, sc.TokenExpiry, sc.RefreshFP
	if email == "" || expiry == "" || fp == "" {
		e2, exp2, fp2 := extractMeta(sc.RawJSON)
		if email == "" {
			email = e2
		}
		if expiry == "" {
			expiry = exp2
		}
		if fp == "" {
			fp = fp2
		}
	}
	return email, expiry, fp
}

// matchActiveIndex returns the index of the saved profile matching the active
// live credential. Exact refresh-token fingerprint match takes priority; if
// none matches (e.g. after refresh token rotation or re-login), a unique email
// match is used.
func matchActiveIndex(creds []StoredCred, activeEmail, activeFP string) int {
	if activeFP != "" {
		for i, sc := range creds {
			_, _, fp := storedMeta(sc)
			if fp != "" && fp == activeFP {
				return i
			}
		}
	}
	if activeEmail != "" {
		idx := -1
		for i, sc := range creds {
			email, _, _ := storedMeta(sc)
			if email != "" && strings.EqualFold(activeEmail, email) {
				if idx != -1 {
					return -1 // ambiguous email match
				}
				idx = i
			}
		}
		return idx
	}
	return -1
}

func Current() (*AccountInfo, error) {
	raw, err := readCredFn(TargetGeminiAntigravity)
	if err != nil {
		return nil, fmt.Errorf("cannot read active credential from %s: %w", liveCredBackendName(), err)
	}
	if err := validateCredJSON(raw.Blob); err != nil {
		return nil, fmt.Errorf("invalid active credential in %s: %w", liveCredBackendName(), err)
	}
	email, expiry, fp := extractMeta(string(raw.Blob))
	return &AccountInfo{
		Email:       email,
		RefreshFP:   fp,
		Active:      true,
		TokenExpiry: expiry,
	}, nil
}

func writeStoredCred(dir, name string, sc StoredCred) error {
	path := filepath.Join(dir, name+".json")
	data, err := json.MarshalIndent(sc, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return writePrivateAtomic(path, data)
}

func Save(name string) (*AccountInfo, error) {
	name = strings.TrimSpace(name)
	if err := fsutil.ValidateStrictID(name); err != nil {
		return nil, fmt.Errorf("invalid account name %q: %w", name, err)
	}

	raw, err := readCredFn(TargetGeminiAntigravity)
	if err != nil {
		return nil, fmt.Errorf("cannot read active credential from %s: %w", liveCredBackendName(), err)
	}
	if err := validateCredJSON(raw.Blob); err != nil {
		return nil, fmt.Errorf("invalid active credential in %s: %w", liveCredBackendName(), err)
	}

	dir, err := ensureDir()
	if err != nil {
		return nil, err
	}

	email, expiry, fp := extractMeta(string(raw.Blob))
	sc := StoredCred{
		Name:        name,
		Email:       email,
		RefreshFP:   fp,
		Target:      raw.Target,
		User:        raw.User,
		Type:        raw.Type,
		Persist:     raw.Persist,
		RawJSON:     string(raw.Blob),
		SavedAt:     time.Now().UTC(),
		TokenExpiry: expiry,
	}

	// Back up an overwritten profile when it belongs to a different account.
	existingPath := filepath.Join(dir, name+".json")
	if prev, perr := loadStoredCred(existingPath); perr == nil {
		prevEmail, _, prevFP := storedMeta(prev)
		sameFP := fp != "" && prevFP != "" && fp == prevFP
		sameEmail := email != "" && prevEmail != "" && strings.EqualFold(email, prevEmail)
		if !sameFP && !sameEmail && len(bytes.TrimSpace([]byte(prev.RawJSON))) > 0 {
			backupPath := filepath.Join(dir, ".last-unsaved.bak")
			if berr := writePrivateAtomic(backupPath, []byte(prev.RawJSON)); berr != nil {
				return nil, fmt.Errorf("failed to back up existing profile %q before overwrite: %w", name, berr)
			}
		}
	}

	if err := writeStoredCred(dir, name, sc); err != nil {
		return nil, fmt.Errorf("failed to save account file: %w", err)
	}

	return &AccountInfo{
		Name:        name,
		Email:       email,
		RefreshFP:   fp,
		Active:      true,
		TokenExpiry: expiry,
		SavedAt:     sc.SavedAt.Format(time.RFC3339),
	}, nil
}

// syncActiveProfile persists any refreshed or rotated token from the live
// credential store back into its matching saved profile before switching away.
// If the active login does not match any saved profile (or contains invalid
// non-empty bytes), the raw bytes are backed up to .last-unsaved.bak (0600) in
// AGY_AUTH_DIR. Read errors other than os.ErrNotExist and write errors are
// returned so callers abort before overwriting the live credential store.
func syncActiveProfile() (string, error) {
	raw, err := readCredFn(TargetGeminiAntigravity)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", nil
		}
		return "", fmt.Errorf("cannot read active credential from %s before switching: %w", liveCredBackendName(), err)
	}
	if len(bytes.TrimSpace(raw.Blob)) == 0 {
		return "", nil
	}
	dir := baseDir()
	if validateCredJSON(raw.Blob) != nil {
		backupPath := filepath.Join(dir, ".last-unsaved.bak")
		if berr := writePrivateAtomic(backupPath, raw.Blob); berr != nil {
			return "", fmt.Errorf("failed to back up invalid active credential before switching: %w", berr)
		}
		return "", nil
	}
	activeEmail, activeExpiry, activeFP := extractMeta(string(raw.Blob))
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", nil
		}
		return "", fmt.Errorf("cannot read auth dir %s before switching: %w", dir, err)
	}

	var names []string
	var creds []StoredCred
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		name := strings.TrimSuffix(e.Name(), ".json")
		if fsutil.ValidateStrictID(name) != nil {
			continue
		}
		data, rerr := fsutil.ReadFileShared(filepath.Join(dir, e.Name()))
		if rerr != nil {
			continue
		}
		var sc StoredCred
		if json.Unmarshal(data, &sc) != nil {
			continue
		}
		names = append(names, name)
		creds = append(creds, sc)
	}

	if idx := matchActiveIndex(creds, activeEmail, activeFP); idx >= 0 {
		name := names[idx]
		sc := creds[idx]
		if sc.RawJSON == string(raw.Blob) && sc.RefreshFP == activeFP && sc.Email == activeEmail {
			return name, nil
		}
		sc.Name = name
		sc.Email = activeEmail
		sc.RefreshFP = activeFP
		sc.RawJSON = string(raw.Blob)
		sc.TokenExpiry = activeExpiry
		sc.SavedAt = time.Now().UTC()
		if err := writeStoredCred(dir, name, sc); err != nil {
			return "", fmt.Errorf("failed to sync active profile %q before switching: %w", name, err)
		}
		return name, nil
	}

	backupPath := filepath.Join(dir, ".last-unsaved.bak")
	if err := writePrivateAtomic(backupPath, raw.Blob); err != nil {
		return "", fmt.Errorf("failed to back up unsaved active credential before switching: %w", err)
	}
	return "", nil
}

func List() ([]AccountInfo, error) {
	dir := baseDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}

	var activeEmail, activeFP string
	if cur, err := Current(); err == nil {
		activeEmail = cur.Email
		activeFP = cur.RefreshFP
	}

	var creds []StoredCred
	var list []AccountInfo
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		name := strings.TrimSuffix(e.Name(), ".json")
		if fsutil.ValidateStrictID(name) != nil {
			continue
		}
		p := filepath.Join(dir, e.Name())
		data, err := fsutil.ReadFileShared(p)
		if err != nil {
			continue
		}
		var sc StoredCred
		if err := json.Unmarshal(data, &sc); err != nil {
			continue
		}
		email, expiry, fp := storedMeta(sc)
		sc.Email = email
		sc.RefreshFP = fp
		creds = append(creds, sc)
		list = append(list, AccountInfo{
			Name:        name,
			Email:       email,
			RefreshFP:   fp,
			TokenExpiry: expiry,
			SavedAt:     sc.SavedAt.Format("2006-01-02 15:04"),
		})
	}

	if idx := matchActiveIndex(creds, activeEmail, activeFP); idx >= 0 {
		list[idx].Active = true
	}

	sort.Slice(list, func(i, j int) bool {
		return list[i].Name < list[j].Name
	})

	return list, nil
}

func Remove(name string) error {
	name = strings.TrimSpace(name)
	if err := fsutil.ValidateStrictID(name); err != nil {
		return fmt.Errorf("invalid account name %q: %w", name, err)
	}
	dir := baseDir()
	path := filepath.Join(dir, name+".json")
	if err := os.Remove(path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("account %q not found in %s: %w", name, dir, err)
		}
		return err
	}
	return nil
}

func loadStoredCred(path string) (StoredCred, error) {
	data, err := fsutil.ReadFileShared(path)
	if err != nil {
		return StoredCred{}, err
	}
	var sc StoredCred
	if err := json.Unmarshal(data, &sc); err != nil {
		return StoredCred{}, fmt.Errorf("corrupt account file %s: %w", path, err)
	}
	if err := validateCredJSON([]byte(sc.RawJSON)); err != nil {
		return StoredCred{}, fmt.Errorf("corrupt credential payload in %s: %w", path, err)
	}
	return sc, nil
}

func Use(name string) (*AccountInfo, error) {
	name = strings.TrimSpace(name)
	if err := fsutil.ValidateStrictID(name); err != nil {
		return nil, fmt.Errorf("invalid account name %q: %w", name, err)
	}
	dir := baseDir()
	path := filepath.Join(dir, name+".json")
	sc, err := loadStoredCred(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("account %q not found in %s: %w", name, dir, err)
		}
		return nil, err
	}

	// Preserve refreshed/rotated token of whichever profile was active before switching.
	synced, syncErr := syncActiveProfile()
	if syncErr != nil {
		return nil, syncErr
	}
	if synced == name {
		if reloaded, rerr := loadStoredCred(path); rerr == nil {
			sc = reloaded
		}
	}

	raw := &RawCredential{
		Target:  sc.Target,
		User:    sc.User,
		Type:    sc.Type,
		Persist: sc.Persist,
		Blob:    []byte(sc.RawJSON),
	}
	if raw.Target == "" {
		raw.Target = TargetGeminiAntigravity
	}
	if raw.User == "" {
		raw.User = "antigravity"
	}

	if err := writeCredFn(raw); err != nil {
		return nil, fmt.Errorf("failed to write credential to %s: %w", liveCredBackendName(), err)
	}

	email, expiry, fp := extractMeta(sc.RawJSON)
	if email == "" {
		email = sc.Email
	}
	return &AccountInfo{
		Name:        name,
		Email:       email,
		RefreshFP:   fp,
		Active:      true,
		TokenExpiry: expiry,
	}, nil
}

func Swap() (*AccountInfo, error) {
	accounts, err := List()
	if err != nil {
		return nil, err
	}
	if len(accounts) < 2 {
		return nil, fmt.Errorf("need at least 2 saved accounts to swap (found %d)", len(accounts))
	}

	activeIdx := -1
	for i, a := range accounts {
		if a.Active {
			activeIdx = i
			break
		}
	}
	nextIdx := 0
	if activeIdx >= 0 {
		nextIdx = (activeIdx + 1) % len(accounts)
	}

	return Use(accounts[nextIdx].Name)
}

func Run(args []string) int {
	if len(args) < 1 {
		printUsage()
		return 1
	}

	switch args[0] {
	case "save":
		if len(args) != 2 {
			fmt.Fprintln(os.Stderr, "usage: agy-kit auth save <name>")
			return 1
		}
		info, err := Save(args[1])
		if err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			return 1
		}
		fmt.Printf("Saved account %q (%s, fp=%s)\n", info.Name, info.Email, info.RefreshFP)

	case "list", "ls":
		accounts, err := List()
		if err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			return 1
		}
		if len(accounts) == 0 {
			fmt.Println("No accounts saved yet in", baseDir())
			fmt.Println("Run 'agy-kit auth save <name>' to save current active account.")
			return 0
		}
		fmt.Printf("%-12s %-30s %-14s %-10s %s\n", "NAME", "EMAIL", "REFRESH_FP", "STATUS", "TOKEN EXPIRY")
		for _, a := range accounts {
			status := "stored"
			if a.Active {
				status = "* active"
			}
			exp := a.TokenExpiry
			if len(exp) >= 19 {
				exp = strings.ReplaceAll(exp[:19], "T", " ")
			}
			fmt.Printf("%-12s %-30s %-14s %-10s %s\n", a.Name, a.Email, a.RefreshFP, status, exp)
		}

	case "current", "whoami":
		info, err := Current()
		if err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			return 1
		}
		fmt.Printf("Active: %s (fp=%s, expires=%s)\n", info.Email, info.RefreshFP, info.TokenExpiry)

	case "use":
		if len(args) != 2 {
			fmt.Fprintln(os.Stderr, "usage: agy-kit auth use <name>")
			return 1
		}
		info, err := Use(args[1])
		if err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			return 1
		}
		fmt.Printf("Switched to account %q (%s)\n", info.Name, info.Email)

	case "swap", "next":
		if len(args) != 1 {
			fmt.Fprintln(os.Stderr, "usage: agy-kit auth swap")
			return 1
		}
		info, err := Swap()
		if err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			return 1
		}
		fmt.Printf("Swapped to account %q (%s)\n", info.Name, info.Email)

	case "menu", "ui", "pick":
		return runMenu()

	case "rm", "remove", "delete":
		if len(args) != 2 {
			fmt.Fprintln(os.Stderr, "usage: agy-kit auth rm <name>")
			return 1
		}
		if err := Remove(args[1]); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			return 1
		}
		fmt.Printf("Removed saved account %q\n", args[1])

	case "help", "--help", "-h":
		printUsage()
		return 0

	default:
		fmt.Fprintln(os.Stderr, "unknown auth command:", args[0])
		printUsage()
		return 1
	}

	return 0
}

func printUsage() {
	fmt.Printf(`usage: agy-kit auth <command>

Commands:
  save <name>   Save active agy OAuth credential under <name>
  list          List saved accounts and highlight active one
  current       Show active account from %s
  use <name>    Switch active account to <name>
  swap          Cycle to the next saved account
  menu          Interactive account picker
  rm <name>     Delete a saved account profile
`, liveCredBackendName())
}
