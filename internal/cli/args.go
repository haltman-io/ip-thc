package cli

import (
	"os"
	"time"

	"github.com/haltman-io/ip-thc/internal/version"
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

// Config carries all runtime options for a single run. It is populated by the
// cobra subcommand handlers in internal/cmd; the fields below are the contract
// consumed by internal/app.
type Config struct {
	Mode Mode

	Targets     []string
	TargetLists []string
	UseStdin    bool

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

	Retries int
	JSONL   bool

	Silent bool
	Debug  bool

	Output string
}

func DefaultConfig() Config {
	return Config{
		Limit:     10,
		Threads:   1,
		RateLimit: 5.0,
		Timeout:   30 * time.Second,
		UserAgent: version.UserAgent,
		Retries:   3,
	}
}

// IsPipedStdin returns true if stdin is not a terminal.
func IsPipedStdin() bool {
	fi, err := os.Stdin.Stat()
	if err != nil {
		return false
	}
	return (fi.Mode() & os.ModeCharDevice) == 0
}
