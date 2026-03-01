// Package urlutil provides URL resolution and sanitisation helpers used
// throughout go-newsworker when assembling absolute links from HTML content.
package urlutil

import (
	"net/url"
	"strings"
)

// analyticsParams is the set of well-known tracking / session query-string
// keys that carry no informational value in a news link. Matched
// case-insensitively against the key portion of each query parameter.
var analyticsParams = map[string]bool{
	"utm_source":   true,
	"utm_medium":   true,
	"utm_campaign": true,
	"utm_term":     true,
	"utm_content":  true,
	"utm_id":       true,
	"fbclid":       true,
	"gclid":        true,
	"msclkid":      true,
	"yclid":        true,
	"_ga":          true,
	"_gl":          true,
	"mc_cid":       true,
	"mc_eid":       true,
	"phpsessid":    true,
	"jsessionid":   true,
	"sessionid":    true,
	"ref":          true,
	"referrer":     true,
	"from":         true,
}

// Resolve converts ref into an absolute URL relative to base.
// It mirrors Python's urljoin behaviour:
//   - Absolute refs are returned unchanged (after cleaning).
//   - Protocol-relative refs (// …) inherit the base scheme.
//   - Root-relative refs (/ …) inherit the base origin.
//   - Relative refs are resolved against the base path.
//
// Returns an empty string when either base or ref cannot be parsed.
func Resolve(base, ref string) string {
	if ref == "" {
		return ""
	}

	// Already absolute — clean and return.
	if strings.HasPrefix(ref, "http://") || strings.HasPrefix(ref, "https://") {
		return Clean(ref)
	}

	baseURL, err := url.Parse(base)
	if err != nil || baseURL.Host == "" {
		return ref
	}

	// Protocol-relative.
	if strings.HasPrefix(ref, "//") {
		return Clean(baseURL.Scheme + ":" + ref)
	}

	refURL, err := url.Parse(ref)
	if err != nil {
		return ref
	}

	resolved := baseURL.ResolveReference(refURL)
	return Clean(resolved.String())
}

// Clean removes well-known analytics / session tracking parameters from u
// and returns the sanitised URL string. Fragments (#…) are stripped because
// they are client-side only and vary between users.
//
// Returns the original string unchanged when u is not a valid HTTP/HTTPS URL.
func Clean(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return rawURL
	}

	// Strip fragment — fragments do not affect server-side content.
	u.Fragment = ""

	// Remove jsessionid embedded in path segments, preserving any trailing path.
	const jk = ";jsessionid="
	if idx := strings.Index(u.Path, jk); idx != -1 {
		after := u.Path[idx+len(jk):]
		if endIdx := strings.IndexAny(after, "/;"); endIdx == -1 {
			u.Path = u.Path[:idx]
		} else {
			u.Path = u.Path[:idx] + after[endIdx:]
		}
	}

	q := u.Query()
	CleanQuery(q)
	u.RawQuery = q.Encode()

	return u.String()
}

// CleanQuery removes analytics and session-tracking keys from the supplied
// url.Values map in-place. Key comparison is case-insensitive.
func CleanQuery(q url.Values) {
	for k := range q {
		if analyticsParams[strings.ToLower(k)] {
			delete(q, k)
		}
	}
}

// IsHTTP returns true when rawURL is an absolute HTTP or HTTPS URL.
func IsHTTP(rawURL string) bool {
	return strings.HasPrefix(rawURL, "http://") ||
		strings.HasPrefix(rawURL, "https://")
}

// Origin returns scheme + "://" + host (+ optional :port) for rawURL,
// or an empty string on parse failure.
func Origin(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host
}
