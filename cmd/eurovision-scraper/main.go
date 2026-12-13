// Command eurovision-scraper collects Eurovision Song Contest data (contests,
// participants, results and detailed votes) from English Wikipedia.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"strings"
	"syscall"
	"text/tabwriter"
	"time"

	"github.com/jekrch/eurovision-scraper/internal/country"
	"github.com/jekrch/eurovision-scraper/internal/esc"
	"github.com/jekrch/eurovision-scraper/internal/export"
	"github.com/jekrch/eurovision-scraper/internal/parser"
	"github.com/jekrch/eurovision-scraper/internal/validate"
	"github.com/jekrch/eurovision-scraper/internal/wiki"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = ""

func appVersion() string {
	if version != "" {
		return version
	}
	// "go install ...@v2.1.0" records the release tag; local builds record
	// a pseudo-version, which is not useful to report.
	if bi, ok := debug.ReadBuildInfo(); ok && releaseTag.MatchString(bi.Main.Version) {
		return bi.Main.Version
	}
	return "dev"
}

var releaseTag = regexp.MustCompile(`^v\d+\.\d+\.\d+$`)

const defaultUserAgentFmt = "eurovision-scraper/%s (+https://github.com/jekrch/eurovision-scraper)"

// Exit codes.
const (
	exitOK     = 0
	exitFailed = 1 // runtime failure, or data issues with -strict
	exitUsage  = 2
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	os.Exit(run(ctx, os.Args[1:], os.Stdout, os.Stderr))
}

const usage = `eurovision-scraper collects Eurovision Song Contest data from Wikipedia.

Usage:
  eurovision-scraper <command> [flags]

Commands:
  scrape      Fetch contest articles and write contests, participants,
              results and votes datasets
  countries   List the country codes used in the output
  version     Print the version

Run "eurovision-scraper scrape -h" for scrape flags.
`

func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return exitUsage
	}
	switch args[0] {
	case "scrape":
		return runScrape(ctx, args[1:], stdout, stderr)
	case "countries":
		w := tabwriter.NewWriter(stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintln(w, "CODE\tNAME")
		for _, c := range country.All() {
			fmt.Fprintf(w, "%s\t%s\n", c.Code, c.Name)
		}
		_ = w.Flush()
		return exitOK
	case "version", "-version", "--version":
		fmt.Fprintln(stdout, appVersion())
		return exitOK
	case "help", "-h", "-help", "--help":
		fmt.Fprint(stdout, usage)
		return exitOK
	default:
		fmt.Fprintf(stderr, "unknown command %q\n\n%s", args[0], usage)
		return exitUsage
	}
}

type scrapeOptions struct {
	years         string
	out           string
	formats       string
	cacheDir      string
	noCache       bool
	maxAge        time.Duration
	offline       bool
	delay         time.Duration
	userAgent     string
	strict        bool
	skipZeroVotes bool
	verbose       bool
	quiet         bool
}

func defaultCacheDir() string {
	if dir, err := os.UserCacheDir(); err == nil {
		return filepath.Join(dir, "eurovision-scraper")
	}
	return ".cache"
}

func runScrape(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	now := time.Now().UTC()
	var o scrapeOptions
	fs := flag.NewFlagSet("scrape", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&o.years, "years", "all", `years to scrape, e.g. "2025", "1956-1999", "2016-", "2004,2008-2010" or "all"`)
	fs.StringVar(&o.out, "out", "data", "output directory")
	fs.StringVar(&o.formats, "format", "csv", `output formats: "csv", "json" or "csv,json"`)
	fs.StringVar(&o.cacheDir, "cache-dir", defaultCacheDir(), "directory for cached articles")
	fs.BoolVar(&o.noCache, "no-cache", false, "do not read or write the article cache")
	fs.DurationVar(&o.maxAge, "max-age", 24*time.Hour, "refetch cached articles older than this (0 = never refetch)")
	fs.BoolVar(&o.offline, "offline", false, "use only cached articles; never touch the network")
	fs.DurationVar(&o.delay, "delay", time.Second, "minimum delay between requests to Wikipedia")
	fs.StringVar(&o.userAgent, "user-agent", envOr("EUROVISION_SCRAPER_USER_AGENT", fmt.Sprintf(defaultUserAgentFmt, appVersion())),
		"User-Agent header sent to Wikipedia (also $EUROVISION_SCRAPER_USER_AGENT)")
	fs.BoolVar(&o.strict, "strict", false, "exit with status 1 if any data-quality errors are found")
	fs.BoolVar(&o.skipZeroVotes, "skip-zero-votes", false, "omit (voter, recipient) pairs that exchanged no points")
	fs.BoolVar(&o.verbose, "v", false, "verbose logging")
	fs.BoolVar(&o.quiet, "q", false, "only log warnings and errors")
	fs.Usage = func() {
		fmt.Fprintf(stderr, "Usage: eurovision-scraper scrape [flags]\n\nFlags:\n")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitOK
		}
		return exitUsage
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "unexpected arguments: %s\n", strings.Join(fs.Args(), " "))
		return exitUsage
	}
	years, err := parseYears(o.years, now.Year())
	if err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return exitUsage
	}
	formats, err := export.ParseFormats(o.formats)
	if err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return exitUsage
	}
	if o.offline && o.noCache {
		fmt.Fprintln(stderr, "error: -offline needs the cache; drop -no-cache")
		return exitUsage
	}

	level := slog.LevelInfo
	switch {
	case o.verbose:
		level = slog.LevelDebug
	case o.quiet:
		level = slog.LevelWarn
	}
	log := slog.New(slog.NewTextHandler(stderr, &slog.HandlerOptions{Level: level}))

	client := wiki.NewClient(o.userAgent)
	client.Delay = o.delay
	client.MaxAge = o.maxAge
	client.Offline = o.offline
	client.Logger = log
	if !o.noCache {
		cache, err := wiki.NewCache(o.cacheDir)
		if err != nil {
			log.Error("cannot use cache", "err", err)
			return exitFailed
		}
		client.Cache = cache
	}

	var (
		bundle export.Bundle
		pages  []export.SourcePage
		issues []esc.Issue
	)
	explicit := o.years != "all" && o.years != ""
	for _, year := range years {
		title := fmt.Sprintf("Eurovision Song Contest %d", year)
		page, err := client.Fetch(ctx, title)
		switch {
		case errors.Is(err, wiki.ErrNotFound) && year >= now.Year() && !explicit:
			log.Info("no article yet; skipping", "year", year)
			continue
		case err != nil:
			if ctx.Err() != nil {
				log.Error("interrupted")
				return exitFailed
			}
			log.Error("fetch failed", "year", year, "err", err)
			return exitFailed
		}

		data, err := parser.Parse(parser.Source{Year: year, URL: page.URL, RevisionID: page.RevisionID}, page.HTML)
		if err != nil {
			log.Error("parse failed", "year", year, "err", err)
			return exitFailed
		}
		data.Issues = append(data.Issues, validate.Year(data)...)
		if o.skipZeroVotes {
			kept := data.Votes[:0]
			for _, v := range data.Votes {
				if v.TotalPoints != 0 {
					kept = append(kept, v)
				}
			}
			data.Votes = kept
		}
		for _, is := range data.Issues {
			if is.Severity == esc.SeverityError {
				log.Warn("data error", "year", year, "msg", is.Message)
			} else {
				log.Debug("data warning", "year", year, "msg", is.Message)
			}
		}
		log.Info("parsed", "year", year, "status", data.Contest.Status,
			"participants", len(data.Participants), "results", len(data.Results), "votes", len(data.Votes), "issues", len(data.Issues))

		bundle.Add(data)
		issues = append(issues, data.Issues...)
		pages = append(pages, export.SourcePage{Year: year, URL: page.URL, RevisionID: page.RevisionID, FetchedAt: page.FetchedAt})
	}
	if len(bundle.Contests) == 0 {
		log.Error("nothing scraped")
		return exitFailed
	}

	written, err := export.Write(o.out, &bundle, formats)
	if err != nil {
		log.Error("write failed", "err", err)
		return exitFailed
	}
	m := export.NewManifest(appVersion(), &bundle)
	m.Pages = pages
	m.Issues = append(m.Issues, issues...)
	path, err := export.WriteManifest(o.out, m)
	if err != nil {
		log.Error("write failed", "err", err)
		return exitFailed
	}
	written = append(written, path)

	nErr, nWarn := 0, 0
	for _, is := range issues {
		if is.Severity == esc.SeverityError {
			nErr++
		} else {
			nWarn++
		}
	}
	fmt.Fprintf(stdout, "Scraped %d contests: %d participants, %d results, %d votes.\n",
		len(bundle.Contests), len(bundle.Participants), len(bundle.Results), len(bundle.Votes))
	fmt.Fprintf(stdout, "Data issues: %d errors, %d warnings (details in %s).\n", nErr, nWarn, path)
	for _, w := range written {
		fmt.Fprintln(stdout, "  wrote", w)
	}
	if o.strict && nErr > 0 {
		return exitFailed
	}
	return exitOK
}

func envOr(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}
