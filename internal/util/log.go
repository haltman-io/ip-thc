package util

import (
	"fmt"
	"os"
)

func Println(s string) {
	_, _ = fmt.Fprintln(os.Stdout, s)
}

func Eprintln(s string) {
	_, _ = fmt.Fprintln(os.Stderr, s)
}

func Eprintf(format string, a ...any) {
	_, _ = fmt.Fprintf(os.Stderr, format, a...)
}
