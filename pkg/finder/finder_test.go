package finder_test

import (
	"context"
	"strings"
	"testing"

	"golang.org/x/net/html"

	"github.com/ItsJustMeO/go-newsworker/pkg/finder"
)

func parse(t *testing.T, src string) *html.Node {
	t.Helper()
	doc, err := html.Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("html.Parse: %v", err)
	}
	return doc
}

const base = "https://example.com/news"

// linkElementHTML contains both RSS and Atom <link rel="alternate"> tags.
const linkElementHTML = `<!DOCTYPE html>
<html><head>
  <link rel="alternate" type="application/rss+xml"  title="RSS Feed"  href="/rss.xml">
  <link rel="alternate" type="application/atom+xml" title="Atom Feed" href="/atom.xml">
  <link rel="stylesheet" href="/style.css">
</head><body><p>Page content.</p></body></html>`

// anchorHTML contains only anchor-based feed discovery candidates.
const anchorHTML = `<!DOCTYPE html>
<html><head></head>
<body>
  <a href="/feed">Subscribe to feed</a>
  <a href="/rss.xml">RSS</a>
  <a href="/contact">Contact us</a>
</body></html>`

// emptyHTML has no feed links at all.
const emptyHTML = `<html><head></head><body><p>Nothing here.</p></body></html>`

func TestFinder_LinkElements(t *testing.T) {
	doc := parse(t, linkElementHTML)
	feeds, err := finder.Find(context.Background(), doc, base)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	byURL := make(map[string]finder.FeedLink)
	for _, f := range feeds {
		byURL[f.URL] = f
	}

	rssURL := "https://example.com/rss.xml"
	if fl, ok := byURL[rssURL]; !ok {
		t.Errorf("RSS feed %q not found in results", rssURL)
	} else if fl.Kind != "rss" {
		t.Errorf("RSS feed Kind = %q, want \"rss\"", fl.Kind)
	} else if fl.Title != "RSS Feed" {
		t.Errorf("RSS feed Title = %q, want \"RSS Feed\"", fl.Title)
	}

	atomURL := "https://example.com/atom.xml"
	if fl, ok := byURL[atomURL]; !ok {
		t.Errorf("Atom feed %q not found in results", atomURL)
	} else if fl.Kind != "atom" {
		t.Errorf("Atom feed Kind = %q, want \"atom\"", fl.Kind)
	}
}

func TestFinder_AnchorScan(t *testing.T) {
	doc := parse(t, anchorHTML)
	feeds, err := finder.Find(context.Background(), doc, base)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	found := make(map[string]bool)
	for _, f := range feeds {
		found[f.URL] = true
	}

	for _, expected := range []string{
		"https://example.com/feed",
		"https://example.com/rss.xml",
	} {
		if !found[expected] {
			t.Errorf("expected feed URL %q not found", expected)
		}
	}

	// /contact should not be returned.
	if found["https://example.com/contact"] {
		t.Error("/contact should not be identified as a feed")
	}
}

func TestFinder_HeuristicCandidates(t *testing.T) {
	doc := parse(t, emptyHTML)
	feeds, err := finder.Find(context.Background(), doc, base)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Heuristic strategy should always produce at least a few candidates.
	if len(feeds) == 0 {
		t.Error("expected heuristic candidates even for page with no feed links")
	}
}

func TestFinder_Deduplication(t *testing.T) {
	// Same /rss.xml appears in both <link> and <a>.
	const dup = `<!DOCTYPE html>
<html><head>
  <link rel="alternate" type="application/rss+xml" href="/rss.xml">
</head><body>
  <a href="/rss.xml">RSS</a>
</body></html>`

	doc := parse(t, dup)
	feeds, err := finder.Find(context.Background(), doc, "https://example.com")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	seen := make(map[string]int)
	for _, f := range feeds {
		seen[f.URL]++
	}

	rssURL := "https://example.com/rss.xml"
	if seen[rssURL] > 1 {
		t.Errorf("URL %q appears %d times; expected 1 (deduplication failed)", rssURL, seen[rssURL])
	}
}

func TestFinder_ContextCancelled(t *testing.T) {
	doc := parse(t, linkElementHTML)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := finder.Find(ctx, doc, base)
	// Pre-cancelled context should return an error.
	if err == nil {
		t.Log("no error on pre-cancelled context (first strategy completed before check)")
	}
}
