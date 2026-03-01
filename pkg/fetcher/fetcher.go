// Package fetcher provides a thin, retry-aware HTTP client that fetches a
// URL and returns a parsed *html.Node ready for the extractor.
//
// Design goals
//   - Single dependency: only stdlib + golang.org/x/net/html + internal packages.
//   - Configurable via functional Option values; safe defaults out of the box.
//   - Exponential back-off retry on transient errors and 5xx / 429 responses.
//   - Per-host circuit breaker prevents accidental DDoS of failing servers.
//   - context.Context respected at every I/O boundary.
//   - Detects page language from <html lang="…"> or Content-Language header.
package fetcher

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/net/html"

	"github.com/ItsJustMeO/go-newsworker/internal/circuit"
	"github.com/ItsJustMeO/go-newsworker/internal/errs"
)

// ── Result & configuration types ─────────────────────────────────────────────

// Result is returned by FetchHTML on success.
type Result struct {
	// Document is the root node produced by html.Parse.
	Document *html.Node

	// FinalURL is the URL after all redirects.
	FinalURL string

	// Language is the BCP-47 tag detected from <html lang="…"> or the
	// Content-Language response header. Defaults to "en" when absent.
	Language string

	// StatusCode is the HTTP status of the final response.
	StatusCode int
}

// Config holds the runtime parameters for a Fetcher instance.
type Config struct {
	// Timeout is the end-to-end deadline for a single fetch attempt
	// (before retries). Default: 30 s.
	Timeout time.Duration

	// MaxRetries is the maximum number of additional attempts after the
	// initial failure. Default: 3.
	MaxRetries int

	// RetryBackoff is the base duration for exponential back-off between
	// retries (multiplied by 2ⁿ). Default: 1 s.
	RetryBackoff time.Duration

	// MaxResponseBytes caps the number of bytes read from the response
	// body. Default: 10 MiB.
	MaxResponseBytes int64

	// UserAgent is sent in the User-Agent header.
	UserAgent string

	// CircuitBreaker configures the per-host circuit breaker.
	// Use circuit.DefaultConfig() for sane defaults.
	CircuitBreaker circuit.Config
}

// defaultConfig returns a Config with safe production defaults.
func defaultConfig() Config {
	return Config{
		Timeout:          30 * time.Second,
		MaxRetries:       3,
		RetryBackoff:     time.Second,
		MaxResponseBytes: 10 << 20, // 10 MiB
		UserAgent:        "go-newsworker/1 (+https://github.com/ItsJustMeO/go-newsworker)",
		CircuitBreaker:   circuit.DefaultConfig(),
	}
}

// Option is a functional option for Fetcher construction.
type Option func(*Config)

// WithTimeout sets the per-attempt HTTP timeout.
func WithTimeout(d time.Duration) Option {
	return func(c *Config) { c.Timeout = d }
}

// WithMaxRetries sets the maximum retry count.
func WithMaxRetries(n int) Option {
	return func(c *Config) { c.MaxRetries = n }
}

// WithUserAgent overrides the User-Agent header.
func WithUserAgent(ua string) Option {
	return func(c *Config) { c.UserAgent = ua }
}

// WithMaxResponseBytes sets the body size limit.
func WithMaxResponseBytes(n int64) Option {
	return func(c *Config) { c.MaxResponseBytes = n }
}

// WithCircuitBreaker overrides the circuit-breaker configuration.
func WithCircuitBreaker(cfg circuit.Config) Option {
	return func(c *Config) { c.CircuitBreaker = cfg }
}

// ── Fetcher ───────────────────────────────────────────────────────────────────

// Fetcher performs HTTP GETs with retry logic and a per-host circuit breaker.
type Fetcher struct {
	cfg      Config
	client   *http.Client
	breakers *circuit.Pool
}

// New constructs a Fetcher with the supplied options applied on top of the
// defaults. The internal http.Client and circuit-breaker pool are created once
// and reused for all requests (connection pooling / state sharing).
func New(opts ...Option) *Fetcher {
	cfg := defaultConfig()
	for _, o := range opts {
		o(&cfg)
	}
	return &Fetcher{
		cfg:      cfg,
		client:   &http.Client{Timeout: cfg.Timeout},
		breakers: circuit.NewPool(cfg.CircuitBreaker),
	}
}

// FetchHTML retrieves rawURL, parses the response body as HTML, and extracts
// language metadata. It retries on transient failures using exponential
// back-off. The per-host circuit breaker is updated on every attempt and
// will reject further calls once the failure threshold is reached, preventing
// accidental server hammering.
//
// ctx cancellation is respected between retry attempts and during I/O.
func (f *Fetcher) FetchHTML(ctx context.Context, rawURL string) (*Result, error) {
	host := hostOf(rawURL)
	breaker := f.breakers.Get(host)

	var lastErr error

	for attempt := 0; attempt <= f.cfg.MaxRetries; attempt++ {
		if attempt > 0 {
			backoff := f.cfg.RetryBackoff * (1 << (attempt - 1)) // 1s, 2s, 4s …
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff):
			}
		}

		// Circuit-breaker gate — re-checked on every attempt so that a breaker
		// tripped during a retry loop is immediately honoured.
		if !breaker.Allow() {
			return nil, fmt.Errorf("fetcher: %s: %w", rawURL, errs.ErrCircuitOpen)
		}

		result, err := f.fetchOnce(ctx, rawURL)
		if err == nil {
			breaker.RecordSuccess()
			return result, nil
		}

		lastErr = err

		statusCode := httpStatusOf(err)
		isTransient := statusCode == 0 || statusCode == 429 || statusCode >= 500

		if isTransient {
			breaker.RecordFailure()
		}

		// Do not retry definitive client errors (4xx except 429 which may back off).
		if statusCode >= 400 && statusCode < 500 && statusCode != 429 {
			break
		}
	}

	return nil, fmt.Errorf("fetcher: %s after %d attempt(s): %w",
		rawURL, f.cfg.MaxRetries+1, lastErr)
}

// fetchOnce performs a single HTTP GET without any retry or circuit-breaker
// logic.
func (f *Fetcher) fetchOnce(ctx context.Context, rawURL string) (*Result, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", f.cfg.UserAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "en,*;q=0.5")

	resp, err := f.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return nil, &errs.FetchError{URL: rawURL, StatusCode: resp.StatusCode}
	}

	lang := langFromHeader(resp.Header.Get("Content-Language"))

	body := io.LimitReader(resp.Body, f.cfg.MaxResponseBytes)
	doc, err := html.Parse(body)
	if err != nil {
		return nil, fmt.Errorf("fetcher: html.Parse %s: %w", rawURL, err)
	}

	if docLang := langFromDocument(doc); docLang != "" {
		lang = docLang
	}
	if lang == "" {
		lang = "en"
	}

	return &Result{
		Document:   doc,
		FinalURL:   resp.Request.URL.String(),
		Language:   lang,
		StatusCode: resp.StatusCode,
	}, nil
}

// ── Helpers ───────────────────────────────────────────────────────────────────

// hostOf extracts the hostname (and port) from rawURL. Used as the
// circuit-breaker pool key so one breaker covers all paths on the same host.
func hostOf(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" {
		return rawURL
	}
	return u.Host
}

// httpStatusOf returns the HTTP status embedded in a *errs.FetchError, or 0
// for non-HTTP errors (e.g. network timeouts).
func httpStatusOf(err error) int {
	if fe, ok := err.(*errs.FetchError); ok {
		return fe.StatusCode
	}
	return 0
}

// langFromHeader extracts the primary language tag from a Content-Language
// header value (e.g. "en-US, fr" → "en").
func langFromHeader(v string) string {
	if v == "" {
		return ""
	}
	primary := strings.SplitN(strings.TrimSpace(strings.SplitN(v, ",", 2)[0]), "-", 2)[0]
	return strings.ToLower(primary)
}

// langFromDocument walks the document to find <html lang="…">.
func langFromDocument(doc *html.Node) string {
	var lang string
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if lang != "" {
			return
		}
		if n.Type == html.ElementNode && n.Data == "html" {
			for _, a := range n.Attr {
				if a.Key == "lang" && a.Val != "" {
					lang = strings.ToLower(strings.SplitN(a.Val, "-", 2)[0])
					return
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	return lang
}
