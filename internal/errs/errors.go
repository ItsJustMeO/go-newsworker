// Package errs defines the canonical error types and sentinel values used
// across go-newsworker. Callers should use errors.Is / errors.As for
// type-safe error inspection.
package errs

import (
	"errors"
	"fmt"
	"net/http"
)

// ── Sentinel errors ───────────────────────────────────────────────────────────

var (
	// ErrNoItems is returned when the extractor finds no news blocks on the
	// page; it is not fatal — the page simply may not contain a news list.
	ErrNoItems = errors.New("no news items found on page")

	// ErrNoFeeds is returned when the finder discovers no RSS/Atom feeds.
	ErrNoFeeds = errors.New("no feed URLs discovered on page")

	// ErrCircuitOpen is returned when a per-host circuit breaker is in the
	// Open state and the request was rejected without contacting the server.
	ErrCircuitOpen = errors.New("circuit breaker open — too many recent failures for this host")

	// ErrRateLimited wraps FetchError when the server returns HTTP 429.
	// Callers can check: errors.Is(err, errs.ErrRateLimited).
	ErrRateLimited = errors.New("server returned HTTP 429 Too Many Requests")

	// ErrBodyTooLarge is returned when the response body exceeds the
	// configured MaxResponseBytes limit.
	ErrBodyTooLarge = errors.New("response body exceeded configured size limit")
)

// ── Typed errors ──────────────────────────────────────────────────────────────

// FetchError is returned by the HTTP layer when the server responds with a
// non-2xx status code. It wraps the appropriate sentinel (ErrRateLimited for
// 429) so that errors.Is works naturally.
type FetchError struct {
	URL        string
	StatusCode int
}

func (e *FetchError) Error() string {
	return fmt.Sprintf("HTTP %d fetching %s", e.StatusCode, e.URL)
}

// Unwrap makes ErrRateLimited visible through errors.Is / errors.As when
// the status is 429.
func (e *FetchError) Unwrap() error {
	if e.StatusCode == http.StatusTooManyRequests {
		return ErrRateLimited
	}
	return nil
}

// ParseError is returned when no date pattern matches the input string.
type ParseError struct {
	Input string
}

func (e *ParseError) Error() string {
	return fmt.Sprintf("no date pattern matched %q", e.Input)
}

// ExtractionError wraps a lower-level error that occurred during HTML
// parsing or DOM traversal.
type ExtractionError struct {
	Stage string // "parse", "traverse", "cluster", "assemble"
	Err   error
}

func (e *ExtractionError) Error() string {
	return fmt.Sprintf("extraction failed at stage %q: %v", e.Stage, e.Err)
}

func (e *ExtractionError) Unwrap() error { return e.Err }
