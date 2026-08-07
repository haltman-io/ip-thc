package util

import (
	"bufio"
	"fmt"
	"os"
)

// WriteLinesFile writes each line to path (newline-terminated) using a
// buffered writer, flushing and closing before returning. Write and flush
// errors are joined into a single error.
func WriteLinesFile(path string, lines []string) error {
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create %q: %w", path, err)
	}

	w := bufio.NewWriterSize(f, 256*1024)
	for _, ln := range lines {
		if _, err := w.WriteString(ln + "\n"); err != nil {
			_ = f.Close()
			return fmt.Errorf("write %q: %w", path, err)
		}
	}
	if err := w.Flush(); err != nil {
		_ = f.Close()
		return fmt.Errorf("flush %q: %w", path, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close %q: %w", path, err)
	}
	return nil
}
