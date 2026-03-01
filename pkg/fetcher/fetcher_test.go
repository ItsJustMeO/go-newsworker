package fetcher_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ItsJustMeO/go-newsworker/internal/circuit"
	"github.com/ItsJustMeO/go-newsworker/internal/errs"
	"github.com/ItsJustMeO/go-newsworker/pkg/fetcher"
)

// ── Helper servers ────────────────────────────────────────────────────────────

// serve returns a test server that always responds with the given status and
// body. The caller must call Close() on the returned server.
func serve(status int, body string) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
}

const simpleHTML = `<!DOCTYPE html>
<html lang="fr"><head><title>Bonjour</title></head>
<body><p>Contenu de la page.</p></body></html>`

// ── Tests ─────────────────────────────────────────────────────────────────────

func TestFetcher_SuccessfulFetch(t *testing.T) {
	srv := serve(http.StatusOK, simpleHTML)
	defer srv.Close()

	f := fetcher.New(fetcher.WithTimeout(5 * time.Second))
	result, err := f.FetchHTML(context.Background(), srv.URL)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Document == nil {
		t.Error("Document is nil")
	}
	if result.StatusCode != http.StatusOK {
		t.Errorf("StatusCode = %d, want 200", result.StatusCode)
	}
	// Language should be detected from <html lang="fr">.
	if result.Language != "fr" {
		t.Errorf("Language = %q, want \"fr\"", result.Language)
	}
}

func TestFetcher_404_NoRetry(t *testing.T) {
	callCount := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount++
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	f := fetcher.New(
		fetcher.WithTimeout(5*time.Second),
		fetcher.WithMaxRetries(3),
	)
	_, err := f.FetchHTML(context.Background(), srv.URL)
	if err == nil {
		t.Fatal("expected error for 404, got nil")
	}

	var fe *errs.FetchError
	if !errors.As(err, &fe) {
		t.Errorf("expected *errs.FetchError, got %T: %v", err, err)
	}

	// 404 must not be retried — only 1 attempt expected.
	if callCount != 1 {
		t.Errorf("server called %d times; 404 should not be retried", callCount)
	}
}

func TestFetcher_500_Retries(t *testing.T) {
	callCount := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount++
		if callCount < 3 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`<html><head></head><body></body></html>`))
	}))
	defer srv.Close()

	f := fetcher.New(
		fetcher.WithTimeout(5*time.Second),
		fetcher.WithMaxRetries(3),
		// Zero backoff so the test runs fast.
		fetcher.WithCircuitBreaker(circuit.Config{Threshold: 10, ResetTimeout: time.Minute}),
	)
	result, err := f.FetchHTML(context.Background(), srv.URL)
	if err != nil {
		t.Fatalf("expected success after retries, got: %v", err)
	}
	if result.StatusCode != http.StatusOK {
		t.Errorf("final StatusCode = %d, want 200", result.StatusCode)
	}
	if callCount != 3 {
		t.Errorf("server called %d times, want 3 (2 failures + 1 success)", callCount)
	}
}

func TestFetcher_RateLimited(t *testing.T) {
	srv := serve(http.StatusTooManyRequests, "slow down")
	defer srv.Close()

	f := fetcher.New(
		fetcher.WithTimeout(2*time.Second),
		fetcher.WithMaxRetries(0), // single attempt for speed
	)
	_, err := f.FetchHTML(context.Background(), srv.URL)
	if err == nil {
		t.Fatal("expected error for 429")
	}
	if !errors.Is(err, errs.ErrRateLimited) {
		t.Errorf("errors.Is(err, ErrRateLimited) = false, got: %v", err)
	}
}

func TestFetcher_CircuitBreaker_Opens(t *testing.T) {
	callCount := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount++
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	// Threshold of 2: breaker opens after 2 consecutive failures.
	f := fetcher.New(
		fetcher.WithTimeout(2*time.Second),
		fetcher.WithMaxRetries(0), // one attempt each call so we control count
		fetcher.WithCircuitBreaker(circuit.Config{
			Threshold:    2,
			ResetTimeout: time.Minute,
		}),
	)

	// First two calls should reach the server and fail.
	for i := 0; i < 2; i++ {
		_, _ = f.FetchHTML(context.Background(), srv.URL)
	}

	if callCount != 2 {
		t.Fatalf("expected 2 server calls before breaker opens, got %d", callCount)
	}

	// Third call must be rejected by the circuit breaker without hitting server.
	_, err := f.FetchHTML(context.Background(), srv.URL)
	if !errors.Is(err, errs.ErrCircuitOpen) {
		t.Errorf("expected ErrCircuitOpen after breaker trips, got: %v", err)
	}
	if callCount != 2 {
		t.Errorf("server was called again after breaker opened (callCount=%d)", callCount)
	}
}

func TestFetcher_ContextCancelled(t *testing.T) {
	// Server that responds slowly.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	f := fetcher.New(fetcher.WithTimeout(5 * time.Second))
	_, err := f.FetchHTML(ctx, srv.URL)
	if err == nil {
		t.Error("expected error when context is cancelled")
	}
}

func TestFetcher_LanguageFallback(t *testing.T) {
	// Page with no <html lang> — should fall back to Content-Language header.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Language", "de-DE")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`<html><head></head><body></body></html>`))
	}))
	defer srv.Close()

	f := fetcher.New(fetcher.WithTimeout(5 * time.Second))
	result, err := f.FetchHTML(context.Background(), srv.URL)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Language != "de" {
		t.Errorf("Language = %q, want \"de\"", result.Language)
	}
}
