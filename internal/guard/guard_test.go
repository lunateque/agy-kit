package guard

import "testing"

func TestIsBlockedGoogleModel(t *testing.T) {
	blocked := []string{
		"google-antigravity/gemini-4-neon-high",
		"google-gemini-cli/gemini-3.8-flash",
		"google/gemini-4-neon-high",
		"gemini-3.8-flash",
		"gemini-4-neon",
		"gemini-4-argon",
		"gemini-4-hydrogen",
		"gemini-4-helium",
		"gemini-4-carbon",
	}
	for _, m := range blocked {
		if !IsBlockedGoogleModel(m) {
			t.Fatalf("expected %q to be blocked", m)
		}
	}
	allowed := []string{
		"anthropic/claude-opus-5-5",
		"openai-codex/gpt-5.6-terra",
		"local-aigw/qwen3.8-flash-next",
		"google/gemini-3.8-flash",
		"google-vertex/gemini-2.5-pro",
		"opus",
		"",
	}
	for _, m := range allowed {
		if IsBlockedGoogleModel(m) {
			t.Fatalf("expected %q to be allowed", m)
		}
	}
}

func TestIsBlockedGoogleProviderModel(t *testing.T) {
	// Paid API provider paired with a bare model ID from harness output is allowed.
	if IsBlockedGoogleProviderModel("google", "gemini-3.8-flash") {
		t.Fatal("expected google + gemini-3.8-flash to be allowed")
	}
	if IsBlockedGoogleProviderModel("google-vertex", "gemini-2.5-pro") {
		t.Fatal("expected google-vertex + gemini-2.5-pro to be allowed")
	}

	// Consumer OAuth providers, Antigravity models, and bare gemini-* without provider are blocked.
	cases := [][2]string{
		{"google-gemini-cli", "gemini-3.8-flash"},
		{"google-antigravity", "gemini-2.5-pro"},
		{"google", "gemini-4-neon-high"},
		{"", "gemini-3.8-flash"},
	}
	for _, c := range cases {
		if !IsBlockedGoogleProviderModel(c[0], c[1]) {
			t.Fatalf("expected provider=%q model=%q to be blocked", c[0], c[1])
		}
	}
}
