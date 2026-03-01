// Package extractor provides the core logic for identifying and extracting
// news items from arbitrary HTML pages without relying on RSS/Atom feeds.
package extractor

import "time"

// NewsItem represents a single extracted news article.
type NewsItem struct {
	// ID is a stable fingerprint derived from Title + PublishDate + URL.
	ID string

	// Title is the primary headline text, typically the first substantial
	// text node inside the detected news block container.
	Title string

	// URL is the canonical article URL — the first <a href="…"> inside the
	// news block, resolved to an absolute URL by the caller.
	URL string

	// PublishDate is the parsed publication date/time. The zero value
	// indicates the date could not be determined.
	PublishDate time.Time

	// Snippet holds supporting text (sub-headline, lead paragraph) found
	// in the same block but after the Title.
	Snippet string

	// ImageURL is the src of the first <img> in the block (primary image).
	ImageURL string

	// Images holds the src values of every <img> found in the block,
	// including the one in ImageURL.
	Images []string

	// Links holds the href values of every <a> found in the block,
	// including the one in URL.
	Links []string

	// RawHTML is the serialised HTML of the detected block container.
	// Useful for debugging and downstream re-processing.
	RawHTML string
}

// NewsFeed is the top-level result returned by the extractor.
type NewsFeed struct {
	// Title is the content of the page's <title> element.
	Title string

	// Link is the canonical URL of the page from which items were extracted.
	Link string

	// Language is the BCP-47 language tag detected from <html lang="…">,
	// defaulting to "en" when absent.
	Language string

	// Logo is the src of the first <img> found in the page <header> element,
	// or an empty string when none is found.
	Logo string

	// Items holds the extracted news articles ordered as they appeared on
	// the page.
	Items []NewsItem
}
