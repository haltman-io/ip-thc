package cmd

import (
	"testing"

	"github.com/haltman-io/ip-thc/internal/app"
	"github.com/haltman-io/ip-thc/internal/cli"
)

// capture sets the run seam so subcommand parsing can be asserted without
// performing any network I/O.
func capture(t *testing.T) *cli.Config {
	t.Helper()
	var got cli.Config
	run = func(c cli.Config) int {
		got = c
		return 0
	}
	t.Cleanup(func() { run = app.Run })
	return &got
}

func exec(args ...string) error {
	rootCmd.SetArgs(args)
	return rootCmd.Execute()
}

func TestSubdomainParsesFlagsAndMode(t *testing.T) {
	got := capture(t)

	if err := exec("subdomain", "-t", "example.com", "--all", "--rate-limit", "2.5", "--threads", "4"); err != nil {
		t.Fatal(err)
	}
	if got.Mode != cli.ModeSubdomain {
		t.Errorf("expected ModeSubdomain, got %v", got.Mode)
	}
	if len(got.Targets) != 1 || got.Targets[0] != "example.com" {
		t.Errorf("unexpected targets: %v", got.Targets)
	}
	if !got.AllPages {
		t.Error("expected --all")
	}
	if got.RateLimit != 2.5 {
		t.Errorf("expected rate-limit 2.5, got %v", got.RateLimit)
	}
	if got.Threads != 4 {
		t.Errorf("expected threads 4, got %d", got.Threads)
	}
}

func TestReverseDNSAliasAndPositional(t *testing.T) {
	got := capture(t)

	if err := exec("rdns", "1.1.1.1", "8.8.8.8"); err != nil {
		t.Fatal(err)
	}
	if got.Mode != cli.ModeReverseDNS {
		t.Errorf("expected ModeReverseDNS, got %v", got.Mode)
	}
	if len(got.Targets) != 2 || got.Targets[0] != "1.1.1.1" || got.Targets[1] != "8.8.8.8" {
		t.Errorf("unexpected targets: %v", got.Targets)
	}
}

func TestCNAMEAlias(t *testing.T) {
	got := capture(t)

	if err := exec("cn", "-t", "github.io"); err != nil {
		t.Fatal(err)
	}
	if got.Mode != cli.ModeCNAME {
		t.Errorf("expected ModeCNAME, got %v", got.Mode)
	}
}

func TestEqFormAndListFlags(t *testing.T) {
	got := capture(t)

	if err := exec("subdomain", "--target=example.com", "--retries", "0"); err != nil {
		t.Fatal(err)
	}
	if got.Retries != 0 {
		t.Errorf("expected retries 0, got %d", got.Retries)
	}
}

func TestUnknownFlagErrors(t *testing.T) {
	capture(t)

	if err := exec("subdomain", "--bogus", "x.com"); err == nil {
		t.Fatal("expected error for unknown flag")
	}
}

func TestUnknownSubcommandErrors(t *testing.T) {
	capture(t)

	if err := exec("frobnicate"); err == nil {
		t.Fatal("expected error for unknown subcommand")
	}
}

func TestBareRootShowsHelp(t *testing.T) {
	capture(t)

	if err := exec(); err != nil {
		t.Fatalf("bare root should show help without error, got: %v", err)
	}
}

func TestVersionFlag(t *testing.T) {
	capture(t)

	if err := exec("--version"); err != nil {
		t.Fatalf("--version should not error: %v", err)
	}
}
