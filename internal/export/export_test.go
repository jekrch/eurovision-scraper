package export

import (
	"encoding/csv"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jekrch/eurovision-scraper/internal/esc"
)

func bundle() *Bundle {
	var b Bundle
	b.Add(&esc.YearData{
		Contest: esc.Contest{Year: 1969, Edition: 14, Status: esc.StatusHeld, Presenters: []string{"Laurita Valenzuela"},
			WinnerIDs: []string{"es", "gb"}, WinningArtists: []string{"Salomé", "Lulu"}, WinningSongs: []string{"Vivo cantando", "Boom Bang-a-Bang"}},
		Participants: []esc.Participant{{Year: 1969, CountryID: "gb", Country: "United Kingdom", Artist: "Lulu", Song: "Boom Bang-a-Bang",
			Languages: []string{"English"}, Songwriters: []string{"Alan Moorhouse", "Peter Warne"}, Conductors: []string{}}},
		Results: []esc.Result{{Year: 1969, Round: esc.Final, RunningOrder: esc.Int(1), CountryID: "gb", Country: "United Kingdom",
			Artist: "Lulu", Song: "Boom Bang-a-Bang", Points: esc.Int(18), Place: esc.Int(1)}},
		Votes: []esc.Vote{
			{Year: 1969, Round: esc.Final, FromCountryID: "se", ToCountryID: "gb", TotalPoints: 1},
			{Year: 2016, Round: esc.Final, FromCountryID: "se", ToCountryID: "ua", TotalPoints: 12, JuryPoints: esc.Int(12), TelePoints: esc.Int(0)},
		},
	})
	return &b
}

func readCSV(t *testing.T, path string) [][]string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func TestWriteCSV(t *testing.T) {
	dir := t.TempDir()
	written, err := Write(dir, bundle(), []Format{CSV})
	if err != nil {
		t.Fatal(err)
	}
	if len(written) != 4 {
		t.Fatalf("written = %v", written)
	}

	votes := readCSV(t, filepath.Join(dir, "votes.csv"))
	if got := strings.Join(votes[0], ","); got != "year,round,from_country_id,to_country_id,total_points,tele_points,jury_points" {
		t.Errorf("votes header = %s", got)
	}
	// Unknown splits are empty; known zeros are "0".
	if got := strings.Join(votes[1], ","); got != "1969,f,se,gb,1,," {
		t.Errorf("combined vote = %s", got)
	}
	if got := strings.Join(votes[2], ","); got != "2016,f,se,ua,12,0,12" {
		t.Errorf("split vote = %s", got)
	}

	contests := readCSV(t, filepath.Join(dir, "contests.csv"))
	if contests[1][16] != "es|gb" || contests[1][18] != "Vivo cantando|Boom Bang-a-Bang" {
		t.Errorf("contest row = %v", contests[1])
	}
	parts := readCSV(t, filepath.Join(dir, "participants.csv"))
	if parts[1][9] != "Alan Moorhouse|Peter Warne" || parts[1][10] != "" {
		t.Errorf("participant row = %v", parts[1])
	}
}

func TestWriteJSON(t *testing.T) {
	dir := t.TempDir()
	if _, err := Write(dir, bundle(), []Format{JSON}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "votes.json"))
	if err != nil {
		t.Fatal(err)
	}
	if lines := strings.Count(string(raw), "\n"); lines != 4 {
		t.Errorf("want one object per line, got %d lines:\n%s", lines, raw)
	}
	var votes []map[string]any
	if err := json.Unmarshal(raw, &votes); err != nil {
		t.Fatal(err)
	}
	if votes[0]["jury_points"] != nil || votes[1]["jury_points"] != float64(12) {
		t.Errorf("votes = %v", votes)
	}
	raw, _ = os.ReadFile(filepath.Join(dir, "participants.json"))
	if !strings.Contains(string(raw), `"conductors":[]`) {
		t.Errorf("empty lists should be [] not null: %s", raw)
	}
}

func TestParseFormats(t *testing.T) {
	f, err := ParseFormats("json, CSV,json")
	if err != nil || len(f) != 2 || f[0] != JSON || f[1] != CSV {
		t.Fatalf("got %v, %v", f, err)
	}
	if _, err := ParseFormats("xml"); err == nil {
		t.Fatal("expected error")
	}
	if _, err := ParseFormats(""); err == nil {
		t.Fatal("expected error")
	}
}

func TestManifest(t *testing.T) {
	dir := t.TempDir()
	m := NewManifest("v2.0.0", bundle())
	path, err := WriteManifest(dir, m)
	if err != nil {
		t.Fatal(err)
	}
	var got Manifest
	raw, _ := os.ReadFile(path)
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got.Counts["votes"] != 2 || got.Version != "v2.0.0" || got.Issues == nil {
		t.Errorf("manifest = %+v", got)
	}
}
