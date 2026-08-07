package cmd

import (
	"github.com/haltman-io/ip-thc/internal/app"
	"github.com/haltman-io/ip-thc/internal/cli"
	"github.com/haltman-io/ip-thc/internal/util"
	"github.com/haltman-io/ip-thc/internal/version"
	"github.com/spf13/cobra"
)

// exitCode is set by the subcommand handlers that run the actual work; cobra
// arg/flag errors map to 2 in Execute. Kept as a package var because cobra
// RunE can only return an error, and app.Run distinguishes 0/1/2.
var exitCode int

// run is the work entry point; swappable in tests to capture the parsed Config
// without performing network I/O.
var run = app.Run

var rootCmd = &cobra.Command{
	Use:   version.Name,
	Short: "ip.thc.org API client (ReverseDNS / Subdomain / CNAME)",
	Long: `A fast, operator-friendly CLI for querying the ip.thc.org public intelligence
API (dataset advertised as ~6.13 Billion indexed domains).

Run one of the subcommands (reverse-dns, subdomain, cname) and pass targets
via -t, -L/--target-list, --stdin or positional arguments.`,
	SilenceUsage:  true,
	SilenceErrors: true,
	Args:          cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		switch {
		case versionFlag:
			util.Println(version.Name + " " + version.Version)
			return nil
		case thcFlag:
			util.Println("!!Greets to Skyper, Messede, D1G, Van Hauser, Plasmoid and the rest of THC!!")
			return nil
		default:
			return cmd.Help()
		}
	},
}

var (
	versionFlag bool
	thcFlag     bool
)

func init() {
	// Skip the auto-generated completion command; this CLI has a fixed,
	// small surface.
	rootCmd.CompletionOptions.DisableDefaultCmd = true

	rootCmd.Flags().BoolVarP(&versionFlag, "version", "V", false, "Print version and exit")
	// Hidden easter egg: must NOT appear in help output.
	rootCmd.Flags().BoolVar(&thcFlag, "thc", false, "")
	_ = rootCmd.Flags().MarkHidden("thc")

	rootCmd.AddCommand(
		newReverseDNSCmd(),
		newSubdomainCmd(),
		newCNAMECmd(),
	)
}

// Execute runs the CLI and returns the process exit code.
func Execute() int {
	if err := rootCmd.Execute(); err != nil {
		util.Eprintln("error: " + err.Error())
		return 2
	}
	return exitCode
}

func runApp(cfg cli.Config) error {
	exitCode = run(cfg)
	return nil
}
