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
		TLSHandshakeTimeout: 10 * time.Second,
		ForceAttemptHTTP2:   true,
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

	// If a custom proxy is provided, it overrides env.
	if strings.TrimSpace(opt.ProxyURL) != "" {
		u, err := url.Parse(opt.ProxyURL)
		if err != nil {
			return nil, fmt.Errorf("invalid --proxy url: %w", err)
		}

		scheme := strings.ToLower(u.Scheme)
		switch scheme {
		case "http", "https":
			applyProxyAuthToURL(u, opt.ProxyAuth)
			tr.Proxy = http.ProxyURL(u)

			// Add Proxy-Authorization header if needed.
			return &http.Client{
				Transport: &proxyAuthRoundTripper{
					base: tr,
					auth: opt.ProxyAuth,
				},
				Timeout: timeout,
			}, nil

		case "socks5", "socks5h":
			dialer, err := socks5Dialer(u, opt.ProxyAuth)
			if err != nil {
				return nil, err
			}

			tr.Proxy = nil
			tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
				// proxy.Dialer does not support context; best effort.
				_ = ctx
				return dialer.Dial(network, addr)
			}

		default:
			return nil, fmt.Errorf("unsupported proxy scheme: %q (supported: http, https, socks5)", u.Scheme)
		}
	}

	return &http.Client{
		Transport: tr,
		Timeout:   timeout,
	}, nil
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
