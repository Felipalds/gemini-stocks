package services

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestEnvOr(t *testing.T) {
	const key = "NEWS_TEST_ENVOR_KEY"

	// Unset → fallback.
	if got := envOr(key, "fallback"); got != "fallback" {
		t.Errorf("envOr unset = %q, want fallback", got)
	}

	// Set but whitespace-only → fallback.
	t.Setenv(key, "   ")
	if got := envOr(key, "fallback"); got != "fallback" {
		t.Errorf("envOr blank = %q, want fallback", got)
	}

	// Set → trimmed value.
	t.Setenv(key, "  https://example.com  ")
	if got := envOr(key, "fallback"); got != "https://example.com" {
		t.Errorf("envOr set = %q, want trimmed value", got)
	}
}

func TestStripHTML(t *testing.T) {
	cases := map[string]string{
		"<p>Hello <b>world</b></p>":      "Hello world",
		"A &amp; B &lt;ok&gt;":           "A & B <ok>",
		"   spaced    out   text   ":     "spaced out text",
		`<a href="x">Link</a> and after`: "Link and after",
	}
	for in, want := range cases {
		if got := stripHTML(in); got != want {
			t.Errorf("stripHTML(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestStripHTMLTruncatesByRune(t *testing.T) {
	// 300 accented runes: byte-slicing would split a rune; rune-slicing must not.
	long := strings.Repeat("ç", 300)
	got := stripHTML(long)
	if r := []rune(got); len(r) > 221 { // 220 runes + ellipsis
		t.Errorf("not truncated by rune: %d runes", len(r))
	}
	if !utf8.ValidString(got) {
		t.Errorf("stripHTML produced invalid UTF-8: %q", got)
	}
}
