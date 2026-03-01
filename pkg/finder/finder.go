// Package finder discovers RSS/Atom feed URLs on a given HTML page. It
// implements the same three discovery strategies as the Python FeedsFinder:
//
//  1. <link rel="alternate" type="application/rss+xml|atom+xml"> in <head>.
//  2. <a href="…"> anchors whose path component looks like a feed URL.
//  3. Heuristic feed URL path patterns derived from the page's origin.
//
// All strategies are tried for every call and their results are merged and
// de-duplicated. Resolved URLs are always absolute.
package finder

import (
	"context"
	"strings"

	"golang.org/x/net/html"

	"github.com/ItsJustMeO/go-newsworker/internal/domutil"
	"github.com/ItsJustMeO/go-newsworker/internal/urlutil"
)

// FeedLink represents a discovered feed URL with optional metadata.
type FeedLink struct {
	// URL is the absolute URL of the feed.
	URL string

	// Title is the human-readable title from the <link> element, if present.
	Title string

	// Kind is "rss", "atom", or "unknown".
	Kind string
}

// feedContentTypes maps MIME type substrings → kind label.
var feedContentTypes = map[string]string{
	"application/rss+xml":  "rss",
	"application/atom+xml": "atom",
	"text/xml":             "rss",
	"application/xml":      "rss",
}

// feedPathFragments holds path sub-strings that strongly indicate a feed URL.
var feedPathFragments = []string{
	"/rss", "/feed", "/atom", "/feeds", ".rss", ".xml", ".atom",
	"/rss.xml", "/feed.xml", "/atom.xml", "/syndication",
}

// heuristicPaths are common feed endpoint patterns tried against the page origin.
var heuristicPaths = []string{
	"/rss", "/feed", "/feeds", "/rss.xml", "/feed.xml", "/atom.xml",
	"/feeds/all.atom.xml", "/blog/feed", "/news/feed",
}

// Finder discovers feed links on HTML pages.
type Finder struct {
	baseURL string
}

// New creates a Finder for the page at baseURL. baseURL is used both to
// resolve relative hrefs and to generate heuristic feed candidates.
func New(baseURL string) *Finder {
	return &Finder{baseURL: baseURL}
}

// Find runs all discovery strategies against doc and returns a de-duplicated
// list of feed URLs. ctx cancellation is respected between strategy phases.
func (f *Finder) Find(ctx context.Context, doc *html.Node) ([]FeedLink, error) {
	seen := make(map[string]bool)
	var results []FeedLink

	add := func(link FeedLink) {
		if link.URL == "" || seen[link.URL] {
			return
		}
		seen[link.URL] = true
		results = append(results, link)
	}

	// Strategy 1: <link rel="alternate"> in <head>.
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
	}
	for _, fl := range f.fromLinkElements(doc) {
		add(fl)
	}

	// Strategy 2: <a href="…"> anchors whose path looks like a feed.
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
	}
	for _, fl := range f.fromAnchors(doc) {
		add(fl)
	}

	// Strategy 3: Heuristic paths against the page origin.
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
	}
	for _, fl := range f.fromHeuristics() {
		add(fl)
	}

	return results, nil
}

// fromLinkElements scans for <link rel="alternate" type="…rss…|…atom…">.
func (f *Finder) fromLinkElements(doc *html.Node) []FeedLink {
	var found []FeedLink

	domutil.Walk(doc, func(n *html.Node) bool {
		if n.Type != html.ElementNode || n.Data != "link" {
			return true
		}

		rel, _ := domutil.Attr(n, "rel")
		if !strings.EqualFold(strings.TrimSpace(rel), "alternate") {
			return true
		}

		typ, _ := domutil.Attr(n, "type")
		kind := kindFromMIME(typ)
		if kind == "" {
			return true
		}

		href, ok := domutil.Attr(n, "href")
		if !ok || href == "" {
			return true
		}

		title, _ := domutil.Attr(n, "title")

		found = append(found, FeedLink{
			URL:   urlutil.Resolve(f.baseURL, href),
			Title: title,
			Kind:  kind,
		})
		return true
	})

	return found
}

// fromAnchors scans every <a href="…"> and keeps those whose URL path
// contains a known feed path fragment.
func (f *Finder) fromAnchors(doc *html.Node) []FeedLink {
	var found []FeedLink

	domutil.Walk(doc, func(n *html.Node) bool {
		if n.Type != html.ElementNode || n.Data != "a" {
			return true
		}

		href, ok := domutil.Attr(n, "href")
		if !ok || href == "" {
			return true
		}

		lhref := strings.ToLower(href)
		if !looksLikeFeed(lhref) {
			return true
		}

		abs := urlutil.Resolve(f.baseURL, href)
		if abs == "" {
			return true
		}

		found = append(found, FeedLink{
			URL:  abs,
			Kind: kindFromPath(lhref),
		})
		return true
	})

	return found
}

// fromHeuristics generates candidate feed URLs by appending common feed
// paths to the page origin.
func (f *Finder) fromHeuristics() []FeedLink {
	origin := urlutil.Origin(f.baseURL)
	if origin == "" {
		return nil
	}

	var found []FeedLink
	for _, path := range heuristicPaths {
		found = append(found, FeedLink{
			URL:  origin + path,
			Kind: kindFromPath(path),
		})
	}
	return found
}

// ── Helpers ───────────────────────────────────────────────────────────────────

// kindFromMIME returns "rss", "atom", or "" for a given content-type string.
func kindFromMIME(mime string) string {
	lower := strings.ToLower(strings.TrimSpace(mime))
	for prefix, kind := range feedContentTypes {
		if strings.HasPrefix(lower, prefix) {
			return kind
		}
	}
	return ""
}

// looksLikeFeed returns true when the URL string contains a feed path fragment.
func looksLikeFeed(u string) bool {
	for _, frag := range feedPathFragments {
		if strings.Contains(u, frag) {
			return true
		}
	}
	return false
}

// kindFromPath guesses the feed kind from the URL path.
func kindFromPath(u string) string {
	if strings.Contains(u, "atom") {
		return "atom"
	}
	return "rss"
}

// Find is a package-level shortcut.
func Find(ctx context.Context, doc *html.Node, baseURL string) ([]FeedLink, error) {
	return New(baseURL).Find(ctx, doc)
}
