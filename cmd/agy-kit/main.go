package main

import (
	"fmt"
	"os"
	"runtime/debug"

	"github.com/lunateque/agy-kit/internal/auth"
	"github.com/lunateque/agy-kit/internal/bridge"
	"github.com/lunateque/agy-kit/internal/telemetry"
)

var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

func resolveVersionMeta(ver, rev, built string, info *debug.BuildInfo) (string, string, string) {
	if info != nil {
		if (ver == "" || ver == "dev") && info.Main.Version != "" && info.Main.Version != "(devel)" {
			ver = info.Main.Version
		}
		for _, s := range info.Settings {
			switch s.Key {
			case "vcs.revision":
				if (rev == "" || rev == "none") && s.Value != "" {
					if len(s.Value) > 12 {
						rev = s.Value[:12]
					} else {
						rev = s.Value
					}
				}
			case "vcs.time":
				if (built == "" || built == "unknown") && s.Value != "" {
					built = s.Value
				}
			}
		}
	}
	return ver, rev, built
}

func effectiveVersionMeta() (string, string, string) {
	info, _ := debug.ReadBuildInfo()
	return resolveVersionMeta(version, commit, date, info)
}

func formatVersion(ver, rev, built string) string {
	if rev == "" || rev == "none" {
		if built == "" || built == "unknown" {
			return fmt.Sprintf("agy-kit %s", ver)
		}
		return fmt.Sprintf("agy-kit %s (built %s)", ver, built)
	}
	if built == "" || built == "unknown" {
		return fmt.Sprintf("agy-kit %s (commit %s)", ver, rev)
	}
	return fmt.Sprintf("agy-kit %s (commit %s, built %s)", ver, rev, built)
}

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(1)
	}

	ver, rev, built := effectiveVersionMeta()

	var code int
	switch os.Args[1] {
	case "telemetry":
		code = telemetry.Run(os.Args[2:])
	case "statusline":
		code = telemetry.Run(append([]string{"statusline"}, os.Args[2:]...))
	case "stats":
		code = telemetry.Run(append([]string{"stats"}, os.Args[2:]...))
	case "bridge":
		code = bridge.Run(ver)
	case "auth":
		code = auth.Run(os.Args[2:])
	case "version", "--version", "-v":
		fmt.Println(formatVersion(ver, rev, built))
		code = 0
	case "help", "--help", "-h":
		usage()
		code = 0
	default:
		fmt.Fprintln(os.Stderr, "unknown command:", os.Args[1])
		usage()
		code = 1
	}
	os.Exit(code)
}

func usage() {
	fmt.Println(`agy-kit - Zero-dependency toolkit for Antigravity CLI (agy)

Usage:
  agy-kit telemetry <hook|statusline|stats|config>   Telemetry hooks, stats, and statusline
  agy-kit statusline                                 Shorthand for 'telemetry statusline'
  agy-kit stats [today|all|last N]                   Shorthand for 'telemetry stats'
  agy-kit auth <save|list|current|use|swap|menu|rm>  Manage and switch agy OAuth accounts
  agy-kit bridge                                     MCP stdio server (agy -> omp/claude)
  agy-kit version                                    Print version`)
}
