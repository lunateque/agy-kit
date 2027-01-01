package auth

import (
	"os"
	"strings"
)

// parseKeyBytes decodes a raw terminal read into a normalized menu key token:
// "up", "down", "enter", "esc", or a lowercase single ASCII character.
func parseKeyBytes(buf []byte) string {
	if len(buf) == 0 {
		return ""
	}
	b := buf[0]
	if b == 0x1b {
		if len(buf) >= 3 && (buf[1] == '[' || buf[1] == 'O') {
			switch buf[2] {
			case 'A':
				return "up"
			case 'B':
				return "down"
			}
		}
		return "esc"
	}
	if b == '\r' || b == '\n' {
		return "enter"
	}
	if b == 0x03 || b == 0x04 {
		return "esc"
	}
	if b >= 'A' && b <= 'Z' {
		b += 'a' - 'A'
	}
	return string([]byte{b})
}

// readLineKeyFallback reads one line unbuffered from stdin so piped input does
// not consume subsequent lines intended for prompts (e.g. account name input).
func readLineKeyFallback() (string, error) {
	var line []byte
	var b [1]byte
	for {
		n, err := os.Stdin.Read(b[:])
		if n > 0 {
			if b[0] == '\n' {
				break
			}
			line = append(line, b[0])
		}
		if err != nil {
			if len(line) == 0 {
				return "", err
			}
			break
		}
	}
	s := strings.ToLower(strings.TrimSpace(string(line)))
	if s == "" {
		return "enter", nil
	}
	return s[:1], nil
}
