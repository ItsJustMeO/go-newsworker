package urlutil_test

import (
	"testing"

	"github.com/ItsJustMeO/go-newsworker/internal/urlutil"
)

func TestResolve(t *testing.T) {
	const base = "https://example.com/news/2024/"

	tests := []struct {
		name string
		base string
		ref  string
		want string
	}{
		// Already-absolute refs are returned as-is (after cleaning).
		{"absolute-https", base, "https://other.com/page", "https://other.com/page"},
		{"absolute-http", base, "http://other.com/page", "http://other.com/page"},

		// Protocol-relative.
		{"protocol-relative", base, "//cdn.example.com/img.png", "https://cdn.example.com/img.png"},

		// Root-relative.
		{"root-relative", base, "/article/42", "https://example.com/article/42"},

		// Relative path.
		{"relative-path", base, "article.html", "https://example.com/news/2024/article.html"},
		{"relative-parent", base, "../article.html", "https://example.com/news/article.html"},

		// Empty ref.
		{"empty-ref", base, "", ""},

		// Bad base — return ref unchanged.
		{"bad-base", "not-a-url", "/path", "/path"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := urlutil.Resolve(tc.base, tc.ref)
			if got != tc.want {
				t.Errorf("Resolve(%q, %q) = %q, want %q", tc.base, tc.ref, got, tc.want)
			}
		})
	}
}

func TestClean(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "strip-utm-params",
			input: "https://example.com/article?utm_source=twitter&utm_campaign=foo&id=42",
			want:  "https://example.com/article?id=42",
		},
		{
			name:  "strip-fbclid",
			input: "https://example.com/page?fbclid=AbCdEfG&page=1",
			want:  "https://example.com/page?page=1",
		},
		{
			name:  "strip-gclid",
			input: "https://example.com/?gclid=Cj0&source=organic",
			want:  "https://example.com/?source=organic",
		},
		{
			name:  "strip-jsessionid-path",
			input: "https://example.com/path;jsessionid=ABC123/resource",
			want:  "https://example.com/path/resource",
		},
		{
			name:  "strip-fragment",
			input: "https://example.com/page#section-3",
			want:  "https://example.com/page",
		},
		{
			name:  "no-tracking-params-unchanged",
			input: "https://example.com/article?id=42&page=2",
			want:  "https://example.com/article?id=42&page=2",
		},
		{
			name:  "non-http-unchanged",
			input: "ftp://files.example.com/doc.pdf",
			want:  "ftp://files.example.com/doc.pdf",
		},
		{
			name:  "malformed-unchanged",
			input: "not a url",
			want:  "not a url",
		},
		{
			name:  "all-tracking-empty-query",
			input: "https://example.com/?utm_source=x&utm_medium=y",
			want:  "https://example.com/",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := urlutil.Clean(tc.input)
			if got != tc.want {
				t.Errorf("Clean(%q)\n got  %q\n want %q", tc.input, got, tc.want)
			}
		})
	}
}

func TestIsHTTP(t *testing.T) {
	if !urlutil.IsHTTP("https://example.com") {
		t.Error("expected true for https://")
	}
	if !urlutil.IsHTTP("http://example.com") {
		t.Error("expected true for http://")
	}
	if urlutil.IsHTTP("ftp://example.com") {
		t.Error("expected false for ftp://")
	}
	if urlutil.IsHTTP("") {
		t.Error("expected false for empty string")
	}
}

func TestOrigin(t *testing.T) {
	got := urlutil.Origin("https://example.com:8080/path?q=1")
	if got != "https://example.com:8080" {
		t.Errorf("Origin() = %q, want %q", got, "https://example.com:8080")
	}
	if urlutil.Origin("not-a-url") != "" {
		t.Error("expected empty string for non-URL")
	}
}
