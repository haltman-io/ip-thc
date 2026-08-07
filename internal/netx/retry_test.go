package netx

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// newFlakyServer returns a server that records attempt count and body bytes,
// failing with the given status on the first failTimes requests.
func newFlakyServer(status int, failTimes int, attempts *int32, lastBody *string) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		*lastBody = string(body)
		n := atomic.AddInt32(attempts, 1)
		if int(n) <= failTimes {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(status)
			return
		}
		_, _ = w.Write([]byte("ok"))
	}))
}

func flakyClient(base *http.Transport, maxRetries int) *http.Client {
	return &http.Client{
		Transport: NewRetryRoundTripper(base, RetryPolicy{
			MaxRetries: maxRetries,
			MinBackoff: time.Millisecond,
			MaxBackoff: 5 * time.Millisecond,
		}),
	}
}

func TestRetryOn429(t *testing.T) {
	var attempts int32
	var lastBody string
	srv := newFlakyServer(http.StatusTooManyRequests, 1, &attempts, &lastBody)
	defer srv.Close()

	client := flakyClient(srv.Client().Transport.(*http.Transport), 3)
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, srv.URL, strings.NewReader(`{"a":1}`))
	if err != nil {
		t.Fatal(err)
	}

	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 after retry, got %d", resp.StatusCode)
	}
	if got := atomic.LoadInt32(&attempts); got != 2 {
		t.Fatalf("expected 2 attempts, got %d", got)
	}
	if lastBody != `{"a":1}` {
		t.Fatalf("request body not replayed correctly: %q", lastBody)
	}
}

func TestNoRetryOnClientError(t *testing.T) {
	var attempts int32
	var lastBody string
	srv := newFlakyServer(http.StatusBadRequest, 1, &attempts, &lastBody)
	defer srv.Close()

	client := flakyClient(srv.Client().Transport.(*http.Transport), 3)
	resp, err := client.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 to pass through, got %d", resp.StatusCode)
	}
	if got := atomic.LoadInt32(&attempts); got != 1 {
		t.Fatalf("client errors must not retry, got %d attempts", got)
	}
}

func TestGiveUpAfterMaxRetries(t *testing.T) {
	var attempts int32
	var lastBody string
	srv := newFlakyServer(http.StatusInternalServerError, 10, &attempts, &lastBody)
	defer srv.Close()

	client := flakyClient(srv.Client().Transport.(*http.Transport), 2)
	resp, err := client.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("expected 500 after exhausting retries, got %d", resp.StatusCode)
	}
	if got := atomic.LoadInt32(&attempts); got != 3 {
		t.Fatalf("expected 3 total attempts (1+2 retries), got %d", got)
	}
}

func TestNoRetryOnContextCanceled(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done() // simulate hang; client cancels
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	client := flakyClient(srv.Client().Transport.(*http.Transport), 3)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := client.Do(req); err == nil {
		t.Fatal("expected error for canceled context")
	}
}
