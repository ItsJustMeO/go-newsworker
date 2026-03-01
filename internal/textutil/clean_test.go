package textutil_test

import (
	"testing"

	"github.com/ItsJustMeO/go-newsworker/internal/textutil"
)

func TestHasDigit(t *testing.T) {
	tests := []struct {
		input string
		want  bool
	}{
		{"2024-12-31", true},
		{"December 31", true},
		{"no digits here", false},
		{"", false},
		{"abc123", true},
		{" 9 ", true},
		// Multi-byte Unicode digit.
		{"٣ مارس", true}, // Arabic digit 3
	}
	for _, tc := range tests {
		got := textutil.HasDigit(tc.input)
		if got != tc.want {
			t.Errorf("HasDigit(%q) = %v, want %v", tc.input, got, tc.want)
		}
	}
}

func TestCleanText(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		// Leading/trailing punctuation stripped.
		{"/ 2024-12-31 /", "2024-12-31"},
		{"«2024-12-31»", "2024-12-31"},
		{"[2024-12-31]", "2024-12-31"},
		// Non-breaking space replaced.
		{"December\u00A031,\u00A02024", "December 31, 2024"},
		// Whitespace collapsed.
		{"  hello   world  ", "hello world"},
		// Tabs and newlines collapsed.
		{"hello\t\nworld", "hello world"},
		// Already clean.
		{"2024-12-31", "2024-12-31"},
		// Empty.
		{"", ""},
	}
	for _, tc := range tests {
		got := textutil.CleanText(tc.input)
		if got != tc.want {
			t.Errorf("CleanText(%q) = %q, want %q", tc.input, got, tc.want)
		}
	}
}

func TestNormalizeSpaces(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"  foo   bar  ", "foo bar"},
		{"foo\t\t\tbar", "foo bar"},
		{"foo\n\nbar", "foo bar"},
		{"already fine", "already fine"},
		{"", ""},
	}
	for _, tc := range tests {
		got := textutil.NormalizeSpaces(tc.input)
		if got != tc.want {
			t.Errorf("NormalizeSpaces(%q) = %q, want %q", tc.input, got, tc.want)
		}
	}
}

func TestIsShortEnough(t *testing.T) {
	// IsShortEnough returns true when rune count < limit.
	if !textutil.IsShortEnough("hello", 10) {
		t.Error("\"hello\" should be short enough for limit 10")
	}
	if textutil.IsShortEnough("hello", 5) {
		t.Error("\"hello\" (5 runes) should NOT be short enough for limit 5 (requires < 5)")
	}
	if !textutil.IsShortEnough("", 1) {
		t.Error("empty string should be short enough for any positive limit")
	}
	// Multi-byte runes: "日本語" is 3 runes but 9 bytes.
	if !textutil.IsShortEnough("日本語", 4) {
		t.Error("3-rune string should be short enough for limit 4")
	}
	if textutil.IsShortEnough("日本語", 3) {
		t.Error("3-rune string should NOT be short enough for limit 3")
	}
}

func TestStripHTMLEntities(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"Hello&nbsp;World", "Hello World"},
		{"&lt;b&gt;bold&lt;/b&gt;", "<b>bold</b>"},
		{"AT&amp;T", "AT&T"},
		{"&#160;space", " space"},
		{"no entities", "no entities"},
	}
	for _, tc := range tests {
		got := textutil.StripHTMLEntities(tc.input)
		if got != tc.want {
			t.Errorf("StripHTMLEntities(%q) = %q, want %q", tc.input, got, tc.want)
		}
	}
}
