// Package textutil provides utilities for cleaning and normalizing text
// extracted from HTML nodes.
package textutil

import (
	"strings"
	"unicode"
)

// HasDigit returns true if s contains at least one Unicode digit.
func HasDigit(s string) bool {
	for _, r := range s {
		if unicode.IsDigit(r) {
			return true
		}
	}
	return false
}

// CleanText strips surrounding punctuation and whitespace that typically
// appears around date strings in news pages (e.g. «, », [, ], /, \).
func CleanText(s string) string {
	trimChars := "/\\«»[]|–—\t\n\r"
	s = strings.Trim(s, trimChars)
	// Replace non-breaking space (U+00A0) with a regular space.
	s = strings.ReplaceAll(s, "\u00A0", " ")
	return NormalizeSpaces(s)
}

// NormalizeSpaces collapses runs of whitespace into a single ASCII space.
func NormalizeSpaces(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	inSpace := false
	for _, r := range s {
		if unicode.IsSpace(r) {
			if !inSpace {
				b.WriteRune(' ')
				inSpace = true
			}
		} else {
			b.WriteRune(r)
			inSpace = false
		}
	}
	return strings.TrimSpace(b.String())
}

// IsShortEnough reports whether the text length (in runes) is within the
// given limit. Mirrors Python's "string-length(text()) < N" XPath filter
// used to exclude large content blocks.
func IsShortEnough(s string, limit int) bool {
	count := 0
	for range s {
		count++
		if count >= limit {
			return false
		}
	}
	return true
}

// StripHTMLEntities performs a lightweight replacement of the most common
// named HTML entities that may appear in date strings.
func StripHTMLEntities(s string) string {
	replacer := strings.NewReplacer(
		"&nbsp;", " ",
		"&amp;", "&",
		"&lt;", "<",
		"&gt;", ">",
		"&mdash;", "—",
		"&ndash;", "–",
		"&#160;", " ",
	)
	return replacer.Replace(s)
}
