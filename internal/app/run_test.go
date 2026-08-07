package app

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/haltman-io/ip-thc/internal/cli"
)

// captureOutput swaps os.Stdout/os.Stderr with a pipe for the duration of f
// and returns what was written to each. Not parallel-safe.
func captureOutput(f func() int) (int, string, string) {
	stdoutR, stdoutW, _ := os.Pipe()
	stderrR, stderrW, _ := os.Pipe()

	oldOut, oldErr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = stdoutW, stderrW
	code := f()
	_ = stdoutW.Close()
	_ = stderrW.Close()
	os.Stdout, os.Stderr = oldOut, oldErr

	outB, _ := io.ReadAll(stdoutR)
	errB, _ := io.ReadAll(stderrR)
	_ = stdoutR.Close()
	_ = stderrR.Close()
	return code, string(outB), string(errB)
}

func TestRunSubdomainPaginationStreams(t *testing.T) {
	pageCount := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/lookup/subdomains" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		pageCount++
		if pageCount == 1 {
			_, _ = w.Write([]byte(`{"domains":[{"domain":"a.example.com"}],"next_page_state":"t1"}`))
			return
		}
		_, _ = w.Write([]byte(`{"domains":[{"domain":"b.example.com"}],"next_page_state":""}`))
	}))
	defer srv.Close()
	t.Setenv("IP_THC_BASE_URL", srv.URL)

	cfg := cli.Config{
		Mode:      cli.ModeSubdomain,
		Targets:   []string{"example.com"},
		Limit:     10,
		AllPages:  true,
		Threads:   2,
		RateLimit: 100,
		Timeout:   10 * time.Second,
		Retries:   1,
		UserAgent: "ip-thc-test",
	}

	code, out, errOut := captureOutput(func() int { return Run(cfg) })

	if code != 0 {
		t.Fatalf("expected exit 0, got %d (stderr: %s)", code, errOut)
	}
	if !strings.Contains(out, "a.example.com") || !strings.Contains(out, "b.example.com") {
		t.Fatalf("expected both paginated domains, got stdout:\n%s", out)
	}
	if pageCount != 2 {
		t.Fatalf("expected 2 pages, got %d", pageCount)
	}
	if strings.Contains(errOut, "error:") {
		t.Fatalf("unexpected error output: %s", errOut)
	}
}

func TestRunPartialFailureExitsOne(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Domain string `json:"domain"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		if strings.Contains(req.Domain, "bad") {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		_, _ = w.Write([]byte(`{"domains":[{"domain":"ok.example.com"}],"next_page_state":""}`))
	}))
	defer srv.Close()
	t.Setenv("IP_THC_BASE_URL", srv.URL)

	cfg := cli.Config{
		Mode:      cli.ModeSubdomain,
		Targets:   []string{"ok.example.com", "bad.example.com"},
		Limit:     10,
		Threads:   4,
		RateLimit: 100,
		Timeout:   10 * time.Second,
		Retries:   0,
		UserAgent: "ip-thc-test",
	}

	code, out, errOut := captureOutput(func() int { return Run(cfg) })

	if code != 1 {
		t.Fatalf("expected exit 1 on partial failure, got %d", code)
	}
	if !strings.Contains(out, "ok.example.com") {
		t.Fatalf("expected ok domain on stdout, got:\n%s", out)
	}
	if !strings.Contains(errOut, "error: target") {
		t.Fatalf("expected error line for failed target, got:\n%s", errOut)
	}
}

func TestRunManyFailedTargetsNoDeadlock(t *testing.T) {
	// Regression: the previous errs-channel design deadlocked when more
	// targets failed than the error channel buffer.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer srv.Close()
	t.Setenv("IP_THC_BASE_URL", srv.URL)

	targets := make([]string, 50)
	for i := range targets {
		targets[i] = fmt.Sprintf("fail%d.example.com", i)
	}

	cfg := cli.Config{
		Mode:      cli.ModeSubdomain,
		Targets:   targets,
		Limit:     10,
		Threads:   4,
		RateLimit: 1000,
		Timeout:   10 * time.Second,
		Retries:   0,
		UserAgent: "ip-thc-test",
	}

	done := make(chan int, 1)
	go func() {
		code, _, _ := captureOutput(func() int { return Run(cfg) })
		done <- code
	}()

	select {
	case code := <-done:
		if code != 1 {
			t.Fatalf("expected exit 1, got %d", code)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("Run deadlocked on many failed targets")
	}
}

func TestRunJSONLOutput(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"domains":[{"domain":"a.example.com","last_seen_on":"2024-01-01"}],"next_page_state":""}`))
	}))
	defer srv.Close()
	t.Setenv("IP_THC_BASE_URL", srv.URL)

	cfg := cli.Config{
		Mode:      cli.ModeSubdomain,
		Targets:   []string{"example.com"},
		Limit:     10,
		Threads:   1,
		RateLimit: 100,
		Timeout:   10 * time.Second,
		Retries:   0,
		UserAgent: "ip-thc-test",
		JSONL:     true,
		Silent:    true,
	}

	code, out, _ := captureOutput(func() int { return Run(cfg) })
	if code != 0 {
		t.Fatalf("expected exit 0, got %d", code)
	}

	var item map[string]any
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 1 {
		t.Fatalf("expected 1 JSONL line, got %d:\n%s", len(lines), out)
	}
	if err := json.Unmarshal([]byte(lines[0]), &item); err != nil {
		t.Fatalf("invalid JSON line: %v", err)
	}
	if item["domain"] != "a.example.com" || item["last_seen_on"] != "2024-01-01" {
		t.Fatalf("unexpected item: %+v", item)
	}
}
