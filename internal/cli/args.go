package cli

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Mode int

const (
	ModeNone Mode = iota
	ModeReverseDNS
	ModeSubdomain
	ModeCNAME
)

func (m Mode) String() string {
	switch m {
	case ModeReverseDNS:
		return "reverse-dns"
	case ModeSubdomain:
		return "subdomain"
	case ModeCNAME:
		return "cname"
	default:
		return "none"
	}
}

type Config struct {
	ShowHelp bool
	Silent   bool
	Debug    bool

	// Hidden easter egg flag (must not be displayed in --help).
	EasterEggTHC bool

	Targets     []string
	TargetLists []string
	UseStdin    bool

	Mode Mode

	Limit    int
	AllPages bool

	Proxy       string
	ProxyAuth   string
	NoProxy     bool
	InsecureTLS bool

	Threads   int
	RateLimit float64
	Timeout   time.Duration
	UserAgent string

	Output string
}

func defaultConfig() Config {
	return Config{
		Limit:     10,
		Threads:   1,
		RateLimit: 5.0,
		Timeout:   30 * time.Second,
		UserAgent: "ip-thc/v1.0.0-stable",
	}
}

// Parse is a strict CLI parser supporting repeatable flags and comma-separated lists for targets and target-lists.
func Parse(argv []string) (Config, error) {
	cfg := defaultConfig()
	args := argv[1:]

	if len(args) == 0 {
		return cfg, errors.New("error: missing arguments (use --help)")
	}

	// Fast help
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help" || args[0] == "help") {
		cfg.ShowHelp = true
		return cfg, nil
	}

	for i := 0; i < len(args); i++ {
		a := args[i]

		// Hidden easter egg: do NOT show in help output.
		if a == "--thc" {
			cfg.EasterEggTHC = true
			return cfg, nil
		}

		if a == "-h" || a == "--help" || a == "help" {
			cfg.ShowHelp = true
			return cfg, nil
		}

		// Bool flags
		switch a {
		case "--stdin":
			cfg.UseStdin = true
			continue
		case "--silent", "-s":
			cfg.Silent = true
			continue
		case "--debug":
			cfg.Debug = true
			continue
		case "--all":
			cfg.AllPages = true
			continue
		case "--no-proxy":
			cfg.NoProxy = true
			continue
		case "--insecure", "-k":
			cfg.InsecureTLS = true
			continue
		case "--reverse-dns", "-rdns":
			if cfg.Mode != ModeNone {
				return cfg, errors.New(conflictErr(cfg.Mode, ModeReverseDNS))
			}
			cfg.Mode = ModeReverseDNS
			continue
		case "--subdomain", "-sub":
			if cfg.Mode != ModeNone {
				return cfg, errors.New(conflictErr(cfg.Mode, ModeSubdomain))
			}
			cfg.Mode = ModeSubdomain
			continue
		case "--cname", "-cn":
			if cfg.Mode != ModeNone {
				return cfg, errors.New(conflictErr(cfg.Mode, ModeCNAME))
			}
			cfg.Mode = ModeCNAME
			continue
		}

		// --flag=value format
		key, val, ok := splitEq(a)
		if ok {
			if err := applyKV(&cfg, key, val); err != nil {
				return cfg, err
			}
			continue
		}

		// --flag value / -f value format
		if strings.HasPrefix(a, "-") {
			if i+1 >= len(args) {
				return cfg, fmt.Errorf("error: flag %s requires a value", a)
			}
			next := args[i+1]
			i++

			if err := applyKV(&cfg, a, next); err != nil {
				return cfg, err
			}
			continue
		}

		// No positional args supported.
		return cfg, fmt.Errorf("error: unexpected argument: %s (use --help)", a)
	}

	if cfg.ShowHelp {
		return cfg, nil
	}

	if cfg.Mode == ModeNone {
		return cfg, errors.New("error: you must select exactly one query type: --reverse-dns/-rdns OR --subdomain/-sub OR --cname/-cn")
	}

	return cfg, nil
}

func splitEq(arg string) (key string, val string, ok bool) {
	if !strings.HasPrefix(arg, "--") {
		return "", "", false
	}
	parts := strings.SplitN(arg, "=", 2)
	if len(parts) != 2 {
		return "", "", false
	}
	return parts[0], parts[1], true
}

func applyKV(cfg *Config, key, value string) error {
	switch key {
	case "--target", "-t":
		cfg.Targets = append(cfg.Targets, value)
		return nil
	case "--target-list", "-tL":
		cfg.TargetLists = append(cfg.TargetLists, value)
		return nil
	case "--results", "--limit", "-r":
		n, err := strconv.Atoi(value)
		if err != nil || n <= 0 {
			return fmt.Errorf("error: invalid --results/--limit/-r value: %q", value)
		}
		cfg.Limit = n
		return nil
	case "--proxy":
		cfg.Proxy = value
		return nil
	case "--proxy-auth":
		cfg.ProxyAuth = value
		return nil
	case "--threads":
		n, err := strconv.Atoi(value)
		if err != nil || n <= 0 {
			return fmt.Errorf("error: invalid --threads value: %q", value)
		}
		cfg.Threads = n
		return nil
	case "--rate-limit", "-rl":
		f, err := strconv.ParseFloat(value, 64)
		if err != nil || f <= 0 {
			return fmt.Errorf("error: invalid --rate-limit/-rl value: %q", value)
		}
		cfg.RateLimit = f
		return nil
	case "--output", "-o":
		cfg.Output = value
		return nil
	case "--timeout":
		d, err := time.ParseDuration(value)
		if err != nil || d <= 0 {
			return fmt.Errorf("error: invalid --timeout value (example: 30s, 2m): %q", value)
		}
		cfg.Timeout = d
		return nil
	case "--user-agent":
		cfg.UserAgent = value
		return nil
	default:
		return fmt.Errorf("error: unknown flag: %s (use --help)", key)
	}
}

func conflictErr(current Mode, incoming Mode) string {
	return fmt.Sprintf("error: conflicting query flags: already selected %q, cannot also select %q",
		current.String(), incoming.String(),
	)
}

// IsPipedStdin returns true if stdin is not a terminal.
func IsPipedStdin() bool {
	fi, err := os.Stdin.Stat()
	if err != nil {
		return false
	}
	return (fi.Mode() & os.ModeCharDevice) == 0
}
