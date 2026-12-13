package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jekrch/eurovision-scraper/internal/wiki"
)

func TestParseYears(t *testing.T) {
	tests := []struct {
		spec string
		want []int
	}{
		{"2025", []int{2025}},
		{"2019-2021", []int{2019, 2020, 2021}},
		{"2004, 2008-2009,2004", []int{2004, 2008, 2009}},
		{"2025-", []int{2025, 2026}},
		{"-1957", []int{1956, 1957}},
	}
	for _, tt := range tests {
		got, err := parseYears(tt.spec, 2026)
		if err != nil || !slices.Equal(got, tt.want) {
			t.Errorf("parseYears(%q) = %v, %v; want %v", tt.spec, got, err, tt.want)
		}
	}
	all, err := parseYears("all", 2026)
	if err != nil || len(all) != 71 || all[0] != 1956 || all[70] != 2026 {
		t.Errorf("parseYears(all) = %d years, %v", len(all), err)
	}
	for _, bad := range []string{"1955", "2020-2019", "abc", "2030", ","} {
		if _, err := parseYears(bad, 2026); err == nil {
			t.Errorf("parseYears(%q): expected error", bad)
		}
	}
}

// seedCache fills an article cache from the parser fixtures so the CLI can
// run end to end without network access.
func seedCache(t *testing.T, years ...int) string {
	t.Helper()
	dir := t.TempDir()
	cache, err := wiki.NewCache(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, y := range years {
		f, err := os.Open(filepath.Join("..", "..", "internal", "parser", "testdata", fmt.Sprintf("%d.html.gz", y)))
		if err != nil {
			t.Fatal(err)
		}
		zr, err := gzip.NewReader(f)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(zr)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		title := fmt.Sprintf("Eurovision Song Contest %d", y)
		err = cache.Put(&wiki.Page{Title: title, URL: "https://en.wikipedia.org/wiki/" + strings.ReplaceAll(title, " ", "_"),
			RevisionID: wiki.RevisionID(body), FetchedAt: time.Now().UTC(), HTML: body})
		if err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestScrapeOffline(t *testing.T) {
	cache := seedCache(t, 2016, 2025)
	out := filepath.Join(t.TempDir(), "data")
	var stdout, stderr bytes.Buffer
	code := run(context.Background(), []string{"scrape", "-offline", "-cache-dir", cache, "-out", out,
		"-years", "2016,2025", "-format", "csv,json", "-strict", "-q"}, &stdout, &stderr)
	if code != exitOK {
		t.Fatalf("exit %d\nstdout: %s\nstderr: %s", code, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "Scraped 2 contests") || !strings.Contains(stdout.String(), "0 errors, 0 warnings") {
		t.Errorf("stdout = %s", stdout.String())
	}
	for _, name := range []string{"contests", "participants", "results", "votes"} {
		for _, ext := range []string{"csv", "json"} {
			if _, err := os.Stat(filepath.Join(out, name+"."+ext)); err != nil {
				t.Error(err)
			}
		}
	}
	manifest, err := os.ReadFile(filepath.Join(out, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(manifest), `"revision_id"`) {
		t.Errorf("manifest lacks provenance: %s", manifest)
	}
}

func TestScrapeOfflineMissingPage(t *testing.T) {
	cache := seedCache(t, 2025)
	var stdout, stderr bytes.Buffer
	code := run(context.Background(), []string{"scrape", "-offline", "-cache-dir", cache, "-out", t.TempDir(), "-years", "2024"}, &stdout, &stderr)
	if code != exitFailed || !strings.Contains(stderr.String(), "not in cache") {
		t.Fatalf("exit %d, stderr: %s", code, stderr.String())
	}
}

func TestSkipZeroVotes(t *testing.T) {
	cache := seedCache(t, 2025)
	out := t.TempDir()
	var stdout, stderr bytes.Buffer
	if code := run(context.Background(), []string{"scrape", "-offline", "-cache-dir", cache, "-out", out, "-years", "2025", "-skip-zero-votes", "-q"}, &stdout, &stderr); code != exitOK {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	raw, _ := os.ReadFile(filepath.Join(out, "votes.csv"))
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n")[1:] {
		if strings.Split(line, ",")[4] == "0" {
			t.Fatalf("zero vote kept: %s", line)
		}
	}
}

func TestUsageErrors(t *testing.T) {
	for _, args := range [][]string{
		nil,
		{"bogus"},
		{"scrape", "-years", "1900"},
		{"scrape", "-format", "xml"},
		{"scrape", "-offline", "-no-cache"},
		{"scrape", "extra"},
	} {
		var stdout, stderr bytes.Buffer
		if code := run(context.Background(), args, &stdout, &stderr); code != exitUsage {
			t.Errorf("run(%q) = %d, want %d", args, code, exitUsage)
		}
	}
}

func TestCountriesAndVersion(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run(context.Background(), []string{"countries"}, &stdout, &stderr); code != exitOK || !strings.Contains(stdout.String(), "wld") {
		t.Errorf("countries: %d %s", code, stdout.String())
	}
	stdout.Reset()
	if code := run(context.Background(), []string{"version"}, &stdout, &stderr); code != exitOK || strings.TrimSpace(stdout.String()) == "" {
		t.Errorf("version: %d %q", code, stdout.String())
	}
}
