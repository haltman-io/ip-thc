package main

import (
	"os"
	"strings"

	"github.com/haltman-io/ip-thc/internal/app"
	"github.com/haltman-io/ip-thc/internal/cli"
	"github.com/haltman-io/ip-thc/internal/util"
)

const banner = `
 /$$    www.thc.org      /$$     /$$                
|__/                    | $$    | $$                
 /$$  /$$$$$$          /$$$$$$  | $$$$$$$   /$$$$$$$
| $$ /$$__  $$ /$$$$$$|_  $$_/  | $$__  $$ /$$_____/
| $$| $$  \ $$|______/  | $$    | $$  \ $$| $$      
| $$| $$  | $$          | $$ /$$| $$  | $$| $$      
| $$| $$$$$$$/          |  $$$$/| $$  | $$|  $$$$$$$
|__/| $$____/            \___/  |__/  |__/ \_______/
    | $$                                            
    | $$   github.com/haltman-io/ip-thc (Golang version)
    |__/   [release: v1.0.0-stable]

 [!] This tool was developed independently. The author has no affiliation with The Hacker's Choice. 
`

func main() {
	// Pre-scan for silent to honor "print banner always except --silent/-s"
	// even when argument parsing fails.
	if !hasSilent(os.Args[1:]) {
		util.Println(banner)
	}

	cfg, err := cli.Parse(os.Args)
	if err != nil {
		util.Eprintln(err.Error())
		os.Exit(2)
	}

	// If silent is enabled, ensure banner is not shown (already handled above).
	// Also: hidden easter egg must exit early and must NOT appear in help.
	if cfg.EasterEggTHC {
		util.Println("!!Greets to Skyper, Messede, D1G, Van Hauser, Plasmoid and the rest of THC!!")
		return
	}

	if cfg.ShowHelp {
		util.Println(cli.HelpText())
		return
	}

	code := app.Run(cfg)
	os.Exit(code)
}

func hasSilent(args []string) bool {
	for _, a := range args {
		if a == "-s" || a == "--silent" {
			return true
		}
		if strings.HasPrefix(a, "--silent=") {
			// Any explicit --silent=<value> counts as silent intent.
			return true
		}
	}
	return false
}
