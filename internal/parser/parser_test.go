package parser

import (
	"bytes"
	"compress/gzip"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/jekrch/eurovision-scraper/internal/esc"
	"github.com/jekrch/eurovision-scraper/internal/validate"
)

var update = flag.Bool("update", false, "rewrite testdata/golden.txt")

// Fixtures are minimised copies of the real articles, produced by
// internal/tools/mkfixtures. They cover every contest from 1956 to 2026.
const (
	firstFixture = 1956
	lastFixture  = 2026
)

var (
	parsedMu sync.Mutex
	parsed   = map[int]*esc.YearData{}
)

func load(t *testing.T, year int) *esc.YearData {
	t.Helper()
	parsedMu.Lock()
	defer parsedMu.Unlock()
	if d, ok := parsed[year]; ok {
		return d
	}
	f, err := os.Open(filepath.Join("testdata", fmt.Sprintf("%d.html.gz", year)))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}
	d, err := Parse(Source{Year: year, URL: fmt.Sprintf("https://en.wikipedia.org/wiki/Eurovision_Song_Contest_%d", year)}, body)
	if err != nil {
		t.Fatal(err)
	}
	d.Issues = append(d.Issues, validate.Year(d)...)
	parsed[year] = d
	return d
}

// TestEveryYearIsClean is the main regression test: every contest parses
// without a single data-quality issue, which means every scoreboard row adds
// up to its own total and every results table agrees with the scoreboard.
func TestEveryYearIsClean(t *testing.T) {
	for y := firstFixture; y <= lastFixture; y++ {
		d := load(t, y)
		for _, is := range d.Issues {
			t.Errorf("%v", is)
		}
		wantStatus := esc.StatusHeld
		if y == 2020 {
			wantStatus = esc.StatusCancelled
		}
		if d.Contest.Status != wantStatus {
			t.Errorf("%d: status %q, want %q", y, d.Contest.Status, wantStatus)
		}
		if len(d.Participants) == 0 {
			t.Errorf("%d: no participants", y)
		}
		if y != 1956 && y != 2020 && len(d.Votes) == 0 {
			t.Errorf("%d: no votes", y)
		}
		if y != 2020 && len(d.Contest.WinnerIDs) == 0 {
			t.Errorf("%d: no winner", y)
		}
		if d.Contest.FinalDate == "" || !strings.HasPrefix(d.Contest.FinalDate, fmt.Sprint(y)) {
			t.Errorf("%d: final date %q", y, d.Contest.FinalDate)
		}
		if d.Contest.HostCountryID == "" || d.Contest.HostCity == "" {
			t.Errorf("%d: host %q / %q", y, d.Contest.HostCountryID, d.Contest.HostCity)
		}
		for _, v := range d.Votes {
			if v.FromCountryID == v.ToCountryID {
				t.Errorf("%d: self vote %+v", y, v)
			}
		}
	}
}

func result(t *testing.T, d *esc.YearData, round esc.Round, countryID string) esc.Result {
	t.Helper()
	for _, r := range d.Results {
		if r.Round == round && r.CountryID == countryID {
			return r
		}
	}
	t.Fatalf("%d %s: no result for %s", d.Contest.Year, round, countryID)
	return esc.Result{}
}

func vote(t *testing.T, d *esc.YearData, round esc.Round, from, to string) esc.Vote {
	t.Helper()
	for _, v := range d.Votes {
		if v.Round == round && v.FromCountryID == from && v.ToCountryID == to {
			return v
		}
	}
	t.Fatalf("%d %s: no vote %s -> %s", d.Contest.Year, round, from, to)
	return esc.Vote{}
}

func ptr(p *int) string {
	if p == nil {
		return "nil"
	}
	return fmt.Sprint(*p)
}

func TestKnownFacts(t *testing.T) {
	t.Run("1956 two songs per country, only the winner placed", func(t *testing.T) {
		d := load(t, 1956)
		if len(d.Participants) != 14 || len(d.Results) != 14 || len(d.Votes) != 0 {
			t.Fatalf("participants=%d results=%d votes=%d", len(d.Participants), len(d.Results), len(d.Votes))
		}
		placed := 0
		for _, r := range d.Results {
			if r.Place != nil {
				placed++
				if r.CountryID != "ch" || r.Song != "Refrain" || *r.Place != 1 || *r.RunningOrder != 9 {
					t.Errorf("unexpected placing %+v", r)
				}
			}
		}
		if placed != 1 {
			t.Errorf("%d entries placed, want 1", placed)
		}
	})

	t.Run("1969 four-way tie", func(t *testing.T) {
		c := load(t, 1969).Contest
		if got := strings.Join(c.WinnerIDs, ","); got != "es,gb,nl,fr" {
			t.Errorf("winners = %s", got)
		}
	})

	t.Run("1975 scoreboard", func(t *testing.T) {
		d := load(t, 1975)
		if r := result(t, d, esc.Final, "nl"); ptr(r.Points) != "152" || ptr(r.Place) != "1" {
			t.Errorf("Netherlands = %+v", r)
		}
		v := vote(t, d, esc.Final, "il", "nl")
		if v.TotalPoints != 12 || v.JuryPoints != nil || v.TelePoints != nil {
			t.Errorf("Israel -> Netherlands = %+v", v)
		}
	})

	t.Run("1996 qualifying round", func(t *testing.T) {
		d := load(t, 1996)
		if len(d.Participants) != 30 {
			t.Errorf("participants = %d, want 30", len(d.Participants))
		}
		if r := result(t, d, esc.Qualifying, "de"); r.Qualified == nil || *r.Qualified {
			t.Errorf("Germany should have failed to qualify: %+v", r)
		}
	})

	t.Run("2004 single semi-final", func(t *testing.T) {
		d := load(t, 2004)
		if r := result(t, d, esc.SemiFinal, "ua"); r.Qualified == nil || !*r.Qualified {
			t.Errorf("Ukraine = %+v", r)
		}
	})

	t.Run("2016 split jury and televote", func(t *testing.T) {
		d := load(t, 2016)
		r := result(t, d, esc.Final, "ua")
		if ptr(r.Points) != "534" || ptr(r.JuryPoints) != "211" || ptr(r.TelePoints) != "323" || ptr(r.Place) != "1" {
			t.Errorf("Ukraine = %+v", r)
		}
	})

	t.Run("2023 televote-only semi-final with Rest of the World", func(t *testing.T) {
		d := load(t, 2023)
		r := result(t, d, esc.SemiFinal1, "fi")
		if r.JuryPoints != nil || ptr(r.TelePoints) != ptr(r.Points) {
			t.Errorf("Finland = %+v", r)
		}
		v := vote(t, d, esc.SemiFinal1, "wld", "fi")
		if v.JuryPoints != nil || v.TelePoints == nil || *v.TelePoints != v.TotalPoints {
			t.Errorf("Rest of the World -> Finland = %+v", v)
		}
		if v := vote(t, d, esc.Final, "wld", "se"); v.JuryPoints != nil {
			t.Errorf("Rest of the World has no jury: %+v", v)
		}
	})

	t.Run("2024 disqualified finalist", func(t *testing.T) {
		d := load(t, 2024)
		if r := result(t, d, esc.Final, "nl"); r.Points != nil || r.Place != nil || ptr(r.RunningOrder) != "5" {
			t.Errorf("Netherlands final = %+v", r)
		}
		if r := result(t, d, esc.SemiFinal2, "nl"); r.Qualified == nil || !*r.Qualified {
			t.Errorf("Netherlands semi = %+v", r)
		}
	})

	t.Run("2025", func(t *testing.T) {
		d := load(t, 2025)
		r := result(t, d, esc.Final, "at")
		if ptr(r.Points) != "436" || ptr(r.JuryPoints) != "258" || ptr(r.TelePoints) != "178" {
			t.Errorf("Austria = %+v", r)
		}
		c := d.Contest
		if c.Edition != 69 || c.HostCity != "Basel" || c.Slogan != "Welcome Home" || c.SemiFinal1Date != "2025-05-13" {
			t.Errorf("contest = %+v", c)
		}
	})

	t.Run("2026 semi-final juries return", func(t *testing.T) {
		d := load(t, 2026)
		r := result(t, d, esc.SemiFinal1, "md")
		if ptr(r.Points) != "208" || ptr(r.JuryPoints) != "62" || ptr(r.TelePoints) != "146" {
			t.Errorf("Moldova = %+v", r)
		}
		if c := d.Contest; strings.Join(c.WinnerIDs, ",") != "bg" || c.Edition != 70 {
			t.Errorf("contest = %+v", c)
		}
	})

	t.Run("2020 cancelled", func(t *testing.T) {
		d := load(t, 2020)
		if len(d.Results) != 0 || len(d.Votes) != 0 || d.Contest.Edition != 0 {
			t.Errorf("results=%d votes=%d edition=%d", len(d.Results), len(d.Votes), d.Contest.Edition)
		}
		if len(d.Participants) != 41 {
			t.Errorf("participants = %d, want 41", len(d.Participants))
		}
	})
}

// TestGolden pins a per-year summary so that any change in what is
// extracted shows up as a readable diff. Run with -update to accept changes.
func TestGolden(t *testing.T) {
	var b bytes.Buffer
	for y := firstFixture; y <= lastFixture; y++ {
		d := load(t, y)
		rounds := map[esc.Round]int{}
		points := map[esc.Round]int{}
		for _, r := range d.Results {
			rounds[r.Round]++
		}
		for _, v := range d.Votes {
			points[v.Round] += v.TotalPoints
		}
		fmt.Fprintf(&b, "%d %s edition=%d participants=%d winners=%s", y, d.Contest.Status, d.Contest.Edition,
			len(d.Participants), strings.Join(d.Contest.WinnerIDs, "|"))
		for _, r := range []esc.Round{esc.PreQualifying, esc.Qualifying, esc.SemiFinal, esc.SemiFinal1, esc.SemiFinal2, esc.Final} {
			if rounds[r] > 0 {
				fmt.Fprintf(&b, " %s=%d/%dpts", r, rounds[r], points[r])
			}
		}
		fmt.Fprintf(&b, " votes=%d\n", len(d.Votes))
	}
	path := filepath.Join("testdata", "golden.txt")
	if *update {
		if err := os.WriteFile(path, b.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run go test ./internal/parser -update)", err)
	}
	if !bytes.Equal(want, b.Bytes()) {
		gotLines, wantLines := strings.Split(b.String(), "\n"), strings.Split(string(want), "\n")
		for i := 0; i < max(len(gotLines), len(wantLines)); i++ {
			var g, w string
			if i < len(gotLines) {
				g = gotLines[i]
			}
			if i < len(wantLines) {
				w = wantLines[i]
			}
			if g != w {
				t.Errorf("golden mismatch:\n got: %s\nwant: %s", g, w)
			}
		}
	}
}
