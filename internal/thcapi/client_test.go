package thcapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func newTestClient(t *testing.T, handler http.HandlerFunc) (*Client, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(handler)
	c := NewClient(ClientOptions{
		BaseURL: srv.URL,
		HTTP:    srv.Client(),
	})
	t.Cleanup(srv.Close)
	return c, srv
}

func TestLookupReverseDNS(t *testing.T) {
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/lookup" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		if ct := r.Header.Get("Content-Type"); ct != "application/json" {
			t.Errorf("unexpected content-type %q", ct)
		}
		var req ReverseDNSRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("decode request: %v", err)
			return
		}
		if req.IPAddress != "1.1.1.1" || req.Limit != 10 {
			t.Errorf("unexpected request: %+v", req)
		}
		w.Header().Set("X-Ratelimit-Limit", "60")
		w.Header().Set("X-Ratelimit-Remaining", "42")
		_, _ = w.Write([]byte(`{
			"domains": [
				{"domain": "one.example.com", "asn": "AS13335", "tld": "com"},
				{"domain": "  ", "asn": "x"}
			],
			"next_page_state": "token1"
		}`))
	})

	items, next, hdr, err := c.LookupReverseDNS(context.Background(), "1.1.1.1", "", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Domain != "one.example.com" || items[0].ASN != "AS13335" {
		t.Fatalf("unexpected items: %+v", items)
	}
	if next != "token1" {
		t.Fatalf("unexpected next page: %q", next)
	}
	if !hdr.RemainingValid || hdr.Remaining != 42 {
		t.Fatalf("unexpected rate headers: %+v", hdr)
	}
}

func TestLookupCNAME(t *testing.T) {
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"domains": ["a.io", "  ", "b.io"], "next_page_state": ""}`))
	})

	items, next, _, err := c.LookupCNAME(context.Background(), "github.io", "", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].Domain != "a.io" || items[1].Domain != "b.io" {
		t.Fatalf("unexpected items: %+v", items)
	}
	if next != "" {
		t.Fatalf("unexpected next page: %q", next)
	}
}

func TestLookupSubdomains(t *testing.T) {
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"domains": [{"domain": "sub.example.com"}], "next_page_state": ""}`))
	})

	items, _, _, err := c.LookupSubdomains(context.Background(), "example.com", "", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Domain != "sub.example.com" {
		t.Fatalf("unexpected items: %+v", items)
	}
}

func TestLookupAPIServerError(t *testing.T) {
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"detail":"boom"}`, http.StatusInternalServerError)
	})

	_, _, _, err := c.LookupReverseDNS(context.Background(), "1.1.1.1", "", 10)
	if err == nil {
		t.Fatal("expected error on 500")
	}
}

func TestLookupBadJSON(t *testing.T) {
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`not json`))
	})

	_, _, _, err := c.LookupReverseDNS(context.Background(), "1.1.1.1", "", 10)
	if err == nil {
		t.Fatal("expected decode error")
	}
}

func TestPauseDuration(t *testing.T) {
	cases := []struct {
		h    RateHeaders
		want time.Duration
	}{
		{RateHeaders{}, 0},
		{RateHeaders{RemainingValid: true, Remaining: 100}, 0},
		{RateHeaders{RemainingValid: true, Remaining: 4}, 15 * time.Second},
		{RateHeaders{RemainingValid: true, Remaining: 0}, 30 * time.Second},
	}
	for _, c := range cases {
		if got := PauseDuration(c.h); got != c.want {
			t.Errorf("PauseDuration(%+v) = %v, want %v", c.h, got, c.want)
		}
	}
}
