package auth

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

type testCredEnv struct {
	t         *testing.T
	authDir   string
	tokenFile string
	winStore  *RawCredential
}

func newTestCredEnv(t *testing.T) *testCredEnv {
	t.Helper()
	authDir := filepath.Join(t.TempDir(), "auth-profiles")
	tokenFile := filepath.Join(t.TempDir(), "nested", "antigravity-oauth-token-unified")
	t.Setenv("AGY_AUTH_DIR", authDir)
	t.Setenv("AGY_TOKEN_FILE", tokenFile)

	env := &testCredEnv{
		t:         t,
		authDir:   authDir,
		tokenFile: tokenFile,
	}

	if runtime.GOOS == "windows" {
		origRead, origWrite := readCredFn, writeCredFn
		t.Cleanup(func() {
			readCredFn = origRead
			writeCredFn = origWrite
		})
		readCredFn = func(target string) (*RawCredential, error) {
			if env.winStore == nil {
				return nil, os.ErrNotExist
			}
			cp := *env.winStore
			cp.Blob = append([]byte(nil), env.winStore.Blob...)
			return &cp, nil
		}
		writeCredFn = func(raw *RawCredential) error {
			if raw == nil {
				return errors.New("nil credential")
			}
			if err := validateCredJSON(raw.Blob); err != nil {
				return err
			}
			cp := *raw
			cp.Blob = append([]byte(nil), raw.Blob...)
			env.winStore = &cp
			return nil
		}
	}

	return env
}

func (e *testCredEnv) setLiveBytes(raw []byte) {
	e.t.Helper()
	if runtime.GOOS == "windows" {
		e.winStore = &RawCredential{
			Target:  TargetGeminiAntigravity,
			User:    "antigravity",
			Type:    1,
			Persist: 2,
			Blob:    append([]byte(nil), raw...),
		}
		return
	}
	if err := os.MkdirAll(filepath.Dir(e.tokenFile), 0o700); err != nil {
		e.t.Fatalf("MkdirAll failed: %v", err)
	}
	if err := os.WriteFile(e.tokenFile, raw, 0o600); err != nil {
		e.t.Fatalf("WriteFile failed: %v", err)
	}
}

func (e *testCredEnv) getLiveBytes() []byte {
	e.t.Helper()
	if runtime.GOOS == "windows" {
		if e.winStore == nil {
			e.t.Fatal("expected live credential to exist")
		}
		return append([]byte(nil), e.winStore.Blob...)
	}
	data, err := os.ReadFile(e.tokenFile)
	if err != nil {
		e.t.Fatalf("ReadFile(%s) failed: %v", e.tokenFile, err)
	}
	return data
}

func (e *testCredEnv) removeLive() {
	e.t.Helper()
	if runtime.GOOS == "windows" {
		e.winStore = nil
		return
	}
	if err := os.Remove(e.tokenFile); err != nil && !errors.Is(err, os.ErrNotExist) {
		e.t.Fatalf("Remove(%s) failed: %v", e.tokenFile, err)
	}
}

func TestExtractMetaUnifiedSchema(t *testing.T) {
	raw := `{"token":{"access_token":"ya29.fake","token_type":"Bearer","refresh_token":"1//ref-abc","expiry":"2026-11-23T14:54:24Z"},"auth_method":"oauth","unified":true,"id_token_email":"user@example.com"}`
	email, exp, fp := extractMeta(raw)
	if email != "user@example.com" {
		t.Fatalf("expected user@example.com, got %q", email)
	}
	if exp != "2026-11-23T14:54:24Z" {
		t.Fatalf("expected 2026-11-23T14:54:24Z, got %q", exp)
	}
	if len(fp) != 12 {
		t.Fatalf("expected 12-char refresh fingerprint, got %q", fp)
	}
}

func TestEndToEndSaveListCurrentUseSwapRemove(t *testing.T) {
	env := newTestCredEnv(t)

	altRaw := []byte(`{"token":{"access_token":"tok-alt-1","token_type":"Bearer","refresh_token":"ref-alt","expiry":"2026-11-23T14:00:00Z"},"auth_method":"oauth","unified":true,"id_token_email":"alt@example.com","future_flag":true,"nested":{"tier":"pro","quotas":[10,20]}}`)
	mainRaw := []byte(`{"token":{"access_token":"tok-main-1","token_type":"Bearer","refresh_token":"ref-main","expiry":"2026-11-23T15:00:00Z"},"auth_method":"oauth","unified":true,"id_token_email":"main@example.com","extra_key":"keep-me"}`)

	env.setLiveBytes(altRaw)

	cur, err := Current()
	if err != nil {
		t.Fatalf("Current failed: %v", err)
	}
	if cur.Email != "alt@example.com" || cur.TokenExpiry != "2026-11-23T14:00:00Z" || len(cur.RefreshFP) != 12 {
		t.Fatalf("unexpected Current: %+v", cur)
	}

	altInfo, err := Save("alt")
	if err != nil {
		t.Fatalf("Save(alt) failed: %v", err)
	}
	if altInfo.Name != "alt" || altInfo.Email != "alt@example.com" || altInfo.RefreshFP == "" {
		t.Fatalf("unexpected altInfo: %+v", altInfo)
	}

	// Swap with only 1 saved account must fail.
	if _, err := Swap(); err == nil {
		t.Fatal("expected Swap with 1 account to fail")
	}

	// Log in as second account and save as main.
	env.setLiveBytes(mainRaw)
	if _, err := Save("main"); err != nil {
		t.Fatalf("Save(main) failed: %v", err)
	}

	list, err := List()
	if err != nil {
		t.Fatalf("List failed: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("expected 2 accounts, got %+v", list)
	}
	if list[0].Name != "alt" || list[0].Active || list[1].Name != "main" || !list[1].Active {
		t.Fatalf("unexpected list state: %+v", list)
	}

	// Use(alt) must restore exact raw bytes including unified and extra fields.
	used, err := Use("alt")
	if err != nil {
		t.Fatalf("Use(alt) failed: %v", err)
	}
	if used.Name != "alt" || used.Email != "alt@example.com" {
		t.Fatalf("unexpected Use(alt) result: %+v", used)
	}
	if got := env.getLiveBytes(); !bytes.Equal(got, altRaw) {
		t.Fatalf("live bytes mismatch after Use(alt):\ngot:  %s\nwant: %s", got, altRaw)
	}

	// Swap alt -> main must preserve mainRaw verbatim.
	swapped, err := Swap()
	if err != nil {
		t.Fatalf("Swap() alt->main failed: %v", err)
	}
	if swapped.Name != "main" {
		t.Fatalf("expected swap to main, got %+v", swapped)
	}
	if got := env.getLiveBytes(); !bytes.Equal(got, mainRaw) {
		t.Fatalf("live bytes mismatch after Swap to main:\ngot:  %s\nwant: %s", got, mainRaw)
	}

	// Swap main -> alt must preserve altRaw verbatim.
	swapped2, err := Swap()
	if err != nil {
		t.Fatalf("Swap() main->alt failed: %v", err)
	}
	if swapped2.Name != "alt" {
		t.Fatalf("expected swap to alt, got %+v", swapped2)
	}
	if got := env.getLiveBytes(); !bytes.Equal(got, altRaw) {
		t.Fatalf("live bytes mismatch after Swap back to alt:\ngot:  %s\nwant: %s", got, altRaw)
	}

	// Remove alt and verify only main remains.
	if err := Remove("alt"); err != nil {
		t.Fatalf("Remove(alt) failed: %v", err)
	}
	listAfter, err := List()
	if err != nil {
		t.Fatalf("List after Remove failed: %v", err)
	}
	if len(listAfter) != 1 || listAfter[0].Name != "main" {
		t.Fatalf("expected only main after removing alt, got %+v", listAfter)
	}
}

func TestSyncActiveProfilePreservesRefreshedToken(t *testing.T) {
	env := newTestCredEnv(t)

	altRaw := []byte(`{"token":{"access_token":"tok-alt-1","token_type":"Bearer","refresh_token":"ref-alt","expiry":"2026-11-23T14:00:00Z"},"unified":true,"id_token_email":"alt@example.com"}`)
	mainRaw := []byte(`{"token":{"access_token":"tok-main-1","token_type":"Bearer","refresh_token":"ref-main","expiry":"2026-11-23T15:00:00Z"},"unified":true,"id_token_email":"main@example.com","extra":{"v":1}}`)
	mainRefreshed := []byte(`{"token":{"access_token":"tok-main-refreshed","token_type":"Bearer","refresh_token":"ref-main","expiry":"2026-11-23T17:00:00Z"},"unified":true,"id_token_email":"main@example.com","extra":{"v":2}}`)

	env.setLiveBytes(altRaw)
	if _, err := Save("alt"); err != nil {
		t.Fatalf("Save(alt) failed: %v", err)
	}

	env.setLiveBytes(mainRaw)
	if _, err := Save("main"); err != nil {
		t.Fatalf("Save(main) failed: %v", err)
	}

	// Simulate agy refreshing access_token in the live credential store.
	env.setLiveBytes(mainRefreshed)

	// Re-using the already-active profile must keep the refreshed token.
	if _, err := Use("main"); err != nil {
		t.Fatalf("Use(main) failed: %v", err)
	}
	if got := env.getLiveBytes(); !bytes.Equal(got, mainRefreshed) {
		t.Fatalf("Use on active profile clobbered refreshed token:\ngot:  %s\nwant: %s", got, mainRefreshed)
	}

	// Switching away to alt and back to main must retain mainRefreshed verbatim.
	if _, err := Use("alt"); err != nil {
		t.Fatalf("Use(alt) failed: %v", err)
	}
	if _, err := Swap(); err != nil {
		t.Fatalf("Swap back to main failed: %v", err)
	}
	if got := env.getLiveBytes(); !bytes.Equal(got, mainRefreshed) {
		t.Fatalf("expected synced mainRefreshed on swap back:\ngot:  %s\nwant: %s", got, mainRefreshed)
	}
}

func TestOverwriteDuplicateProfileName(t *testing.T) {
	env := newTestCredEnv(t)

	v1 := []byte(`{"token":{"access_token":"tok-v1","refresh_token":"ref-1","expiry":"2026-11-23T14:00:00Z"},"unified":true,"id_token_email":"old@example.com"}`)
	v2 := []byte(`{"token":{"access_token":"tok-v2","refresh_token":"ref-2","expiry":"2026-11-23T18:00:00Z"},"unified":true,"id_token_email":"new@example.com"}`)

	env.setLiveBytes(v1)
	if _, err := Save("main"); err != nil {
		t.Fatalf("first Save(main) failed: %v", err)
	}

	env.setLiveBytes(v2)
	info, err := Save("main")
	if err != nil {
		t.Fatalf("second Save(main) failed: %v", err)
	}
	if info.Email != "new@example.com" {
		t.Fatalf("expected updated email new@example.com, got %q", info.Email)
	}

	list, err := List()
	if err != nil {
		t.Fatalf("List failed: %v", err)
	}
	if len(list) != 1 || list[0].Name != "main" || list[0].Email != "new@example.com" || !list[0].Active {
		t.Fatalf("expected single overwritten main profile, got %+v", list)
	}
	bak, err := os.ReadFile(filepath.Join(env.authDir, ".last-unsaved.bak"))
	if err != nil {
		t.Fatalf("expected displaced profile backup in .last-unsaved.bak: %v", err)
	}
	if !bytes.Equal(bak, v1) {
		t.Fatalf("displaced profile backup mismatch:\ngot:  %s\nwant: %s", bak, v1)
	}
}

func TestMissingAndInvalidProfilesAndPayloads(t *testing.T) {
	env := newTestCredEnv(t)

	// Missing live token file: Current and Save fail, List succeeds with empty slice.
	if _, err := Current(); err == nil {
		t.Fatal("expected Current to fail when live credential is missing")
	}
	if _, err := Save("main"); err == nil {
		t.Fatal("expected Save to fail when live credential is missing")
	}
	if list, err := List(); err != nil || len(list) != 0 {
		t.Fatalf("expected empty List without error when auth dir missing, got list=%+v err=%v", list, err)
	}

	// Invalid JSON in live credential: Current and Save fail.
	for _, bad := range [][]byte{
		[]byte(""),
		[]byte("   "),
		[]byte("{not-json"),
		[]byte("[]"),
		[]byte("null"),
		[]byte(`"just-a-string"`),
	} {
		env.setLiveBytes(bad)
		if _, err := Current(); err == nil {
			t.Fatalf("expected Current to reject %q", string(bad))
		}
		if _, err := Save("main"); err == nil {
			t.Fatalf("expected Save to reject %q", string(bad))
		}
	}

	// Valid live credential for name validation tests.
	validRaw := []byte(`{"token":{"access_token":"tok","refresh_token":"ref","expiry":"2026-11-23T14:00:00Z"},"unified":true,"id_token_email":"u@example.com"}`)
	env.setLiveBytes(validRaw)

	// Path traversal and invalid profile names must be rejected by Save, Use, Remove.
	invalidNames := []string{
		"",
		"   ",
		"../evil",
		"..\\evil",
		"a/b",
		"a\\b",
		"main.json",
		"has space",
		"semi;colon",
		strings.Repeat("a", 129),
	}
	for _, name := range invalidNames {
		if _, err := Save(name); err == nil {
			t.Fatalf("expected Save(%q) to fail", name)
		}
		if _, err := Use(name); err == nil {
			t.Fatalf("expected Use(%q) to fail", name)
		}
		if err := Remove(name); err == nil {
			t.Fatalf("expected Remove(%q) to fail", name)
		}
	}

	// Missing profile names for Use and Remove.
	if _, err := Use("does-not-exist"); err == nil {
		t.Fatal("expected Use(does-not-exist) to fail")
	}
	if err := Remove("does-not-exist"); err == nil || !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected Remove(does-not-exist) to wrap os.ErrNotExist, got %v", err)
	}

	// Save valid profile, remove live token, then Use restores it cleanly.
	if _, err := Save("main"); err != nil {
		t.Fatalf("Save(main) failed: %v", err)
	}
	env.removeLive()
	if _, err := Use("main"); err != nil {
		t.Fatalf("Use(main) with missing live file failed: %v", err)
	}
	if got := env.getLiveBytes(); !bytes.Equal(got, validRaw) {
		t.Fatalf("expected Use(main) to restore validRaw, got %s", got)
	}

	// Corrupt profile JSON and corrupt raw_json inside a profile must fail Use without clobbering live token.
	if err := os.WriteFile(filepath.Join(env.authDir, "corrupt.json"), []byte("{bad"), 0o600); err != nil {
		t.Fatalf("WriteFile corrupt.json failed: %v", err)
	}
	if _, err := Use("corrupt"); err == nil {
		t.Fatal("expected Use(corrupt) to fail")
	}

	badRawProfile, _ := json.Marshal(StoredCred{Name: "badraw", RawJSON: "{not-json"})
	if err := os.WriteFile(filepath.Join(env.authDir, "badraw.json"), badRawProfile, 0o600); err != nil {
		t.Fatalf("WriteFile badraw.json failed: %v", err)
	}
	if _, err := Use("badraw"); err == nil {
		t.Fatal("expected Use(badraw) to fail")
	}
	if got := env.getLiveBytes(); !bytes.Equal(got, validRaw) {
		t.Fatalf("corrupt Use clobbered live credential: got %s", got)
	}
}

func TestRunCLISubcommands(t *testing.T) {
	env := newTestCredEnv(t)

	raw1 := []byte(`{"token":{"access_token":"t1","refresh_token":"r1","expiry":"2026-11-23T14:00:00Z"},"unified":true,"id_token_email":"one@example.com"}`)
	raw2 := []byte(`{"token":{"access_token":"t2","refresh_token":"r2","expiry":"2026-11-23T15:00:00Z"},"unified":true,"id_token_email":"two@example.com"}`)

	if code := Run(nil); code != 1 {
		t.Fatalf("Run(nil) = %d, want 1", code)
	}
	if code := Run([]string{"help"}); code != 0 {
		t.Fatalf("Run(help) = %d, want 0", code)
	}
	if code := Run([]string{"reload"}); code != 1 {
		t.Fatalf("Run(reload) = %d, want 1 (removed subcommand)", code)
	}
	if code := Run([]string{"list"}); code != 0 {
		t.Fatalf("Run(list) on empty dir = %d, want 0", code)
	}

	env.setLiveBytes(raw1)
	if code := Run([]string{"save", "one"}); code != 0 {
		t.Fatalf("Run(save one) = %d, want 0", code)
	}
	if code := Run([]string{"current"}); code != 0 {
		t.Fatalf("Run(current) = %d, want 0", code)
	}

	env.setLiveBytes(raw2)
	if code := Run([]string{"save", "two"}); code != 0 {
		t.Fatalf("Run(save two) = %d, want 0", code)
	}
	if code := Run([]string{"list"}); code != 0 {
		t.Fatalf("Run(list) = %d, want 0", code)
	}
	if code := Run([]string{"use", "one", "--no-reload"}); code != 1 {
		t.Fatalf("Run(use one --no-reload) = %d, want 1 (removed flag)", code)
	}
	if code := Run([]string{"use", "one"}); code != 0 {
		t.Fatalf("Run(use one) = %d, want 0", code)
	}
	if !bytes.Equal(env.getLiveBytes(), raw1) {
		t.Fatalf("expected raw1 active after Run(use one)")
	}
	if code := Run([]string{"swap"}); code != 0 {
		t.Fatalf("Run(swap) = %d, want 0", code)
	}
	if !bytes.Equal(env.getLiveBytes(), raw2) {
		t.Fatalf("expected raw2 active after Run(swap)")
	}
	if code := Run([]string{"rm", "one"}); code != 0 {
		t.Fatalf("Run(rm one) = %d, want 0", code)
	}
}

func TestParseKeyBytes(t *testing.T) {
	cases := []struct {
		in   []byte
		want string
	}{
		{nil, ""},
		{[]byte{0x1b, '[', 'A'}, "up"},
		{[]byte{0x1b, '[', 'B'}, "down"},
		{[]byte{0x1b, 'O', 'A'}, "up"},
		{[]byte{0x1b, 'O', 'B'}, "down"},
		{[]byte{0x1b}, "esc"},
		{[]byte{'\r'}, "enter"},
		{[]byte{'\n'}, "enter"},
		{[]byte{0x03}, "esc"},
		{[]byte{0x04}, "esc"},
		{[]byte{'Q'}, "q"},
		{[]byte{'j'}, "j"},
		{[]byte{'1'}, "1"},
	}
	for _, tc := range cases {
		if got := parseKeyBytes(tc.in); got != tc.want {
			t.Fatalf("parseKeyBytes(%x) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestWritePrivateAtomicOverwritesExisting(t *testing.T) {
	p := filepath.Join(t.TempDir(), "nested", "cred.json")
	if err := writePrivateAtomic(p, []byte(`{"v":1}`)); err != nil {
		t.Fatalf("first writePrivateAtomic failed: %v", err)
	}
	if err := writePrivateAtomic(p, []byte(`{"v":2}`)); err != nil {
		t.Fatalf("overwrite writePrivateAtomic failed: %v", err)
	}
	got, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("ReadFile failed: %v", err)
	}
	if string(got) != `{"v":2}` {
		t.Fatalf("got %q, want %q", string(got), `{"v":2}`)
	}
}

func TestSyncActiveProfileRotatedRefreshTokenAndUnsavedBackup(t *testing.T) {
	env := newTestCredEnv(t)

	altRaw := []byte(`{"token":{"access_token":"tok-alt-1","refresh_token":"ref-alt-1","expiry":"2026-11-23T14:00:00Z"},"unified":true,"id_token_email":"alt@example.com"}`)
	mainRaw := []byte(`{"token":{"access_token":"tok-main-1","refresh_token":"ref-main-1","expiry":"2026-11-23T15:00:00Z"},"unified":true,"id_token_email":"main@example.com"}`)
	mainRotated := []byte(`{"token":{"access_token":"tok-main-2","refresh_token":"ref-main-rotated","expiry":"2026-12-01T15:00:00Z"},"unified":true,"id_token_email":"main@example.com"}`)
	unsavedRaw := []byte(`{"token":{"access_token":"tok-unsaved","refresh_token":"ref-unsaved","expiry":"2026-12-02T15:00:00Z"},"unified":true,"id_token_email":"unsaved@example.com"}`)

	env.setLiveBytes(altRaw)
	if _, err := Save("alt"); err != nil {
		t.Fatalf("Save(alt) failed: %v", err)
	}
	env.setLiveBytes(mainRaw)
	if _, err := Save("main"); err != nil {
		t.Fatalf("Save(main) failed: %v", err)
	}

	// Simulate re-login rotating refresh_token for main@example.com.
	env.setLiveBytes(mainRotated)
	if _, err := Use("alt"); err != nil {
		t.Fatalf("Use(alt) failed: %v", err)
	}
	if _, err := Use("main"); err != nil {
		t.Fatalf("Use(main) failed: %v", err)
	}
	if got := env.getLiveBytes(); !bytes.Equal(got, mainRotated) {
		t.Fatalf("rotated refresh token was lost:\ngot:  %s\nwant: %s", got, mainRotated)
	}

	// Unsaved active login is backed up to .last-unsaved.bak without polluting List.
	env.setLiveBytes(unsavedRaw)
	if _, err := Use("alt"); err != nil {
		t.Fatalf("Use(alt) over unsaved failed: %v", err)
	}
	bak, err := os.ReadFile(filepath.Join(env.authDir, ".last-unsaved.bak"))
	if err != nil {
		t.Fatalf("expected .last-unsaved.bak backup, got err: %v", err)
	}
	if !bytes.Equal(bak, unsavedRaw) {
		t.Fatalf("backup mismatch:\ngot:  %s\nwant: %s", bak, unsavedRaw)
	}
	list, err := List()
	if err != nil || len(list) != 2 {
		t.Fatalf("expected 2 profiles in List after backup, got %+v (err=%v)", list, err)
	}

	// Failed sync write aborts Use without clobbering the live credential.
	if runtime.GOOS != "windows" && os.Geteuid() != 0 {
		env.setLiveBytes(mainRaw)
		if err := os.Chmod(env.authDir, 0o500); err != nil {
			t.Fatalf("Chmod(0500) failed: %v", err)
		}
		t.Cleanup(func() { _ = os.Chmod(env.authDir, 0o700) })

		if _, err := Use("alt"); err == nil {
			t.Fatal("expected Use(alt) to fail when authDir is read-only and sync write fails")
		}
		if got := env.getLiveBytes(); !bytes.Equal(got, mainRaw) {
			t.Fatalf("failed sync clobbered live credential: got %s", got)
		}
		_ = os.Chmod(env.authDir, 0o700)
	}

	// Corrupt non-empty live payload is backed up before Use overwrites it.
	corruptLive := []byte("{corrupt-live-json")
	env.setLiveBytes(corruptLive)
	if _, err := Use("alt"); err != nil {
		t.Fatalf("Use(alt) over corrupt live payload failed: %v", err)
	}
	bakCorrupt, err := os.ReadFile(filepath.Join(env.authDir, ".last-unsaved.bak"))
	if err != nil {
		t.Fatalf("expected backup of corrupt live payload, got err: %v", err)
	}
	if !bytes.Equal(bakCorrupt, corruptLive) {
		t.Fatalf("corrupt backup mismatch: got %q, want %q", bakCorrupt, corruptLive)
	}

	// Non-ErrNotExist live read error aborts Use without clobbering live credential.
	origRead := readCredFn
	t.Cleanup(func() { readCredFn = origRead })
	readCredFn = func(target string) (*RawCredential, error) {
		return nil, os.ErrPermission
	}
	if _, err := Use("main"); err == nil || !errors.Is(err, os.ErrPermission) {
		t.Fatalf("expected Use to fail with os.ErrPermission, got %v", err)
	}
	readCredFn = origRead
	if got := env.getLiveBytes(); !bytes.Equal(got, altRaw) {
		t.Fatalf("failed live read clobbered live credential: got %s", got)
	}
}
