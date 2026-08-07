package netx

import (
	"context"
	"math"

	"golang.org/x/time/rate"
)

// RateLimiter is a token-bucket limiter built on golang.org/x/time/rate.
// It paces *requests*, not responses, and is shared across workers. A burst
// equal to the configured RPS lets a fresh run start immediately while the
// steady-state rate stays exact — unlike a fixed ticker, sub-second RPS and
// high RPS both work without a 1ms floor.
type RateLimiter struct {
	limiter *rate.Limiter
}

func NewRateLimiter(rps float64) *RateLimiter {
	if rps <= 0 {
		rps = 1
	}
	burst := int(math.Ceil(rps))
	if burst < 1 {
		burst = 1
	}
	return &RateLimiter{
		limiter: rate.NewLimiter(rate.Limit(rps), burst),
	}
}

// Wait blocks until a token is available or ctx is done.
func (r *RateLimiter) Wait(ctx context.Context) error {
	return r.limiter.Wait(ctx)
}

// Stop is a no-op: the limiter spawns no goroutines, so there is nothing to
// tear down. Kept for API symmetry with the previous ticker implementation.
func (r *RateLimiter) Stop() {}
