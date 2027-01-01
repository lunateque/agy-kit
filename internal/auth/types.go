package auth

import "time"

const (
	TargetGeminiAntigravity = "gemini:antigravity"
	maxCredBlobSize         = 1 << 20 // 1 MiB safety bound
)

type RawCredential struct {
	Target  string
	User    string
	Type    uint32
	Persist uint32
	Blob    []byte
}

type StoredCred struct {
	Name        string    `json:"name"`
	Email       string    `json:"email"`
	RefreshFP   string    `json:"refresh_fp,omitempty"`
	Target      string    `json:"target"`
	User        string    `json:"user"`
	Type        uint32    `json:"type"`
	Persist     uint32    `json:"persist"`
	RawJSON     string    `json:"raw_json"`
	SavedAt     time.Time `json:"saved_at"`
	TokenExpiry string    `json:"token_expiry,omitempty"`
}

type AccountInfo struct {
	Name        string `json:"name"`
	Email       string `json:"email"`
	RefreshFP   string `json:"refresh_fp,omitempty"`
	Active      bool   `json:"active"`
	TokenExpiry string `json:"token_expiry,omitempty"`
	SavedAt     string `json:"saved_at,omitempty"`
}

type oauthPayload struct {
	Token struct {
		AccessToken  string `json:"access_token"`
		TokenType    string `json:"token_type"`
		RefreshToken string `json:"refresh_token"`
		Expiry       string `json:"expiry"`
		ExpiresIn    int    `json:"expires_in"`
	} `json:"token"`
	AuthMethod   string `json:"auth_method"`
	Unified      bool   `json:"unified"`
	IDTokenEmail string `json:"id_token_email"`
}
