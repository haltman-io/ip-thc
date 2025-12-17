package util

import (
	"bufio"
	"fmt"
	"os"
)

func WriteLinesFile(path string, lines []string) error {
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create %q: %w", path, err)
	}
	defer f.Close()

	w := bufio.NewWriterSize(f, 256*1024)
	for _, ln := range lines {
		if _, err := w.WriteString(ln + "\n"); err != nil {
			return fmt.Errorf("write %q: %w", path, err)
		}
	}
	if err := w.Flush(); err != nil {
		return fmt.Errorf("flush %q: %w", path, err)
	}
	return nil
}
