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

func (c *Client) LookupReverseDNS(ctx context.Context, ip string, pageState string, limit int) ([]string, string, RateHeaders, error) {
	reqBody := ReverseDNSRequest{
		IPAddress: ip,
		PageState: pageState,
		Limit:     limit,
	}
	var respBody ReverseDNSResponse

	h, err := c.postJSON(ctx, "/lookup", reqBody, &respBody)
	if err != nil {
		return nil, "", RateHeaders{}, err
	}

	out := make([]string, 0, len(respBody.Domains))
	for _, d := range respBody.Domains {
		if strings.TrimSpace(d.Domain) == "" {
			continue
		}
		out = append(out, d.Domain)
	}
	return out, respBody.NextPageState, h, nil
}

func (c *Client) LookupSubdomains(ctx context.Context, domain string, pageState string, limit int) ([]string, string, RateHeaders, error) {
	reqBody := SubdomainRequest{
		Domain:    domain,
		PageState: pageState,
		Limit:     limit,
	}
	var respBody SubdomainResponse

	h, err := c.postJSON(ctx, "/lookup/subdomains", reqBody, &respBody)
	if err != nil {
		return nil, "", RateHeaders{}, err
	}

	out := make([]string, 0, len(respBody.Domains))
	for _, d := range respBody.Domains {
		if strings.TrimSpace(d.Domain) == "" {
			continue
		}
		out = append(out, d.Domain)
	}
	return out, respBody.NextPageState, h, nil
}

func (c *Client) LookupCNAME(ctx context.Context, targetDomain string, pageState string, limit int) ([]string, string, RateHeaders, error) {
	reqBody := CNAMERequest{
		TargetDomain: targetDomain,
		PageState:    pageState,
		Limit:        limit,
	}
	var respBody CNAMEResponse

	h, err := c.postJSON(ctx, "/lookup/cnames", reqBody, &respBody)
	if err != nil {
		return nil, "", RateHeaders{}, err
	}

	out := make([]string, 0, len(respBody.Domains))
	for _, d := range respBody.Domains {
		d = strings.TrimSpace(d)
		if d == "" {
			continue
		}
		out = append(out, d)
	}
	return out, respBody.NextPageState, h, nil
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

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return h, fmt.Errorf("read response: %w", err)
	}

	if c.debug {
		c.dbg("[DBG] status=%d x-remaining=%d body=%s\n", resp.StatusCode, h.Remaining, truncate(body, 1200))
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return h, fmt.Errorf("api error: status=%d body=%s", resp.StatusCode, truncate(body, 1200))
	}

	if err := json.Unmarshal(body, out); err != nil {
		return h, fmt.Errorf("decode json: %w (body=%s)", err, truncate(body, 1200))
	}

	return h, nil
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

func truncate(b []byte, max int) string {
	s := string(b)
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}
