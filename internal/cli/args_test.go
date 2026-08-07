package cli

import "testing"

func TestDefaultConfig(t *testing.T) {
	cfg := DefaultConfig()
	if cfg.Limit != 10 {
		t.Errorf("expected limit 10, got %d", cfg.Limit)
	}
	if cfg.Threads != 1 {
		t.Errorf("expected threads 1, got %d", cfg.Threads)
	}
	if cfg.RateLimit != 5.0 {
		t.Errorf("expected rate-limit 5, got %v", cfg.RateLimit)
	}
	if cfg.Retries != 3 {
		t.Errorf("expected retries 3, got %d", cfg.Retries)
	}
	if cfg.Mode != ModeNone {
		t.Errorf("expected ModeNone, got %v", cfg.Mode)
	}
}

func TestModeString(t *testing.T) {
	cases := []struct {
		m    Mode
		want string
	}{
		{ModeNone, "none"},
		{ModeReverseDNS, "reverse-dns"},
		{ModeSubdomain, "subdomain"},
		{ModeCNAME, "cname"},
	}
	for _, c := range cases {
		if got := c.m.String(); got != c.want {
			t.Errorf("Mode(%d).String() = %q, want %q", c.m, got, c.want)
		}
	}
}
