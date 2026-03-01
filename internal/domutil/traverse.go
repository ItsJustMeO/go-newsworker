// Package domutil provides helpers for traversing and querying
// golang.org/x/net/html node trees.
package domutil

import (
	"bytes"
	"strings"

	"golang.org/x/net/html"
)

// Walk performs a depth-first traversal of the subtree rooted at n,
// calling fn for every node. If fn returns false the subtree of that
// node is pruned (children are not visited).
func Walk(n *html.Node, fn func(*html.Node) bool) {
	if !fn(n) {
		return
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		Walk(c, fn)
	}
}

// CollectTextNodes returns all text nodes that are descendants of root.
func CollectTextNodes(root *html.Node) []*html.Node {
	var out []*html.Node
	Walk(root, func(n *html.Node) bool {
		if n.Type == html.TextNode {
			out = append(out, n)
		}
		return true
	})
	return out
}

// InnerText concatenates the text content of all descendant text nodes,
// separated by a single space.
func InnerText(n *html.Node) string {
	var parts []string
	Walk(n, func(c *html.Node) bool {
		if c.Type == html.TextNode {
			t := strings.TrimSpace(c.Data)
			if t != "" {
				parts = append(parts, t)
			}
		}
		return true
	})
	return strings.Join(parts, " ")
}

// Depth returns the number of ancestors a node has (0 for the root).
func Depth(n *html.Node) int {
	d := 0
	for p := n.Parent; p != nil; p = p.Parent {
		d++
	}
	return d
}

// FindCommonAncestor returns the lowest common ancestor of a and b,
// or nil if they have no common ancestor (e.g. different documents).
func FindCommonAncestor(a, b *html.Node) *html.Node {
	seen := make(map[*html.Node]bool)
	for p := a; p != nil; p = p.Parent {
		seen[p] = true
	}
	for p := b; p != nil; p = p.Parent {
		if seen[p] {
			return p
		}
	}
	return nil
}

// DirectChildOf returns the direct child of parent that is an ancestor
// of (or equal to) descendant. Returns nil if parent is not an ancestor
// of descendant.
func DirectChildOf(parent, descendant *html.Node) *html.Node {
	for n := descendant; n != nil; n = n.Parent {
		if n.Parent == parent {
			return n
		}
	}
	return nil
}

// Attr returns the value of the named attribute on n, and whether it
// was present.
func Attr(n *html.Node, name string) (string, bool) {
	for _, a := range n.Attr {
		if a.Key == name {
			return a.Val, true
		}
	}
	return "", false
}

// FirstLink does a depth-first search in the subtree of n and returns
// the href of the first <a> element that has a non-empty href, or "".
func FirstLink(n *html.Node) string {
	result := ""
	Walk(n, func(c *html.Node) bool {
		if result != "" {
			return false // already found, prune
		}
		if c.Type == html.ElementNode && c.Data == "a" {
			if href, ok := Attr(c, "href"); ok && href != "" {
				result = href
			}
		}
		return true
	})
	return result
}

// FirstImage returns the src of the first <img> element in the subtree,
// or "".
func FirstImage(n *html.Node) string {
	result := ""
	Walk(n, func(c *html.Node) bool {
		if result != "" {
			return false
		}
		if c.Type == html.ElementNode && c.Data == "img" {
			if src, ok := Attr(c, "src"); ok && src != "" {
				result = src
			}
		}
		return true
	})
	return result
}

// RenderNode serialises a single node (and its subtree) back to HTML.
func RenderNode(n *html.Node) string {
	var buf bytes.Buffer
	_ = html.Render(&buf, n)
	return buf.String()
}

// IsSkippable reports whether a node should never be inspected for date
// text (script, style, noscript, header, footer, nav, aside).
func IsSkippable(n *html.Node) bool {
	if n.Type != html.ElementNode {
		return false
	}
	switch n.Data {
	case "script", "style", "noscript", "header",
		"footer", "nav", "aside", "form", "button":
		return true
	}
	return false
}

// LongestText walks the subtree of n and returns the longest trimmed
// text found in any direct text node (not recursive aggregation).
func LongestText(n *html.Node) string {
	longest := ""
	Walk(n, func(c *html.Node) bool {
		if c.Type == html.TextNode {
			t := strings.TrimSpace(c.Data)
			if len(t) > len(longest) {
				longest = t
			}
		}
		return true
	})
	return longest
}

// ClassOrID returns the combined class and id attribute values of n as
// a lowercase string, making it easy to match against keyword lists.
func ClassOrID(n *html.Node) string {
	cls, _ := Attr(n, "class")
	id, _ := Attr(n, "id")
	return strings.ToLower(cls + " " + id)
}
