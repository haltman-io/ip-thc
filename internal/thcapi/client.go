package thcapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type ClientOptions struct {
	BaseURL    string
	HTTP       *http.Client
	UserAgent  string
	Debug      bool
	DebugPrint func(format string, a ...any)
}

type Client struct {
	baseURL   string
	http      *http.Client
	userAgent string
	debug     bool
	dbg       func(format string, a ...any)
}

func NewClient(opt ClientOptions) *Client {
	dbg := opt.DebugPrint
	if dbg == nil {
		dbg = func(string, ...any) {}
	}
	return &Client{
		baseURL:   strings.TrimRight(opt.BaseURL, "/"),
		http:      opt.HTTP,
		userAgent: opt.UserAgent,
		debug:     opt.Debug,
		dbg:       dbg,
	}
}

func (c *Client) LookupReverseDNS(ctx context.Context, ip string, pageState string, limit int) ([]ResultItem, string, RateHeaders, error) {
	reqBody := ReverseDNSRequest{
		IPAddress: ip,
		PageState: pageState,
		Limit:     limit,
	}
	var resp ReverseDNSResponse
	return lookup(c, ctx, "/lookup", reqBody, &resp, func(r *ReverseDNSResponse) ([]ResultItem, string) {
		items := make([]ResultItem, 0, len(r.Domains))
		for _, d := range r.Domains {
			item := ResultItem{
				Domain:       strings.TrimSpace(d.Domain),
				ApexDomain:   d.ApexDomain,
				Country:      d.Country,
				City:         d.City,
				ASN:          d.ASN,
				TLD:          d.TLD,
				Organization: d.Organization,
				LastSeenOn:   d.LastSeenOn,
			}
			if item.Domain == "" {
				continue
			}
			items = append(items, item)
		}
		return items, r.NextPageState
	})
}

func (c *Client) LookupSubdomains(ctx context.Context, domain string, pageState string, limit int) ([]ResultItem, string, RateHeaders, error) {
	reqBody := SubdomainRequest{
		Domain:    domain,
		PageState: pageState,
		Limit:     limit,
	}
	var resp SubdomainResponse
	return lookup(c, ctx, "/lookup/subdomains", reqBody, &resp, func(r *SubdomainResponse) ([]ResultItem, string) {
		items := make([]ResultItem, 0, len(r.Domains))
		for _, d := range r.Domains {
			item := ResultItem{
				Domain:     strings.TrimSpace(d.Domain),
				LastSeenOn: d.LastSeenOn,
			}
			if item.Domain == "" {
				continue
			}
			items = append(items, item)
		}
		return items, r.NextPageState
	})
}

func (c *Client) LookupCNAME(ctx context.Context, targetDomain string, pageState string, limit int) ([]ResultItem, string, RateHeaders, error) {
	reqBody := CNAMERequest{
		TargetDomain: targetDomain,
		PageState:    pageState,
		Limit:        limit,
	}
	var resp CNAMEResponse
	return lookup(c, ctx, "/lookup/cnames", reqBody, &resp, func(r *CNAMEResponse) ([]ResultItem, string) {
		items := make([]ResultItem, 0, len(r.Domains))
		for _, d := range r.Domains {
			item := ResultItem{Domain: strings.TrimSpace(d)}
			if item.Domain == "" {
				continue
			}
			items = append(items, item)
		}
		return items, r.NextPageState
	})
}

// lookup is the shared reverse/subdomain/cname pipeline: POST a typed request,
// decode the typed response, then convert via conv.
func lookup[T any](c *Client, ctx context.Context, path string, req any, resp *T, conv func(*T) ([]ResultItem, string)) ([]ResultItem, string, RateHeaders, error) {
	h, err := c.postJSON(ctx, path, req, resp)
	if err != nil {
		return nil, "", RateHeaders{}, err
	}
	items, next := conv(resp)
	return items, next, h, nil
}

func (c *Client) postJSON(ctx context.Context, path string, req any, out any) (RateHeaders, error) {
	b, err := json.Marshal(req)
	if err != nil {
		return RateHeaders{}, fmt.Errorf("marshal request: %w", err)
	}

	u := c.baseURL + path
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(b))
	if err != nil {
		return RateHeaders{}, fmt.Errorf("build request: %w", err)
	}

	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("Content-Type", "application/json")
	if c.userAgent != "" {
		httpReq.Header.Set("User-Agent", c.userAgent)
	}

	if c.debug {
		c.dbg("[DBG] POST %s body=%s\n", u, string(b))
	}

	resp, err := c.http.Do(httpReq)
	if err != nil {
		return RateHeaders{}, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	h := parseRateHeaders(resp)

	// Debug needs the raw body; otherwise decode straight from the stream to
	// avoid materializing the whole payload in memory.
	if c.debug {
		body, rerr := io.ReadAll(resp.Body)
		if rerr != nil {
			return h, fmt.Errorf("read response: %w", rerr)
		}
		c.dbg("[DBG] status=%d x-remaining=%d body=%s\n", resp.StatusCode, h.Remaining, truncate(body, 1200))
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return h, apiError(resp.StatusCode, body)
		}
		if err := json.Unmarshal(body, out); err != nil {
			return h, fmt.Errorf("decode json: %w (body=%s)", err, truncate(body, 1200))
		}
		return h, nil
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, rerr := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
		if rerr != nil {
			return h, fmt.Errorf("read response: %w", rerr)
		}
		return h, apiError(resp.StatusCode, body)
	}

	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return h, fmt.Errorf("decode json: %w", err)
	}
	return h, nil
}

func apiError(status int, body []byte) error {
	msg := truncate(body, 1200)
	if msg == "" {
		return fmt.Errorf("api error: status=%d", status)
	}
	return fmt.Errorf("api error: status=%d body=%s", status, msg)
}

func parseRateHeaders(resp *http.Response) RateHeaders {
	var h RateHeaders

	if v := strings.TrimSpace(resp.Header.Get("X-Ratelimit-Limit")); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			h.Limit = n
		}
	}
	h.Rate = strings.TrimSpace(resp.Header.Get("X-Ratelimit-Rate"))

	if v := strings.TrimSpace(resp.Header.Get("X-Ratelimit-Remaining")); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			h.Remaining = n
			h.RemainingValid = true
		}
	}
	return h
}

// PauseDuration maps server-side rate guidance to a client-side pause.
// A nearly-exhausted quota pauses briefly; an exhausted quota pauses longer.
func PauseDuration(h RateHeaders) time.Duration {
	if !h.RemainingValid {
		return 0
	}
	switch {
	case h.Remaining <= 0:
		return 30 * time.Second
	case h.Remaining < 5:
		return 15 * time.Second
	default:
		return 0
	}
}

func truncate(b []byte, max int) string {
	s := string(b)
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}
