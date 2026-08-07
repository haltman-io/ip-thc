package netx

import (
	"bytes"
	"context"
	"crypto/x509"
	"errors"
	"io"
	"math/rand/v2"
	"net/http"
	"strconv"
	"time"
)

// RetryPolicy configures RetryRoundTripper.
type RetryPolicy struct {
	// MaxRetries is the number of retries after the initial attempt (0 = no retries).
	MaxRetries int
	// MinBackoff is the base delay before the first retry (doubles per attempt).
	MinBackoff time.Duration
	// MaxBackoff caps the delay for any single retry.
	MaxBackoff time.Duration
	// OnRetry is invoked before each retry (attempt is 1-based). May be nil.
	OnRetry func(attempt int, req *http.Request, err error, backoff time.Duration)
}

// RetryRoundTripper retries transient network errors and server-side status
// codes (408, 429, 5xx) with exponential backoff + jitter, honoring the
// Retry-After response header. It never retries on client cancellation.
type RetryRoundTripper struct {
	base   http.RoundTripper
	policy RetryPolicy
}

func NewRetryRoundTripper(base http.RoundTripper, p RetryPolicy) *RetryRoundTripper {
	if p.MaxRetries < 0 {
		p.MaxRetries = 0
	}
	if p.MinBackoff <= 0 {
		p.MinBackoff = 500 * time.Millisecond
	}
	if p.MaxBackoff <= 0 {
		p.MaxBackoff = 15 * time.Second
	}
	return &RetryRoundTripper{base: base, policy: p}
}

func (r *RetryRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	getBody, err := r.captureBody(req)
	if err != nil {
		return nil, err
	}

	var (
		resp *http.Response
		err2 error
	)
	for attempt := 0; ; attempt++ {
		if attempt > 0 {
			if err := r.replay(req, getBody); err != nil {
				return nil, err
			}
		}

		resp, err2 = r.base.RoundTrip(req)
		if err2 == nil && !retryableStatus(resp.StatusCode) {
			return resp, nil
		}
		if err2 != nil && !retryableErr(err2) {
			return resp, err2
		}
		if attempt >= r.policy.MaxRetries {
			return resp, err2
		}

		// Drain the failed response so the connection can be reused.
		if resp != nil {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<10))
			_ = resp.Body.Close()
		}

		backoff := r.backoff(attempt, retryAfter(resp))
		if r.policy.OnRetry != nil {
			r.policy.OnRetry(attempt+1, req, err2, backoff)
		}

		select {
		case <-req.Context().Done():
			if err2 != nil {
				return nil, err2
			}
			return resp, nil
		case <-time.After(backoff):
		}
	}
}

// captureBody returns a function that re-creates the request body for a fresh
// attempt. http.Request.GetBody already provides this for bytes-based bodies;
// the fallback reads the body once and swaps it for a replayable reader.
func (r *RetryRoundTripper) captureBody(req *http.Request) (func() (io.ReadCloser, error), error) {
	if req.Body == nil || req.Body == http.NoBody {
		return func() (io.ReadCloser, error) { return http.NoBody, nil }, nil
	}
	if req.GetBody != nil {
		return req.GetBody, nil
	}
	b, err := io.ReadAll(req.Body)
	if err != nil {
		return nil, err
	}
	_ = req.Body.Close()
	req.Body = io.NopCloser(bytes.NewReader(b))
	req.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(b)), nil }
	return req.GetBody, nil
}

func (r *RetryRoundTripper) replay(req *http.Request, getBody func() (io.ReadCloser, error)) error {
	if getBody == nil {
		return nil
	}
	b, err := getBody()
	if err != nil {
		return err
	}
	req.Body = b
	return nil
}

func (r *RetryRoundTripper) backoff(attempt int, retryAfter time.Duration) time.Duration {
	shift := attempt
	if shift > 16 {
		shift = 16
	}
	d := time.Duration(1<<shift) * r.policy.MinBackoff
	if d > r.policy.MaxBackoff {
		d = r.policy.MaxBackoff
	}
	if retryAfter > d {
		d = retryAfter
	}
	if d > r.policy.MaxBackoff {
		d = r.policy.MaxBackoff
	}
	// ±20% jitter to avoid thundering-herd retry storms.
	if j := d / 5; j > 0 {
		offset := rand.Int64N(2*int64(j)+1) - int64(j)
		d += time.Duration(offset)
	}
	if d < time.Millisecond {
		d = time.Millisecond
	}
	return d
}

func retryableStatus(code int) bool {
	switch code {
	case http.StatusRequestTimeout, http.StatusTooManyRequests,
		http.StatusInternalServerError, http.StatusBadGateway,
		http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	default:
		return false
	}
}

// retryableErr reports whether a transport-level failure is worth retrying.
// Context cancellation is a deliberate stop and must not be retried; an x509
// trust failure is permanent. A deadline that fires mid-retry is caught by the
// select on req.Context() before another attempt is made.
func retryableErr(err error) bool {
	if err == nil {
		return true
	}
	if errors.Is(err, context.Canceled) {
		return false
	}
	var unknown x509.UnknownAuthorityError
	return !errors.As(err, &unknown)
}

// retryAfter returns the server-provided Retry-After delay (seconds), or 0.
func retryAfter(resp *http.Response) time.Duration {
	if resp == nil {
		return 0
	}
	v := resp.Header.Get("Retry-After")
	if v == "" {
		return 0
	}
	if secs, err := strconv.Atoi(v); err == nil && secs >= 0 {
		return time.Duration(secs) * time.Second
	}
	return 0
}
