package cmd

import (
	"github.com/haltman-io/ip-thc/internal/cli"
	"github.com/haltman-io/ip-thc/internal/version"
	"github.com/spf13/cobra"
)

func newReverseDNSCmd() *cobra.Command {
	cfg := cli.DefaultConfig()
	cmd := &cobra.Command{
		Use:     "reverse-dns [targets...]",
		Aliases: []string{"rdns"},
		Short:   "Reverse DNS lookup (IP -> domains)",
		Long: `Reverse DNS lookup against the ip.thc.org dataset.

Targets are IP addresses; they may come from -t, -L/--target-list, --stdin,
or positional arguments.`,
		Args: cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg.Mode = cli.ModeReverseDNS
			return runApp(withPositional(cfg, args))
		},
	}
	addCommonFlags(cmd, &cfg)
	return cmd
}

func newSubdomainCmd() *cobra.Command {
	cfg := cli.DefaultConfig()
	cmd := &cobra.Command{
		Use:     "subdomain [targets...]",
		Aliases: []string{"sub"},
		Short:   "Subdomain lookup (domain -> subdomains)",
		Long: `Subdomain enumeration against the ip.thc.org dataset.

Targets are domains; they may come from -t, -L/--target-list, --stdin, or
positional arguments.`,
		Args: cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg.Mode = cli.ModeSubdomain
			return runApp(withPositional(cfg, args))
		},
	}
	addCommonFlags(cmd, &cfg)
	return cmd
}

func newCNAMECmd() *cobra.Command {
	cfg := cli.DefaultConfig()
	cmd := &cobra.Command{
		Use:     "cname [targets...]",
		Aliases: []string{"cn"},
		Short:   "CNAME lookup (target domain -> domains pointing to it)",
		Long: `CNAME relationship discovery against the ip.thc.org dataset.

Targets are domains; they may come from -t, -L/--target-list, --stdin, or
positional arguments.`,
		Args: cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg.Mode = cli.ModeCNAME
			return runApp(withPositional(cfg, args))
		},
	}
	addCommonFlags(cmd, &cfg)
	return cmd
}

// withPositional appends positional args to the explicit -t targets. Commas
// are split later by cli.CollectTargets.
func withPositional(cfg cli.Config, args []string) cli.Config {
	if len(args) > 0 {
		cfg.Targets = append(cfg.Targets, args...)
	}
	return cfg
}

// addCommonFlags binds the shared option flags onto a subcommand.
func addCommonFlags(cmd *cobra.Command, cfg *cli.Config) {
	f := cmd.Flags()

	f.StringArrayVarP(&cfg.Targets, "target", "t", nil, "Define a target (repeatable, comma-separated supported)")
	f.StringArrayVarP(&cfg.TargetLists, "target-list", "L", nil, "File with targets (one per line; repeatable, comma-separated supported)")
	f.BoolVar(&cfg.UseStdin, "stdin", false, "Read targets from STDIN (pipe) as additional targets")

	f.IntVarP(&cfg.Limit, "results", "r", cfg.Limit, "Max results per API request")
	f.IntVar(&cfg.Limit, "limit", cfg.Limit, "Alias for --results")
	f.BoolVar(&cfg.AllPages, "all", false, "Auto-pagination until next_page_state is empty")

	f.IntVar(&cfg.Threads, "threads", cfg.Threads, "Concurrent targets")
	f.Float64Var(&cfg.RateLimit, "rate-limit", cfg.RateLimit, "Max requests per second")
	f.IntVar(&cfg.Retries, "retries", cfg.Retries, "HTTP retries on transient errors/429/5xx (0 disables)")

	f.StringVar(&cfg.Proxy, "proxy", "", "Proxy URL: http://host:port, https://host:port, socks5://host:port")
	f.StringVar(&cfg.ProxyAuth, "proxy-auth", "", "Proxy auth: HTTP Basic or SOCKS5 user/pass")
	f.BoolVar(&cfg.NoProxy, "no-proxy", false, "Ignore proxy environment variables")
	f.BoolVarP(&cfg.InsecureTLS, "insecure", "k", false, "Disable TLS verification (curl-style)")

	f.StringVarP(&cfg.Output, "output", "o", "", "Save sorted + deduped results to file")
	f.BoolVar(&cfg.JSONL, "jsonl", false, "Print results as JSON lines (full metadata, not just domain)")

	f.BoolVarP(&cfg.Silent, "silent", "s", false, "Print results only (also suppress banner)")
	f.BoolVar(&cfg.Debug, "debug", false, "Verbose debug logs to STDERR")

	f.DurationVar(&cfg.Timeout, "timeout", cfg.Timeout, "HTTP timeout (default: 30s). Examples: 30s, 2m")
	f.StringVar(&cfg.UserAgent, "user-agent", version.UserAgent, "Override User-Agent")
}
