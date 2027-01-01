# agy-kit

Zero-dependency Go toolkit for Antigravity CLI (`agy`) packaged as a single static binary for Linux, macOS, and Windows.

## Install

### Prebuilt Binaries (GitHub Releases)

Release archives are built and published on `v*` tags via `.github/workflows/release.yml` on [GitHub Releases](https://github.com/lunateque/agy-kit/releases):

- Linux: `agy-kit_<version>_linux_amd64.tar.gz`, `agy-kit_<version>_linux_arm64.tar.gz`
- macOS: `agy-kit_<version>_darwin_amd64.tar.gz`, `agy-kit_<version>_darwin_arm64.tar.gz`
- Windows: `agy-kit_<version>_windows_amd64.zip`, `agy-kit_<version>_windows_arm64.zip`

Verify checksums and extract:

```bash
# Linux
sha256sum -c SHA256SUMS.txt --ignore-missing
tar -xzf agy-kit_<version>_linux_amd64.tar.gz
install -m 0755 agy-kit ~/.local/bin/agy-kit

# macOS
shasum -a 256 -c SHA256SUMS.txt --ignore-missing
tar -xzf agy-kit_<version>_darwin_arm64.tar.gz
install -m 0755 agy-kit /usr/local/bin/agy-kit
```

```powershell
# Windows (PowerShell)
$zip = "agy-kit_<version>_windows_amd64.zip"
$expected = (Select-String -Path SHA256SUMS.txt -Pattern "\b$([regex]::Escape($zip))$").Line.Split()[0]
$actual = (Get-FileHash -Algorithm SHA256 $zip).Hash.ToLower()
if ($actual -ne $expected) { throw "Checksum mismatch" }
Expand-Archive $zip -DestinationPath "$HOME\bin" -Force
```

### Go Install

Requires Go 1.24 or later (installs the latest tagged release):

```bash
go install github.com/lunateque/agy-kit/cmd/agy-kit@latest
```

### Build From Source

```bash
# Linux / macOS
CGO_ENABLED=0 go build -trimpath -o bin/agy-kit ./cmd/agy-kit
```

```powershell
# Windows (PowerShell)
$env:CGO_ENABLED = "0"
go build -trimpath -o bin/agy-kit.exe ./cmd/agy-kit
```

## Platform Support

| Subsystem | Linux (`amd64`/`arm64`) | macOS (`amd64`/`arm64`) | Windows (`amd64`/`arm64`) |
| --- | --- | --- | --- |
| `telemetry` (`hook`, `statusline`, `stats`, `config`) | Supported (`flock`, `TIOCGWINSZ`) | Supported (`flock`, `TIOCGWINSZ`) | Supported (`LockFileEx`, `CONOUT$`, shared reads) |
| `bridge` (MCP stdio server) | Supported (`setpgid` group cleanup) | Supported (`setpgid` group cleanup) | Supported (Job Objects, rejects `.cmd`/`.bat` shims) |
| `auth` (`save`, `list`, `current`, `use`, `swap`, `rm`) | Unified token file (`0600`) | Unified token file (`0600`)* | Windows Credential Manager (`gemini:antigravity`) |
| `auth menu` (interactive picker) | Raw TTY (`TCGETS`/`TCSETS`) | Raw TTY (`TIOCGETA`/`TIOCSETA`) | Raw console + VT input/output |

\* On Linux and macOS, `auth` reads and atomically writes the `agy` unified token file (`~/.gemini/antigravity-cli/antigravity-oauth-token-unified`, overridable via `AGY_TOKEN_FILE`). macOS Keychain is not queried directly.

## Subsystems

- `telemetry` - Per-call and session TPS estimates, prompt cache hit rate, quota buckets, width-adaptive statusline (estimated costs are prefixed with `~`), and historical `stats` via `agy` hooks (`PreInvocation`, `PostInvocation`, `Stop`). TPS is derived from wall-clock proxies recorded in the `SRC` column of `stats`: `hook_wall` (time between `PreInvocation` and `PostInvocation`/`Stop`), `step_delta` (transcript timestamp delta across consecutive tool steps, which can include tool latency), `approx` (fallback from step creation time), and `transcript` (no usable duration; duration and TPS are omitted).
- `bridge` - One-way MCP stdio server (`agy -> omp / claude`) with synchronous (`run_agent`) and asynchronous (`spawn_agent`, `wait_agent`, `list_jobs`) job execution, process-tree cleanup, recursion guard, and a Google consumer OAuth model blocklist (`omp` models must use explicit `provider/model` syntax; paid API providers such as `google/gemini-*` are allowed while consumer OAuth providers, Antigravity-only models, and bare `gemini-*` aliases are blocked; resumed sessions and aliases are also checked post-run).
- `auth` - Multi-account OAuth profile switcher (`save`, `list`, `current`, `use`, `swap`, `menu`, `rm`) with atomic writes and pre-switch sync (matching by refresh-token fingerprint, falling back to a unique email match after token rotation, and backing up the most recent unsaved or invalid active credential to `.last-unsaved.bak` in `AGY_AUTH_DIR`).

### Auth Storage Security Note

Saved profiles in `AGY_AUTH_DIR` (`~/.agy-auth/<name>.json`) and `.last-unsaved.bak` store the raw OAuth payload (including access and refresh tokens) as plaintext JSON. On Linux and macOS, `agy-kit` creates directories with mode `0700` and credential files with mode `0600`. On Windows, Go's `0600` mode does not set a restrictive NTFS ACL; saved profiles are copied out of Windows Credential Manager as plaintext files protected by your user profile directory ACLs.

## Usage

```bash
# Version
agy-kit version
agy-kit --version
agy-kit -v

# Telemetry
agy-kit telemetry stats today       # Per-model TPS and cache summary for today
agy-kit telemetry stats last 25     # Per-model summary plus the last 25 logged calls
agy-kit telemetry config show       # Show statusline configuration
agy-kit telemetry config set max_lines 1
agy-kit statusline                  # Shorthand for 'telemetry statusline'
agy-kit stats today                 # Shorthand for 'telemetry stats'

# Bridge (MCP stdio server)
agy-kit bridge

# Auth
agy-kit auth save main              # Save active agy OAuth credential
agy-kit auth list                   # List saved profiles
agy-kit auth current                # Show active account
agy-kit auth use alt                # Switch active profile
agy-kit auth swap                   # Cycle to the next saved profile
agy-kit auth menu                   # Interactive account picker
agy-kit auth rm alt                 # Delete a saved profile
```

### Environment Overrides

- `AGY_AUTH_DIR` - Directory for saved plaintext OAuth profile JSON files (default: `~/.agy-auth`).
- `AGY_TOKEN_FILE` - Path to the active `agy` OAuth token file on Linux and macOS (default: `~/.gemini/antigravity-cli/antigravity-oauth-token-unified`).
- `AGY_TELEMETRY_DIR` - Directory for telemetry state, config, and `requests.jsonl` (default: `~/.agy-telemetry`).

## Configuration Examples

Both examples invoke `agy-kit` via `PATH` and work across Linux, macOS, and Windows. If `agy-kit` is not on `PATH`, replace `agy-kit` with the full executable path.

- [examples/hooks.json](examples/hooks.json) - `agy` hook wiring for `telemetry`.
- [examples/mcp_config.json](examples/mcp_config.json) - MCP server registration for `agy-kit bridge`.
