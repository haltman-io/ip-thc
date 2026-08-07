package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/haltman-io/ip-thc/internal/cli"
	"github.com/haltman-io/ip-thc/internal/netx"
	"github.com/haltman-io/ip-thc/internal/thcapi"
	"github.com/haltman-io/ip-thc/internal/util"
)

func Run(cfg cli.Config) int {
	if err := validateConfig(cfg); err != nil {
		util.Eprintln(err.Error())
		return 2
	}

	start := time.Now()

	targets, err := cli.CollectTargets(cfg)
	if err != nil {
		util.Eprintln(err.Error())
		return 2
	}
	if len(targets) == 0 {
		util.Eprintln("error: no targets provided (use --target/-t, --target-list/-tL, or pipe input with --stdin)")
		return 2
	}

	if cfg.Debug {
		util.Eprintf("[DBG] targets=%d threads=%d rate_limit=%.2f/s all=%v mode=%s goos=%s goarch=%s\n",
			len(targets), cfg.Threads, cfg.RateLimit, cfg.AllPages, cfg.Mode.String(), runtime.GOOS, runtime.GOARCH)
	}

	httpClient, err := netx.NewHTTPClient(netx.HTTPClientOptions{
		ProxyURL:     cfg.Proxy,
		ProxyAuth:    cfg.ProxyAuth,
		NoProxyEnv:   cfg.NoProxy,
		InsecureTLS:  cfg.InsecureTLS,
		Timeout:      cfg.Timeout,
		MaxRetries:   cfg.Retries,
		MinBackoff:   500 * time.Millisecond,
		MaxBackoff:   30 * time.Second,
		Debug:        cfg.Debug,
		DebugPrinter: util.Eprintf,
	})
	if err != nil {
		util.Eprintln("error: failed to build HTTP client: " + err.Error())
		return 2
	}

	api := thcapi.NewClient(thcapi.ClientOptions{
		BaseURL:    apiBaseURL(),
		HTTP:       httpClient,
		UserAgent:  cfg.UserAgent,
		Debug:      cfg.Debug,
		DebugPrint: util.Eprintf,
	})

	limiter := netx.NewRateLimiter(cfg.RateLimit)
	defer limiter.Stop()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	workerCount := cfg.Threads
	if workerCount < 1 {
		workerCount = 1
	}

	// Per-target counters guarded by a mutex. No error channel is used: a
	// bounded errs channel would deadlock once more than its capacity of
	// targets failed (workers block sending, producer blocks on wg.Wait).
	var (
		mu       sync.Mutex
		errCount int
		okCount  int
	)
	reportErr := func(target string, e error) {
		mu.Lock()
		errCount++
		mu.Unlock()
		util.Eprintln(fmt.Sprintf("error: target %q: %v", target, e))
	}
	reportOK := func(target string) {
		mu.Lock()
		okCount++
		mu.Unlock()
		if cfg.Debug {
			util.Eprintf("[DBG] done target=%q\n", target)
		}
	}

	type job struct{ target string }

	jobs := make(chan job, workerCount*2)
	results := make(chan thcapi.ResultItem, 1024)

	var wg sync.WaitGroup
	for i := 0; i < workerCount; i++ {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()
			for j := range jobs {
				if cfg.Debug {
					util.Eprintf("[DBG] worker=%d target=%q\n", workerID, j.target)
				}
				if err := processTarget(ctx, cfg, api, limiter, j.target, results); err != nil {
					reportErr(j.target, err)
				} else {
					reportOK(j.target)
				}
			}
		}(i + 1)
	}

	go func() {
		for _, t := range targets {
			select {
			case jobs <- job{target: t}:
			case <-ctx.Done():
				return
			}
		}
		close(jobs)

		wg.Wait()
		close(results)
	}()

	// The main goroutine is the single results consumer: streaming stdout,
	// with an in-memory set only when a sorted, deduped file is requested.
	var fileItems map[string]thcapi.ResultItem
	if cfg.Output != "" {
		fileItems = make(map[string]thcapi.ResultItem)
	}

	resultCount := 0
	if cfg.JSONL {
		enc := json.NewEncoder(os.Stdout)
		for it := range results {
			if it.Domain == "" {
				continue
			}
			if err := enc.Encode(it); err != nil {
				// e.g. broken pipe (closed stdout); SIGPIPE usually kills us first.
				util.Eprintln("error: failed to encode JSONL result: " + err.Error())
				return 2
			}
			if fileItems != nil {
				if _, ok := fileItems[it.Domain]; !ok {
					fileItems[it.Domain] = it
				}
			}
			resultCount++
		}
	} else {
		for it := range results {
			if it.Domain == "" {
				continue
			}
			util.Println(it.Domain)
			if fileItems != nil {
				if _, ok := fileItems[it.Domain]; !ok {
					fileItems[it.Domain] = it
				}
			}
			resultCount++
		}
	}

	if cfg.Output != "" && fileItems != nil {
		if err := writeOutputFile(cfg, fileItems); err != nil {
			util.Eprintln("error: failed to write output file: " + err.Error())
			return 2
		}
		if cfg.Debug {
			util.Eprintf("[DBG] wrote %d unique results to %s\n", len(fileItems), cfg.Output)
		}
	}

	if !cfg.Silent {
		util.Eprintf("[+] finished in %s | targets=%d ok=%d errors=%d results=%d\n",
			time.Since(start).Round(time.Millisecond), len(targets), okCount, errCount, resultCount)
	}

	if errCount > 0 {
		return 1
	}
	return 0
}

// writeOutputFile writes sorted + deduped results as plain domains or JSONL.
func writeOutputFile(cfg cli.Config, items map[string]thcapi.ResultItem) error {
	keys := make([]string, 0, len(items))
	for k := range items {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	lines := make([]string, 0, len(keys))
	for _, k := range keys {
		if cfg.JSONL {
			b, err := json.Marshal(items[k])
			if err != nil {
				return fmt.Errorf("marshal result %q: %w", k, err)
			}
			lines = append(lines, string(b))
		} else {
			lines = append(lines, k)
		}
	}
	return util.WriteLinesFile(cfg.Output, lines)
}

func validateConfig(cfg cli.Config) error {
	if cfg.Mode == cli.ModeNone {
		return errors.New("error: you must select exactly one query type: --reverse-dns/-rdns OR --subdomain/-sub OR --cname/-cn")
	}
	if cfg.Limit <= 0 {
		return errors.New("error: --results/--limit/-r must be greater than 0")
	}
	if cfg.Threads <= 0 {
		return errors.New("error: --threads must be >= 1")
	}
	if cfg.RateLimit <= 0 {
		return errors.New("error: --rate-limit/-rl must be > 0 (requests per second)")
	}
	if cfg.Timeout <= 0 {
		return errors.New("error: --timeout must be > 0")
	}
	return nil
}

func processTarget(
	ctx context.Context,
	cfg cli.Config,
	api *thcapi.Client,
	limiter *netx.RateLimiter,
	target string,
	out chan<- thcapi.ResultItem,
) error {
	// Pagination:
	// - First request uses page_state=""
	// - Next requests use page_state=previous next_page_state
	// - Stop when next_page_state == ""
	pageState := ""
	for page := 0; ; page++ {
		if page > 0 && !cfg.AllPages {
			return nil
		}

		// Global request pacing.
		if err := limiter.Wait(ctx); err != nil {
			return err
		}

		var (
			items []thcapi.ResultItem
			next  string
			hdr   thcapi.RateHeaders
			err   error
		)

		switch cfg.Mode {
		case cli.ModeReverseDNS:
			items, next, hdr, err = api.LookupReverseDNS(ctx, target, pageState, cfg.Limit)
		case cli.ModeSubdomain:
			items, next, hdr, err = api.LookupSubdomains(ctx, target, pageState, cfg.Limit)
		case cli.ModeCNAME:
			items, next, hdr, err = api.LookupCNAME(ctx, target, pageState, cfg.Limit)
		default:
			return errors.New("internal: unknown query mode")
		}
		if err != nil {
			return err
		}

		// Server-side guidance: back off before the next request when the
		// quota is running low, honoring context cancellation.
		if d := thcapi.PauseDuration(hdr); d > 0 {
			if err := sleepCtx(ctx, d); err != nil {
				return err
			}
		}

		for _, it := range items {
			select {
			case out <- it:
			case <-ctx.Done():
				return ctx.Err()
			}
		}

		if next == "" {
			return nil
		}
		pageState = next
	}
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}

// apiBaseURL returns the API base, overridable via IP_THC_BASE_URL for tests
// and for pointing the tool at a mirror.
func apiBaseURL() string {
	if v := os.Getenv("IP_THC_BASE_URL"); strings.TrimSpace(v) != "" {
		return strings.TrimRight(strings.TrimSpace(v), "/")
	}
	return "https://ip.thc.org/api/v1"
}
