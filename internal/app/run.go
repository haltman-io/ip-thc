package app

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"sort"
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
		Debug:        cfg.Debug,
		DebugPrinter: util.Eprintf,
	})
	if err != nil {
		util.Eprintln("error: failed to build HTTP client: " + err.Error())
		return 2
	}

	api := thcapi.NewClient(thcapi.ClientOptions{
		BaseURL:    "https://ip.thc.org/api/v1",
		HTTP:       httpClient,
		UserAgent:  cfg.UserAgent,
		Debug:      cfg.Debug,
		DebugPrint: util.Eprintf,
	})

	limiter := netx.NewRateLimiter(cfg.RateLimit)
	defer limiter.Stop()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	type job struct{ target string }

	jobs := make(chan job)
	results := make(chan string, 4096)
	errs := make(chan error, cfg.Threads)

	workerCount := cfg.Threads
	if workerCount < 1 {
		workerCount = 1
	}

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
					errs <- fmt.Errorf("target %q: %w", j.target, err)
				}
			}
		}(i + 1)
	}

	go func() {
		for _, t := range targets {
			jobs <- job{target: t}
		}
		close(jobs)

		wg.Wait()
		close(results)
		close(errs)
	}()

	// Collect output only if user asked to save it.
	var set *util.StringSet
	if cfg.Output != "" {
		set = util.NewStringSet()
	}

	for r := range results {
		// Silent mode means: print only raw results (one per line). No additional formatting.
		util.Println(r)
		if set != nil {
			set.Add(r)
		}
	}

	var hadErr bool
	for e := range errs {
		if e == nil {
			continue
		}
		hadErr = true
		// Errors always go to STDERR.
		util.Eprintln("error: " + e.Error())
	}

	if cfg.Output != "" && set != nil {
		lines := set.Items()
		sort.Strings(lines)
		if err := util.WriteLinesFile(cfg.Output, lines); err != nil {
			util.Eprintln("error: failed to write output file: " + err.Error())
			return 2
		}
		if cfg.Debug {
			util.Eprintf("[DBG] wrote %d unique results to %s\n", len(lines), cfg.Output)
		}
	}

	if hadErr {
		return 1
	}
	return 0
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
	out chan<- string,
) error {
	// Pagination:
	// - First request uses page_state=""
	// - Next requests use page_state=previous next_page_state
	// - Stop when next_page_state == ""
	pageState := ""
	first := true

	for {
		if !first && !cfg.AllPages {
			return nil
		}
		first = false

		// Global request pacing.
		if err := limiter.Wait(ctx); err != nil {
			return err
		}

		var (
			items         []string
			nextPageState string
			hdr           thcapi.RateHeaders
			err           error
		)

		switch cfg.Mode {
		case cli.ModeReverseDNS:
			items, nextPageState, hdr, err = api.LookupReverseDNS(ctx, target, pageState, cfg.Limit)
		case cli.ModeSubdomain:
			items, nextPageState, hdr, err = api.LookupSubdomains(ctx, target, pageState, cfg.Limit)
		case cli.ModeCNAME:
			items, nextPageState, hdr, err = api.LookupCNAME(ctx, target, pageState, cfg.Limit)
		default:
			return errors.New("internal: unknown query mode")
		}
		if err != nil {
			return err
		}

		// Server-side guidance: if remaining < 5, pause silently for 15 seconds.
		if hdr.RemainingValid && hdr.Remaining < 5 {
			time.Sleep(15 * time.Second)
		}

		for _, it := range items {
			out <- it
		}

		if nextPageState == "" {
			return nil
		}
		pageState = nextPageState
	}
}
