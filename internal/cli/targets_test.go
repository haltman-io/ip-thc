package cli

import (
	"testing"
)

func TestNormalizeTarget(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"example.com", "example.com"},
		{"Example.COM", "example.com"},
		{"  example.com  ", "example.com"},
		{"https://example.com", "example.com"},
		{"example.com/", "example.com"},
		{"example.com.", "example.com"},
		{"1.1.1.1", "1.1.1.1"},
	}
	for _, c := range cases {
		got, err := NormalizeTarget(c.in)
		if err != nil {
			t.Errorf("NormalizeTarget(%q) unexpected error: %v", c.in, err)
			continue
		}
		if got != c.want {
			t.Errorf("NormalizeTarget(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestNormalizeTargetInvalid(t *testing.T) {
	for _, in := range []string{"", "   ", "has space.com"} {
		if _, err := NormalizeTarget(in); err == nil {
			t.Errorf("NormalizeTarget(%q) expected error", in)
		}
	}
}

func TestNormalizeTargetRejectsPath(t *testing.T) {
	if _, err := NormalizeTarget("example.com/admin/login"); err == nil {
		t.Fatal("expected path rejection")
	}
}

func TestCollectTargetsRejectsBadIP(t *testing.T) {
	cfg := Config{
		Mode:    ModeReverseDNS,
		Targets: []string{"999.999.999.999"},
	}
	if _, err := CollectTargets(cfg); err == nil {
		t.Fatal("expected error for invalid IP in reverse-dns mode")
	}
}

func TestCollectTargetsDedupesStable(t *testing.T) {
	cfg := Config{
		Mode:    ModeSubdomain,
		Targets: []string{"Example.com,example.com", "example.com."},
	}
	got, err := CollectTargets(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0] != "example.com" {
		t.Fatalf("expected single normalized target, got %v", got)
	}
}

func TestCollectTargetsEmpty(t *testing.T) {
	cfg := Config{Mode: ModeSubdomain}
	got, err := CollectTargets(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("expected no targets, got %v", got)
	}
}
