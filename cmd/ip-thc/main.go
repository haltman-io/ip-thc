package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/haltman-io/ip-thc/internal/cmd"
	"github.com/haltman-io/ip-thc/internal/util"
	"github.com/haltman-io/ip-thc/internal/version"
)

const bannerTpl = `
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
    |__/   [release: %s]

 [!] This tool was developed independently. The author has no affiliation with The Hacker's Choice. 
`

func main() {
	// Pre-scan for silent to honor "print banner always except --silent/-s
	// and --version" even when argument parsing fails.
	if !hasSilent(os.Args[1:]) && !hasVersion(os.Args[1:]) {
		util.Println(fmt.Sprintf(bannerTpl, version.Version))
	}

	os.Exit(cmd.Execute())
}

// hasSilent reports whether the user asked for silent mode. Bare -s/--silent
// and --silent=true count; --silent=false does not.
func hasSilent(args []string) bool {
	for _, a := range args {
		if a == "-s" || a == "--silent" {
			return true
		}
		if v, ok := strings.CutPrefix(a, "--silent="); ok {
			if b, err := strconv.ParseBool(v); err == nil && b {
				return true
			}
		}
	}
	return false
}

// hasVersion reports whether the user asked for the version (machine-facing;
// the banner would pollute stdout for scripts).
func hasVersion(args []string) bool {
	for _, a := range args {
		if a == "-V" || a == "--version" || strings.HasPrefix(a, "--version=") {
			return true
		}
	}
	return false
}
