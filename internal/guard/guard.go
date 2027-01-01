package guard

import "strings"

var blockedConsumerProviders = []string{
	"antigravity",
	"google-gemini-cli",
}

var blockedConsumerModels = []string{
	"antigravity",
	"google-gemini-cli",
	"gemini-4-neon",
	"gemini-4-argon",
	"gemini-4-hydrogen",
	"gemini-4-helium",
	"gemini-4-carbon",
}

// IsBlockedGoogleModel returns true if a combined provider/model or bare model
// string targets Google Antigravity or consumer Gemini CLI OAuth endpoints, or
// is an unqualified bare gemini-* alias without an explicit provider prefix.
func IsBlockedGoogleModel(s string) bool {
	l := strings.ToLower(strings.TrimSpace(s))
	if l == "" {
		return false
	}
	if idx := strings.IndexByte(l, '/'); idx >= 0 {
		return IsBlockedGoogleProviderModel(l[:idx], l[idx+1:])
	}
	return IsBlockedGoogleProviderModel("", l)
}

// IsBlockedGoogleProviderModel evaluates provider and model together under one
// policy so paid API providers (such as google/gemini-*) are allowed while
// consumer OAuth providers, Antigravity-only models, and unqualified bare
// gemini-* aliases are rejected.
func IsBlockedGoogleProviderModel(provider, model string) bool {
	p := strings.ToLower(strings.TrimSpace(provider))
	m := strings.ToLower(strings.TrimSpace(model))
	if p == "" && m == "" {
		return false
	}
	if p == "" {
		if idx := strings.IndexByte(m, '/'); idx >= 0 {
			p = strings.TrimSpace(m[:idx])
			m = strings.TrimSpace(m[idx+1:])
		}
	}
	for _, pat := range blockedConsumerProviders {
		if strings.Contains(p, pat) {
			return true
		}
	}
	if p == "" && strings.HasPrefix(m, "gemini-") {
		return true
	}
	for _, pat := range blockedConsumerModels {
		if strings.Contains(m, pat) {
			return true
		}
	}
	return false
}
