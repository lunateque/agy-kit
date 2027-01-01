# agy-kit

Zero-dependency Go toolkit for Antigravity CLI (`agy`) packaged as a single static binary.

## Subsystems

- `telemetry` - Per-call and session TPS, prompt cache hit rate, quota buckets, width-adaptive Tokyo Night statusline, and historical `stats` via `agy` hooks (`PreInvocation`, `PostInvocation`, `Stop`).
- `bridge` - One-way MCP stdio server (`agy -> omp / claude`) with synchronous (`run_agent`) and asynchronous (`spawn_agent`, `wait_agent`, `list_jobs`) job execution, process-tree cleanup, recursion guard, and a Google consumer OAuth model blocklist.
- `auth` - Multi-account OAuth profile switcher (`save`, `list`, `current`, `use`, `swap`, `reload`, `menu`, `rm`) backed by Windows Credential Manager with session-safe `herdr` pane reloads.

## Build

```bash
go build -o bin/agy-kit ./cmd/agy-kit
# Windows:
go build -o bin/agy-kit.exe ./cmd/agy-kit
```

## Usage

```bash
# Telemetry
agy-kit telemetry stats today       # Per-model TPS and cache summary for today
agy-kit telemetry stats last 25     # Show last 25 logged calls
agy-kit telemetry config show       # Show statusline configuration
agy-kit telemetry config set max_lines 1
agy-kit statusline                  # Shorthand for 'telemetry statusline'
agy-kit stats today                 # Shorthand for 'telemetry stats'

# Bridge (MCP stdio server)
agy-kit bridge

# Auth (Windows Credential Manager + herdr)
agy-kit auth save main              # Save active agy OAuth credential
agy-kit auth list                   # List saved profiles
agy-kit auth use alt                # Switch profile and reload idle agy panes
agy-kit auth swap                   # Cycle to the next saved profile
agy-kit auth reload                 # Relaunch idle agy panes preserving conversation IDs
```

## Configuration Examples

- [examples/hooks.json](examples/hooks.json) - `agy` hook wiring for `telemetry`.
- [examples/mcp_config.json](examples/mcp_config.json) - MCP server registration for `agy-kit bridge`.
