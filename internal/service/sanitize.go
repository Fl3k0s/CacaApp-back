package service

import (
	"html"
	"net/mail"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	usernameRegex = regexp.MustCompile(`^[a-zA-Z0-9_.-]{3,30}$`)
	htmlTagRegex  = regexp.MustCompile(`<[^>]*>`)
	multiSpaceRe  = regexp.MustCompile(`[ \t]+`)
)

func ValidateAndNormalizeEmail(raw string) (string, bool) {
	trimmed := strings.TrimSpace(strings.ToLower(raw))
	if trimmed == "" || len(trimmed) > 255 {
		return "", false
	}
	addr, err := mail.ParseAddress(trimmed)
	if err != nil || addr.Address != trimmed {
		return "", false
	}
	parts := strings.Split(trimmed, "@")
	if len(parts) != 2 || !strings.Contains(parts[1], ".") {
		return "", false
	}
	return trimmed, true
}

func ValidateUsername(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if !usernameRegex.MatchString(trimmed) {
		return "", false
	}
	return trimmed, true
}

func ValidatePassword(raw string) bool {
	length := utf8.RuneCountInString(raw)
	return length >= 8 && length <= 128
}

// SanitizeAnswer strips HTML tags and control characters, normalizes whitespace, and trims edges.
func SanitizeAnswer(raw string) string {
	// Unescape once before stripping tags to prevent double-encoded payloads like &lt;script&gt;.
	cleaned := html.UnescapeString(raw)
	cleaned = htmlTagRegex.ReplaceAllString(cleaned, "")

	var b strings.Builder
	b.Grow(len(cleaned))
	for _, r := range cleaned {
		switch {
		case r == '\n' || r == '\r':
			b.WriteRune(' ')
		case unicode.IsControl(r):
			continue
		default:
			b.WriteRune(r)
		}
	}

	normalized := multiSpaceRe.ReplaceAllString(b.String(), " ")
	return strings.TrimSpace(normalized)
}
