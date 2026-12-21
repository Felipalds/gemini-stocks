package services

import (
	"html"
	"os"
	"regexp"
	"strings"
)

// envOr returns the env var value, or fallback when it's unset/empty.
func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

var htmlTagRe = regexp.MustCompile(`<[^>]*>`)

// stripHTML turns an RSS description (often HTML) into a short plain-text summary.
func stripHTML(s string) string {
	s = htmlTagRe.ReplaceAllString(s, " ")
	s = html.UnescapeString(s)
	s = strings.Join(strings.Fields(s), " ")
	// Truncate by rune (not byte) so pt-BR accents are never split mid-character.
	if r := []rune(s); len(r) > 220 {
		s = strings.TrimSpace(string(r[:220])) + "…"
	}
	return s
}
