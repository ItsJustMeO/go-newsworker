// Package circuit implements a per-host circuit breaker used by the HTTP
// fetcher to avoid accidentally hammering failing servers.
//
// State machine
//
//	Closed ──(>= threshold failures)──▶ Open
//	Open   ──(resetTimeout elapsed)──▶  Half-Open
//	Half-Open ──(success)──────────────▶ Closed
//	Half-Open ──(failure)──────────────▶ Open
//
// All methods are safe for concurrent use.
package circuit

import (
	"fmt"
	"sync"
	"time"
)

// State represents the current state of a Breaker.
type State int

const (
	// StateClosed is normal operation: requests pass through.
	StateClosed State = iota

	// StateOpen rejects all requests without contacting the upstream.
	StateOpen

	// StateHalfOpen allows a single probe request to test recovery.
	StateHalfOpen
)

func (s State) String() string {
	switch s {
	case StateClosed:
		return "closed"
	case StateOpen:
		return "open"
	case StateHalfOpen:
		return "half-open"
	default:
		return fmt.Sprintf("unknown(%d)", int(s))
	}
}

// Config holds the tuning parameters for a Breaker or Pool.
type Config struct {
	// Threshold is the number of consecutive failures required to trip the
	// breaker from Closed to Open. Default used by DefaultConfig: 5.
	Threshold int

	// ResetTimeout is how long the breaker stays Open before allowing a
	// single probe request. Default: 30 s.
	ResetTimeout time.Duration
}

// DefaultConfig returns a Config with conservative production defaults.
func DefaultConfig() Config {
	return Config{
		Threshold:    5,
		ResetTimeout: 30 * time.Second,
	}
}

// ── Breaker ───────────────────────────────────────────────────────────────────

// Breaker is a single-host circuit breaker.
type Breaker struct {
	mu          sync.Mutex
	state       State
	failures    int
	cfg         Config
	nextAttempt time.Time // earliest time the Open→Half-Open transition occurs
}

// newBreaker creates a Breaker in the Closed state with the given config.
func newBreaker(cfg Config) *Breaker {
	return &Breaker{cfg: cfg}
}

// Allow reports whether a request should be attempted.
// It returns false when the breaker is Open and the reset timeout has not
// yet elapsed. Calling Allow transitions an Open breaker to Half-Open once
// the timeout has expired.
func (b *Breaker) Allow() bool {
	b.mu.Lock()
	defer b.mu.Unlock()

	switch b.state {
	case StateClosed:
		return true

	case StateOpen:
		if time.Now().Before(b.nextAttempt) {
			return false
		}
		// Timeout elapsed — allow a single probe.
		b.state = StateHalfOpen
		return true

	case StateHalfOpen:
		// Only one concurrent probe is allowed; subsequent callers wait.
		return false

	default:
		return true
	}
}

// RecordSuccess notifies the breaker that a request succeeded.
// Any state transitions to Closed and the failure counter is reset.
func (b *Breaker) RecordSuccess() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.failures = 0
	b.state = StateClosed
}

// RecordFailure notifies the breaker that a request failed.
// In Closed state it increments the failure counter and trips to Open once
// the threshold is reached. In Half-Open state it immediately re-opens.
func (b *Breaker) RecordFailure() {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.failures++
	if b.state == StateHalfOpen || b.failures >= b.cfg.Threshold {
		b.state = StateOpen
		b.nextAttempt = time.Now().Add(b.cfg.ResetTimeout)
	}
}

// State returns the current state (safe to call without holding the lock,
// but note the value may change immediately after the call returns).
func (b *Breaker) State() State {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.state
}

// Failures returns the current consecutive failure count.
func (b *Breaker) Failures() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.failures
}

// ── Pool ──────────────────────────────────────────────────────────────────────

// Pool manages one Breaker per host, creating breakers on demand.
// All methods are safe for concurrent use.
type Pool struct {
	mu       sync.Mutex
	breakers map[string]*Breaker
	cfg      Config
}

// NewPool returns a Pool that creates breakers using cfg.
func NewPool(cfg Config) *Pool {
	return &Pool{
		breakers: make(map[string]*Breaker),
		cfg:      cfg,
	}
}

// Get returns the Breaker for host, creating one if it does not yet exist.
// host should be the bare hostname (and optional port), e.g. "example.com:8080".
func (p *Pool) Get(host string) *Breaker {
	p.mu.Lock()
	defer p.mu.Unlock()

	if b, ok := p.breakers[host]; ok {
		return b
	}
	b := newBreaker(p.cfg)
	p.breakers[host] = b
	return b
}

// Reset removes the breaker for host, effectively resetting it to Closed.
// Useful in tests or when an operator manually clears a tripped breaker.
func (p *Pool) Reset(host string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.breakers, host)
}
