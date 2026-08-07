package cli

import (
	"bufio"
	"fmt"
	"net"
	"os"
	"strings"

	"github.com/haltman-io/ip-thc/internal/util"
)

func CollectTargets(cfg Config) ([]string, error) {
	var all []string

	// From -t/--target (repeatable; comma-separated)
	for _, raw := range cfg.Targets {
		all = append(all, splitMulti(raw)...)
	}

	// From -tL/--target-list (repeatable; comma-separated list of files)
	for _, rawList := range cfg.TargetLists {
		for _, path := range splitMulti(rawList) {
			lines, err := readTargetsFile(path)
			if err != nil {
				return nil, err
			}
			all = append(all, lines...)
		}
	}

	// From STDIN only if --stdin was explicitly provided.
	if cfg.UseStdin && IsPipedStdin() {
		lines, err := readTargetsStdin()
		if err != nil {
			return nil, err
		}
		all = append(all, lines...)
	}

	// Normalize + dedupe (stable order), validating per-mode constraints.
	set := util.NewStringSet()
	out := make([]string, 0, len(all))
	for _, t := range all {
		norm, err := NormalizeTarget(t)
		if err != nil {
			return nil, err
		}
		if cfg.Mode == ModeReverseDNS && net.ParseIP(norm) == nil {
			return nil, fmt.Errorf("error: invalid IP address for --reverse-dns: %q", t)
		}
		if set.Add(norm) {
			out = append(out, norm)
		}
	}
	return out, nil
}

// NormalizeTarget strips schemes, paths and trailing junk, lowercases the
// result, and rejects anything that is clearly not a host.
func NormalizeTarget(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", fmt.Errorf("error: empty target")
	}
	if i := strings.Index(s, "://"); i >= 0 {
		s = s[i+3:]
	}
	s = strings.TrimRight(s, "/")
	s = strings.TrimSuffix(s, ".")
	s = strings.ToLower(s)
	if s == "" {
		return "", fmt.Errorf("error: empty target after normalization: %q", s)
	}
	if strings.ContainsAny(s, " \t\r\n") {
		return "", fmt.Errorf("error: invalid target %q: contains whitespace", s)
	}
	if strings.Contains(s, "/") {
		return "", fmt.Errorf("error: invalid target %q: contains a path", s)
	}
	if strings.Contains(s, "://") {
		return "", fmt.Errorf("error: invalid target %q: unsupported scheme", s)
	}
	return s, nil
}

func splitMulti(s string) []string {
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		out = append(out, p)
	}
	return out
}

func readTargetsFile(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("error: cannot open target list file %q: %w", path, err)
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	// Increase buffer for very long lines (defensive).
	buf := make([]byte, 0, 64*1024)
	sc.Buffer(buf, 1024*1024)

	var out []string
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		out = append(out, line)
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("error: reading target list file %q: %w", path, err)
	}
	return out, nil
}

func readTargetsStdin() ([]string, error) {
	sc := bufio.NewScanner(os.Stdin)
	buf := make([]byte, 0, 64*1024)
	sc.Buffer(buf, 1024*1024)

	var out []string
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		out = append(out, line)
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("error: reading STDIN: %w", err)
	}
	return out, nil
}
