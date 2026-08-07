package netx

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/net/proxy"
)

type HTTPClientOptions struct {
	ProxyURL     string
	ProxyAuth    string // "user:pass"
	NoProxyEnv   bool
	InsecureTLS  bool
	Timeout      time.Duration
	MaxRetries   int
	MinBackoff   time.Duration
	MaxBackoff   time.Duration
	Debug        bool
	DebugPrinter func(format string, a ...any)
}

func NewHTTPClient(opt HTTPClientOptions) (*http.Client, error) {
	tr := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   15 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          100,
		MaxIdleConnsPerHost:   100,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}

	if opt.NoProxyEnv {
		tr.Proxy = nil
	}

	if opt.InsecureTLS {
		tr.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec // user-requested
	}

	timeout := opt.Timeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}

	var rt http.RoundTripper = tr

	// A custom proxy overrides env proxies.
	if p := strings.TrimSpace(opt.ProxyURL); p != "" {
		u, err := url.Parse(p)
		if err != nil {
			return nil, fmt.Errorf("invalid --proxy url: %w", err)
		}

		switch strings.ToLower(u.Scheme) {
		case "http", "https":
			applyProxyAuthToURL(u, opt.ProxyAuth)
			tr.Proxy = http.ProxyURL(u)
			if strings.TrimSpace(opt.ProxyAuth) != "" {
				rt = &proxyAuthRoundTripper{base: rt, auth: opt.ProxyAuth}
			}
		case "socks5", "socks5h":
			dialer, err := socks5Dialer(u, opt.ProxyAuth)
			if err != nil {
				return nil, err
			}
			tr.Proxy = nil
			tr.DialContext = socks5DialContext(dialer)
		default:
			return nil, fmt.Errorf("unsupported proxy scheme: %q (supported: http, https, socks5)", u.Scheme)
		}
	}

	if opt.MaxRetries > 0 {
		rt = NewRetryRoundTripper(rt, RetryPolicy{
			MaxRetries: opt.MaxRetries,
			MinBackoff: opt.MinBackoff,
			MaxBackoff: opt.MaxBackoff,
			OnRetry: func(attempt int, req *http.Request, err error, backoff time.Duration) {
				if opt.Debug && opt.DebugPrinter != nil {
					opt.DebugPrinter("[DBG] retry=%d url=%s backoff=%s err=%v\n", attempt, req.URL, backoff, err)
				}
			},
		})
	}

	return &http.Client{
		Transport: rt,
		Timeout:   timeout,
	}, nil
}

// socks5DialContext adapts a x/net/proxy Dialer (context-free) to a
// context-aware DialContext, using the optional ContextDialer when available.
func socks5DialContext(d proxy.Dialer) func(ctx context.Context, network, addr string) (net.Conn, error) {
	if cd, ok := d.(proxy.ContextDialer); ok {
		return cd.DialContext
	}
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		_ = ctx // best effort: proxy.Dialer has no context
		return d.Dial(network, addr)
	}
}

type proxyAuthRoundTripper struct {
	base http.RoundTripper
	auth string // "user:pass"
}

func (p *proxyAuthRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) {
	if strings.TrimSpace(p.auth) == "" {
		return p.base.RoundTrip(r)
	}

	// Only set if not already present.
	if r.Header.Get("Proxy-Authorization") == "" {
		r2 := r.Clone(r.Context())
		r2.Header = cloneHeader(r.Header)
		r2.Header.Set("Proxy-Authorization", "Basic "+basicAuthValue(p.auth))
		return p.base.RoundTrip(r2)
	}
	return p.base.RoundTrip(r)
}

func cloneHeader(h http.Header) http.Header {
	out := make(http.Header, len(h))
	for k, v := range h {
		cp := make([]string, len(v))
		copy(cp, v)
		out[k] = cp
	}
	return out
}

func basicAuthValue(userPass string) string {
	return base64.StdEncoding.EncodeToString([]byte(userPass))
}

func applyProxyAuthToURL(u *url.URL, userPass string) {
	if strings.TrimSpace(userPass) == "" {
		return
	}
	if u.User != nil {
		return
	}
	parts := strings.SplitN(userPass, ":", 2)
	if len(parts) != 2 {
		return
	}
	u.User = url.UserPassword(parts[0], parts[1])
}

func socks5Dialer(u *url.URL, userPass string) (proxy.Dialer, error) {
	var auth *proxy.Auth
	if strings.TrimSpace(userPass) != "" {
		parts := strings.SplitN(userPass, ":", 2)
		if len(parts) != 2 {
			return nil, fmt.Errorf("invalid --proxy-auth (expected user:pass): %q", userPass)
		}
		auth = &proxy.Auth{User: parts[0], Password: parts[1]}
	}

	host := u.Host
	if host == "" {
		return nil, errors.New("invalid SOCKS5 proxy url: missing host:port")
	}

	return proxy.SOCKS5("tcp", host, auth, proxy.Direct)
}
