package circuit_test

import (
	"sync"
	"testing"
	"time"

	"github.com/ItsJustMeO/go-newsworker/internal/circuit"
)

func smallConfig() circuit.Config {
	return circuit.Config{
		Threshold:    3,
		ResetTimeout: 50 * time.Millisecond, // short for tests
	}
}

// ── Breaker state-machine tests ───────────────────────────────────────────────

func TestBreaker_InitialStateClosed(t *testing.T) {
	b := circuit.NewPool(smallConfig()).Get("host")
	if b.State() != circuit.StateClosed {
		t.Errorf("initial state = %v, want closed", b.State())
	}
	if !b.Allow() {
		t.Error("Allow() should return true in closed state")
	}
}

func TestBreaker_OpensAfterThreshold(t *testing.T) {
	b := circuit.NewPool(smallConfig()).Get("host")

	for i := 0; i < 3; i++ {
		b.RecordFailure()
	}

	if b.State() != circuit.StateOpen {
		t.Errorf("state after %d failures = %v, want open", 3, b.State())
	}
	if b.Allow() {
		t.Error("Allow() should return false when open")
	}
}

func TestBreaker_OpenToHalfOpenAfterTimeout(t *testing.T) {
	cfg := circuit.Config{Threshold: 1, ResetTimeout: 30 * time.Millisecond}
	b := circuit.NewPool(cfg).Get("host")

	b.RecordFailure()
	if b.State() != circuit.StateOpen {
		t.Fatal("expected open state")
	}

	time.Sleep(50 * time.Millisecond)

	if !b.Allow() {
		t.Error("Allow() should return true in half-open state after timeout")
	}
	if b.State() != circuit.StateHalfOpen {
		t.Errorf("state after timeout = %v, want half-open", b.State())
	}
}

func TestBreaker_HalfOpenToClosedOnSuccess(t *testing.T) {
	cfg := circuit.Config{Threshold: 1, ResetTimeout: 20 * time.Millisecond}
	b := circuit.NewPool(cfg).Get("host")

	b.RecordFailure()
	time.Sleep(30 * time.Millisecond)
	b.Allow() // transition to half-open

	b.RecordSuccess()

	if b.State() != circuit.StateClosed {
		t.Errorf("state after success = %v, want closed", b.State())
	}
	if b.Failures() != 0 {
		t.Errorf("failure count after success = %d, want 0", b.Failures())
	}
}

func TestBreaker_HalfOpenReopensOnFailure(t *testing.T) {
	cfg := circuit.Config{Threshold: 1, ResetTimeout: 20 * time.Millisecond}
	b := circuit.NewPool(cfg).Get("host")

	b.RecordFailure()
	time.Sleep(30 * time.Millisecond)
	b.Allow() // half-open

	b.RecordFailure() // probe failed

	if b.State() != circuit.StateOpen {
		t.Errorf("state after half-open failure = %v, want open", b.State())
	}
}

func TestBreaker_ClosedAfterSuccess_FailureCountReset(t *testing.T) {
	b := circuit.NewPool(smallConfig()).Get("host")

	// Two failures — below threshold.
	b.RecordFailure()
	b.RecordFailure()
	if b.State() != circuit.StateClosed {
		t.Fatal("should still be closed below threshold")
	}

	// One success resets the counter.
	b.RecordSuccess()
	if b.Failures() != 0 {
		t.Errorf("failure count after success = %d, want 0", b.Failures())
	}

	// Needs full threshold again to open.
	for i := 0; i < 3; i++ {
		b.RecordFailure()
	}
	if b.State() != circuit.StateOpen {
		t.Error("expected open state after threshold failures post-reset")
	}
}

// ── Pool tests ────────────────────────────────────────────────────────────────

func TestPool_IsolatesHosts(t *testing.T) {
	pool := circuit.NewPool(smallConfig())

	bA := pool.Get("host-a")
	bB := pool.Get("host-b")

	for i := 0; i < 3; i++ {
		bA.RecordFailure()
	}

	if bA.State() != circuit.StateOpen {
		t.Error("host-a should be open")
	}
	if bB.State() != circuit.StateClosed {
		t.Error("host-b should still be closed (failure isolation failed)")
	}
}

func TestPool_GetReturnsSameInstance(t *testing.T) {
	pool := circuit.NewPool(smallConfig())
	b1 := pool.Get("host")
	b2 := pool.Get("host")
	if b1 != b2 {
		t.Error("Get() should return the same Breaker for the same host")
	}
}

func TestPool_Reset(t *testing.T) {
	pool := circuit.NewPool(smallConfig())
	b := pool.Get("host")

	for i := 0; i < 3; i++ {
		b.RecordFailure()
	}
	if b.State() != circuit.StateOpen {
		t.Fatal("expected open before reset")
	}

	pool.Reset("host")

	fresh := pool.Get("host")
	if fresh.State() != circuit.StateClosed {
		t.Errorf("state after Reset = %v, want closed", fresh.State())
	}
}

// ── Concurrency safety ────────────────────────────────────────────────────────

func TestBreaker_ConcurrentAccess(t *testing.T) {
	b := circuit.NewPool(smallConfig()).Get("host")
	var wg sync.WaitGroup

	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if i%3 == 0 {
				b.RecordFailure()
			} else {
				b.RecordSuccess()
			}
			b.Allow()
			b.State()
		}(i)
	}
	wg.Wait()
	// No assertion — the test just must not race or panic (run with -race).
}
