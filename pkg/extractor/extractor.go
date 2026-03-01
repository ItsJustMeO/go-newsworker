// Package extractor implements the core news-block detection algorithm.
//
// The algorithm is date-centric: it first locates text nodes that contain
// a recognisable date, clusters consecutive same-depth matches by their
// lowest common ancestor, and then walks each cluster container to assemble
// NewsItem values.
//
// Concurrency model
//
//	Cluster extraction is parallelised: each cluster is processed in its
//	own goroutine. context.Context is respected throughout; callers can
//	cancel mid-flight without goroutine leaks.
package extractor

import (
	"context"
	"crypto/md5"
	"fmt"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/html"

	"github.com/ItsJustMeO/go-newsworker/internal/domutil"
	"github.com/ItsJustMeO/go-newsworker/internal/textutil"
	"github.com/ItsJustMeO/go-newsworker/pkg/patterns"
)

// ── Constants ─────────────────────────────────────────────────────────────────

// maxTextLength is the maximum rune-length of a candidate date text node.
const maxTextLength = 80

// minClusterSize is the default minimum number of distinct date nodes before
// a common ancestor is promoted to a cluster root.
const minClusterSize = 2

// ── Class/ID keyword heuristics ──────────────────────────────────────────────
// Ported from Python's consts.py DATE_CLASSES_KEYWORDS and NEWS_CLASSES_KEYWORDS.
// Matched as case-insensitive substrings of the combined class + id attributes.

// dateClassKeywords is used to identify nodes that likely hold a publication
// date even if surrounding text isn't short enough to pass the normal filter.
var dateClassKeywords = []string{
	"news_date", "news-date-time", "date", "news-date", "newslistdate",
	"createdate", "date_block", "b_date", "entry-date", "pub_date",
	"g-date", "post-date", "timestamp", "publish_time", "news_time",
	"article-date", "article_date", "published", "pubdate", "postdate",
	"newsdate", "newsdatetime", "item-date", "list-date", "time",
	"created", "modified", "updated",
}

// newsBlockKeywords is used to lower the clustering threshold: a container
// whose class/id matches one of these is treated as a confirmed news block
// even when it holds only a single date node.
var newsBlockKeywords = []string{
	"news-item", "news", "latestnews", "news_title", "news-title",
	"news_item", "news-text", "news-list", "newsblock", "news-block",
	"news-content", "news_content", "newsItem", "newsContent",
	"article", "article-item", "post", "post-item", "story",
	"feed-item", "feed_item", "entry", "list-item", "listitem",
	"novost", "novosti",
}

// hasKeyword returns true when any keyword in the list appears as a
// case-insensitive substring of s.
func hasKeyword(s string, keywords []string) bool {
	lower := strings.ToLower(s)
	for _, kw := range keywords {
		if strings.Contains(lower, kw) {
			return true
		}
	}
	return false
}

// nodeIsDateLabelled returns true when the element node n carries a class or
// id attribute that matches a known date-class keyword.
func nodeIsDateLabelled(n *html.Node) bool {
	return n.Type == html.ElementNode && hasKeyword(domutil.ClassOrID(n), dateClassKeywords)
}

// nodeIsNewsBlock returns true when the element node n carries a class or id
// attribute that matches a known news-block keyword.
func nodeIsNewsBlock(n *html.Node) bool {
	return n.Type == html.ElementNode && hasKeyword(domutil.ClassOrID(n), newsBlockKeywords)
}

// ── Public API ────────────────────────────────────────────────────────────────

// Extractor holds the configuration for the extraction pipeline.
type Extractor struct {
	engine        *patterns.DateEngine
	maxTextLength int
	minCluster    int
}

// New returns an Extractor with all built-in date patterns and sensible
// defaults. No global state is shared between instances.
func New() *Extractor {
	return &Extractor{
		engine:        patterns.NewDateEngine(),
		maxTextLength: maxTextLength,
		minCluster:    minClusterSize,
	}
}

// FindNewsBlocks scans the HTML subtree rooted at root, identifies clusters
// of date-bearing nodes sharing a common ancestor, and extracts a NewsItem
// for each detected news block.
//
// ctx is checked for cancellation at every major step.
func (e *Extractor) FindNewsBlocks(ctx context.Context, root *html.Node) ([]NewsItem, error) {
	dateNodes, err := e.collectDateNodes(ctx, root)
	if err != nil {
		return nil, err
	}
	if len(dateNodes) == 0 {
		return nil, nil
	}

	clusters := buildClusters(dateNodes, e.minCluster)
	if len(clusters) == 0 {
		return nil, nil
	}

	return extractFromClusters(ctx, clusters)
}

// ExtractFeed is the high-level entry point. It calls FindNewsBlocks and
// supplements the result with page-level metadata (title, language, logo).
//
// baseURL should be the URL the document was fetched from; it is stored in
// NewsFeed.Link. lang is the language hint from the HTTP layer (e.g. from the
// Content-Language header); it is used when <html lang="…"> is absent.
func (e *Extractor) ExtractFeed(ctx context.Context, root *html.Node, baseURL, lang string) (*NewsFeed, error) {
	items, err := e.FindNewsBlocks(ctx, root)
	if err != nil {
		return nil, err
	}

	detectedLang := extractLanguage(root)
	if detectedLang == "" {
		detectedLang = lang
	}
	if detectedLang == "" {
		detectedLang = "en"
	}

	return &NewsFeed{
		Title:    extractPageTitle(root),
		Link:     baseURL,
		Language: detectedLang,
		Logo:     extractLogo(root),
		Items:    items,
	}, nil
}

// FindNewsBlocks is a package-level convenience wrapper over a default
// Extractor, satisfying the function-based signature in the architectural spec.
func FindNewsBlocks(ctx context.Context, root *html.Node) ([]NewsItem, error) {
	return New().FindNewsBlocks(ctx, root)
}

// ExtractFeed is a package-level convenience wrapper over a default Extractor.
func ExtractFeed(ctx context.Context, root *html.Node, baseURL, lang string) (*NewsFeed, error) {
	return New().ExtractFeed(ctx, root, baseURL, lang)
}

// ── Internal types ────────────────────────────────────────────────────────────

type dateNode struct {
	node  *html.Node
	date  time.Time
	depth int
	text  string
}

type cluster struct {
	root  *html.Node
	nodes []*dateNode
}

// ── Phase 1: collect date nodes ───────────────────────────────────────────────

func (e *Extractor) collectDateNodes(ctx context.Context, root *html.Node) ([]*dateNode, error) {
	var result []*dateNode
	var walkErr error

	domutil.Walk(root, func(n *html.Node) bool {
		select {
		case <-ctx.Done():
			walkErr = ctx.Err()
			return false
		default:
		}

		if domutil.IsSkippable(n) {
			return false
		}

		if n.Type != html.TextNode {
			return true
		}

		raw := textutil.StripHTMLEntities(n.Data)
		clean := textutil.CleanText(raw)

		if clean == "" || !textutil.HasDigit(clean) {
			return true
		}

		parent := n.Parent
		if parent == nil || parent.Type != html.ElementNode {
			return true
		}

		// Heuristic boost: elements annotated with date class/id keywords are
		// allowed to exceed the normal text-length limit.
		maxLen := e.maxTextLength
		if nodeIsDateLabelled(parent) {
			maxLen = 200
		}

		if !textutil.IsShortEnough(clean, maxLen) {
			return true
		}

		t, ok := e.engine.Match(clean)
		if !ok {
			return true
		}

		result = append(result, &dateNode{
			node:  parent,
			date:  t,
			depth: domutil.Depth(parent),
			text:  clean,
		})

		return true
	})

	return result, walkErr
}

// ── Phase 2: build clusters ───────────────────────────────────────────────────

func buildClusters(dateNodes []*dateNode, minSize int) map[*html.Node]*cluster {
	clusters := make(map[*html.Node]*cluster)
	inCluster := make(map[*html.Node]bool)

	for i := 1; i < len(dateNodes); i++ {
		curr := dateNodes[i]
		prev := dateNodes[i-1]

		if curr.depth != prev.depth {
			continue
		}

		ancestor := domutil.FindCommonAncestor(curr.node, prev.node)
		if ancestor == nil || ancestor == curr.node || ancestor == prev.node {
			continue
		}

		c, exists := clusters[ancestor]
		if !exists {
			c = &cluster{root: ancestor}
			clusters[ancestor] = c
		}

		if !inCluster[prev.node] {
			c.nodes = append(c.nodes, prev)
			inCluster[prev.node] = true
		}
		if !inCluster[curr.node] {
			c.nodes = append(c.nodes, curr)
			inCluster[curr.node] = true
		}
	}

	// Prune: keep clusters with enough nodes, OR whose root has a known
	// news-block class/id (in which case even a single date is convincing).
	for root, c := range clusters {
		threshold := minSize
		if nodeIsNewsBlock(root) {
			threshold = 1
		}
		if len(c.nodes) < threshold {
			delete(clusters, root)
		}
	}

	return clusters
}

// ── Phase 3: concurrent extraction ───────────────────────────────────────────

type extractResult struct {
	items []NewsItem
	err   error
}

func extractFromClusters(ctx context.Context, clusters map[*html.Node]*cluster) ([]NewsItem, error) {
	ch := make(chan extractResult, len(clusters))
	var wg sync.WaitGroup

	for _, c := range clusters {
		wg.Add(1)
		c := c
		go func() {
			defer wg.Done()
			select {
			case <-ctx.Done():
				ch <- extractResult{err: ctx.Err()}
				return
			default:
			}
			ch <- extractResult{items: extractItemsFromCluster(c)}
		}()
	}

	go func() {
		wg.Wait()
		close(ch)
	}()

	var all []NewsItem
	for r := range ch {
		if r.err != nil {
			return nil, r.err
		}
		all = append(all, r.items...)
	}
	return all, nil
}

func extractItemsFromCluster(c *cluster) []NewsItem {
	containerDate := make(map[*html.Node]*dateNode, len(c.nodes))

	for _, dn := range c.nodes {
		container := domutil.DirectChildOf(c.root, dn.node)
		if container == nil {
			container = c.root
		}
		if _, exists := containerDate[container]; !exists {
			containerDate[container] = dn
		}
	}

	items := make([]NewsItem, 0, len(containerDate))
	for container, dn := range containerDate {
		items = append(items, buildNewsItem(container, dn))
	}
	return items
}

// ── Item assembly ─────────────────────────────────────────────────────────────

func buildNewsItem(container *html.Node, dn *dateNode) NewsItem {
	title := extractTitle(container)
	links := collectLinks(container)
	images := collectImages(container)
	snippet := extractSnippet(container, title, dn.text)
	rawHTML := domutil.RenderNode(container)

	url := ""
	if len(links) > 0 {
		url = links[0]
	}
	imageURL := ""
	if len(images) > 0 {
		imageURL = images[0]
	}

	return NewsItem{
		ID:          generateID(title, dn.date.String(), url),
		Title:       title,
		URL:         url,
		PublishDate: dn.date,
		Snippet:     snippet,
		ImageURL:    imageURL,
		Images:      images,
		Links:       links,
		RawHTML:     rawHTML,
	}
}

// collectLinks returns de-duplicated href values of every <a> in the subtree.
func collectLinks(n *html.Node) []string {
	var links []string
	seen := make(map[string]bool)
	domutil.Walk(n, func(c *html.Node) bool {
		if c.Type == html.ElementNode && c.Data == "a" {
			if href, ok := domutil.Attr(c, "href"); ok && href != "" && !seen[href] {
				seen[href] = true
				links = append(links, href)
			}
		}
		return true
	})
	return links
}

// collectImages returns de-duplicated src values of every <img> in the subtree.
func collectImages(n *html.Node) []string {
	var images []string
	seen := make(map[string]bool)
	domutil.Walk(n, func(c *html.Node) bool {
		if c.Type == html.ElementNode && c.Data == "img" {
			if src, ok := domutil.Attr(c, "src"); ok && src != "" && !seen[src] {
				seen[src] = true
				images = append(images, src)
			}
		}
		return true
	})
	return images
}

// extractTitle selects the most representative headline from a container.
// Priority: heading/bold elements → longest <a> text → longest text node.
func extractTitle(n *html.Node) string {
	var headingText string
	domutil.Walk(n, func(c *html.Node) bool {
		if c.Type != html.ElementNode {
			return true
		}
		switch c.Data {
		case "h1", "h2", "h3", "h4", "b", "strong":
			t := strings.TrimSpace(domutil.InnerText(c))
			if len(t) > len(headingText) {
				headingText = t
			}
		}
		return true
	})
	if headingText != "" {
		return headingText
	}

	var linkText string
	domutil.Walk(n, func(c *html.Node) bool {
		if c.Type == html.ElementNode && c.Data == "a" {
			t := strings.TrimSpace(domutil.InnerText(c))
			if len(t) > len(linkText) {
				linkText = t
			}
		}
		return true
	})
	if linkText != "" {
		return linkText
	}

	return domutil.LongestText(n)
}

// extractSnippet collects meaningful text nodes not already captured as title
// or date, joining them into a supporting excerpt.
func extractSnippet(n *html.Node, title, dateText string) string {
	const minSnippetLen = 10
	var parts []string
	seen := make(map[string]bool)

	domutil.Walk(n, func(c *html.Node) bool {
		if c.Type != html.TextNode {
			return true
		}
		t := strings.TrimSpace(c.Data)
		if t == "" || t == title || t == dateText || seen[t] {
			return true
		}
		runeLen := 0
		for range t {
			runeLen++
		}
		if runeLen < minSnippetLen {
			return true
		}
		seen[t] = true
		parts = append(parts, t)
		return true
	})

	return strings.Join(parts, " ")
}

// ── Page metadata extraction ──────────────────────────────────────────────────

// extractPageTitle returns the text content of the first <title> element.
func extractPageTitle(root *html.Node) string {
	title := ""
	domutil.Walk(root, func(n *html.Node) bool {
		if title != "" {
			return false
		}
		if n.Type == html.ElementNode && n.Data == "title" {
			title = strings.TrimSpace(domutil.InnerText(n))
			return false
		}
		return true
	})
	return title
}

// extractLanguage returns the BCP-47 language tag from <html lang="…">,
// or an empty string when not found.
func extractLanguage(root *html.Node) string {
	lang := ""
	domutil.Walk(root, func(n *html.Node) bool {
		if lang != "" {
			return false
		}
		if n.Type == html.ElementNode && n.Data == "html" {
			if v, ok := domutil.Attr(n, "lang"); ok && v != "" {
				// Normalise: keep primary subtag only ("en-US" → "en").
				lang = strings.ToLower(strings.SplitN(v, "-", 2)[0])
			}
			return false // <html> is unique — no need to recurse further
		}
		return true
	})
	return lang
}

// extractLogo finds the site logo image. It first looks inside any <header>
// element for an <img> whose class/id contains "logo"; falls back to the
// first <img> inside any <header>; then to any <img class="…logo…"> on page.
func extractLogo(root *html.Node) string {
	// Pass 1: <header> → img[class*=logo]
	logo := searchLogoIn(root, true, true)
	if logo != "" {
		return logo
	}
	// Pass 2: <header> → first img
	logo = searchLogoIn(root, true, false)
	if logo != "" {
		return logo
	}
	// Pass 3: anywhere on page → img[class*=logo]
	logo = searchLogoIn(root, false, true)
	return logo
}

func searchLogoIn(root *html.Node, headerOnly, logoClass bool) string {
	result := ""
	domutil.Walk(root, func(n *html.Node) bool {
		if result != "" {
			return false
		}
		if n.Type != html.ElementNode {
			return true
		}
		if headerOnly && n.Data == "header" {
			// Search only within this header subtree.
			result = findImgIn(n, logoClass)
			return false
		}
		if !headerOnly && n.Data == "img" {
			if src, ok := domutil.Attr(n, "src"); ok && src != "" {
				if !logoClass || hasKeyword(domutil.ClassOrID(n), []string{"logo"}) {
					result = src
					return false
				}
			}
		}
		return true
	})
	return result
}

func findImgIn(n *html.Node, mustHaveLogoClass bool) string {
	result := ""
	domutil.Walk(n, func(c *html.Node) bool {
		if result != "" {
			return false
		}
		if c.Type == html.ElementNode && c.Data == "img" {
			if src, ok := domutil.Attr(c, "src"); ok && src != "" {
				if !mustHaveLogoClass || hasKeyword(domutil.ClassOrID(c), []string{"logo"}) {
					result = src
				}
			}
		}
		return true
	})
	return result
}

// ── Utility ───────────────────────────────────────────────────────────────────

func generateID(title, date, url string) string {
	sum := md5.Sum([]byte(title + "\x00" + date + "\x00" + url))
	return fmt.Sprintf("%x", sum)
}
