package util

import (
	"fmt"
	"os"
	"sync"
)

// outMu serializes writes to stdout/stderr so interleaved lines from
// concurrent goroutines never tear mid-line.
var outMu sync.Mutex

func Println(s string) {
	outMu.Lock()
	defer outMu.Unlock()
	_, _ = fmt.Fprintln(os.Stdout, s)
}

func Eprintln(s string) {
	outMu.Lock()
	defer outMu.Unlock()
	_, _ = fmt.Fprintln(os.Stderr, s)
}

func Eprintf(format string, a ...any) {
	outMu.Lock()
	defer outMu.Unlock()
	_, _ = fmt.Fprintf(os.Stderr, format, a...)
}
