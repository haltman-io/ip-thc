package netx

import (
	"context"
	"testing"
	"time"
)

func TestRateLimiterFirstWaitImmediate(t *testing.T) {
	rl := NewRateLimiter(5)
	defer rl.Stop()

	done := make(chan struct{})
	go func() {
		if err := rl.Wait(context.Background()); err != nil {
			t.Errorf("Wait returned error: %v", err)
		}
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("first Wait should be immediate (burst token available)")
	}
}

func TestRateLimiterContextCancel(t *testing.T) {
	// Extremely low RPS so the second Wait blocks; cancel must unblock it.
	rl := NewRateLimiter(0.0001)
	defer rl.Stop()

	// Consume the initial burst token.
	if err := rl.Wait(context.Background()); err != nil {
		t.Fatalf("first Wait returned error: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	if err := rl.Wait(ctx); err == nil {
		t.Fatal("expected context deadline error from Wait")
	}
}

func TestRateLimiterPacing(t *testing.T) {
	// rps=10, burst=10: drain the burst, then the next waits must be paced
	// at ~100ms each.
	rl := NewRateLimiter(10)
	defer rl.Stop()

	for i := 0; i < 10; i++ {
		if err := rl.Wait(context.Background()); err != nil {
			t.Fatalf("Wait returned error: %v", err)
		}
	}

	start := time.Now()
	for i := 0; i < 5; i++ {
		if err := rl.Wait(context.Background()); err != nil {
			t.Fatalf("Wait returned error: %v", err)
		}
	}
	elapsed := time.Since(start)
	// 5 post-burst tokens at 10/s => ~500ms; generous lower bound.
	if elapsed < 400*time.Millisecond {
		t.Fatalf("pacing too fast: %v for 5 waits at 10/s", elapsed)
	}
}

func TestRateLimiterZeroRPSDefaultsToOne(t *testing.T) {
	rl := NewRateLimiter(0)
	defer rl.Stop()

	done := make(chan struct{})
	go func() {
		_ = rl.Wait(context.Background())
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(1500 * time.Millisecond):
		t.Fatal("rps<=0 should default to 1/s, first token should be immediate")
	}
}
