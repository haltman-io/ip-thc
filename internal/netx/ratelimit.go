package netx

import (
	"context"
	"time"
)

// RateLimiter is a conservative token-based limiter for CLI stability.
// It paces *requests*, not responses, and is shared across workers.
type RateLimiter struct {
	ticker *time.Ticker
	ch     chan struct{}
	stop   chan struct{}
}

func NewRateLimiter(rps float64) *RateLimiter {
	if rps <= 0 {
		rps = 1
	}

	interval := time.Duration(float64(time.Second) / rps)
	if interval < time.Millisecond {
		interval = time.Millisecond
	}

	rl := &RateLimiter{
		ticker: time.NewTicker(interval),
		ch:     make(chan struct{}, 1),
		stop:   make(chan struct{}),
	}

	// Allow the first request immediately.
	rl.ch <- struct{}{}

	go func() {
		for {
			select {
			case <-rl.ticker.C:
				select {
				case rl.ch <- struct{}{}:
				default:
				}
			case <-rl.stop:
				return
			}
		}
	}()

	return rl
}

func (r *RateLimiter) Wait(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-r.ch:
		return nil
	}
}

func (r *RateLimiter) Stop() {
	select {
	case <-r.stop:
	default:
		close(r.stop)
	}
	if r.ticker != nil {
		r.ticker.Stop()
	}
}
