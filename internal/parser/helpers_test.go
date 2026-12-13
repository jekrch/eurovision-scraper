package parser

import (
	"strings"
	"testing"

	"github.com/jekrch/eurovision-scraper/internal/esc"
)

func TestRoundOf(t *testing.T) {
	tests := []struct {
		frags []string
		want  esc.Round
		ok    bool
	}{
		{[]string{"Semi-final 1", "Detailed voting results"}, esc.SemiFinal1, true},
		{[]string{"Detailed jury voting results of semi-final 2"}, esc.SemiFinal2, true},
		{[]string{"Results of the first semi-final of the Eurovision Song Contest 2021"}, esc.SemiFinal1, true},
		{[]string{"Second semi-final of the Eurovision Song Contest 2025"}, esc.SemiFinal2, true},
		{[]string{"Semi-final", "Contest overview"}, esc.SemiFinal, true},
		{[]string{"Final", "Contest overview"}, esc.Final, true},
		{[]string{"Detailed voting results of the final"}, esc.Final, true},
		{[]string{"Qualifying round"}, esc.Qualifying, true},
		{[]string{"12 points", "Semi-final 2"}, esc.SemiFinal2, true},
		{[]string{"Detailed voting results of the Eurovision Song Contest 1975", "Detailed voting results"}, "", false},
	}
	for _, tt := range tests {
		got, ok := roundOf(tt.frags...)
		if got != tt.want || ok != tt.ok {
			t.Errorf("roundOf(%q) = %q, %v; want %q, %v", tt.frags, got, ok, tt.want, tt.ok)
		}
	}
}

func TestSongTitle(t *testing.T) {
	for in, want := range map[string]string{
		`"Refrain"`:                      "Refrain",
		`"Qélé, Qélé" (Քելե Քելե)`:       "Qélé, Qélé",
		`“Euphoria”`:                     "Euphoria",
		`"Ooh Aah... Just a Little Bit"`: "Ooh Aah... Just a Little Bit",
		`Unquoted`:                       "Unquoted",
	} {
		if got := songTitle(in); got != want {
			t.Errorf("songTitle(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSplitListAndPeople(t *testing.T) {
	if got := strings.Join(splitList([]string{"English, Armenian", "French and Italian", "—"}), "|"); got != "English|Armenian|French|Italian" {
		t.Errorf("splitList = %q", got)
	}
	if got := strings.Join(people([]string{"Harry Belafonte, Jr.", "A; B", "N/A"}), "|"); got != "Harry Belafonte, Jr.|A|B" {
		t.Errorf("people = %q", got)
	}
}

func TestIsoDate(t *testing.T) {
	for in, want := range map[string]string{
		"24 May 1956 (1956-05-24)": "1956-05-24",
		"12 May 2026":              "2026-05-12",
		"16 May 2020 (cancelled)":  "2020-05-16",
		"TBA":                      "",
	} {
		if got := isoDate(in); got != want {
			t.Errorf("isoDate(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestClassifySource(t *testing.T) {
	for in, want := range map[string]voteSource{
		"Detailed jury voting results of the final jury vote":  jury,
		"Detailed televoting results of semi-final 1 televote": tele,
		"Detailed voting results televoting vote":              tele,
		"Detailed voting results of the final":                 combined,
	} {
		if got := classifySource(in); got != want {
			t.Errorf("classifySource(%q) = %v, want %v", in, got, want)
		}
	}
}

// A synthetic scoreboard exercising the parts real articles rarely combine:
// a recipient in a <td>, a split header, a self-vote cell and a row that
// does not add up.
func TestScoreboardSynthetic(t *testing.T) {
	html := `<html><body><div id="mw-content-text">
	<section><div class="mw-heading"><h2>Detailed voting results</h2></div>
	<section><div class="mw-heading"><h3>Final</h3></div>
	<table class="wikitable"><caption>Detailed jury voting results of the final</caption>
	<tr><td colspan="2" rowspan="2">Voting procedure used</td><th rowspan="2">Total score</th><th rowspan="2">Jury score</th><th colspan="3">Jury vote</th></tr>
	<tr><th>Sweden</th><th>Norway</th><th>Denmark</th></tr>
	<tr><th rowspan="3">Contestants</th><td>Sweden</td><td>30</td><td>22</td><td></td><td>12</td><td>10</td></tr>
	<tr><td>Norway</td><td>9</td><td>9</td><td>8</td><td></td><td>1</td></tr>
	<tr><td>Denmark</td><td>5</td><td>5</td><td>4</td><td>X</td><td></td></tr>
	</table></section></section></div></body></html>`
	d, err := Parse(Source{Year: 2030}, []byte(html))
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Votes) != 6 {
		t.Fatalf("votes = %d, want 6: %+v", len(d.Votes), d.Votes)
	}
	for _, v := range d.Votes {
		if v.JuryPoints == nil || v.TelePoints != nil || *v.JuryPoints != v.TotalPoints {
			t.Errorf("vote %+v: want jury-only points", v)
		}
	}
	var mismatch bool
	for _, is := range d.Issues {
		if strings.Contains(is.Message, "Denmark add up to 4 but the table says 5") {
			mismatch = true
		}
	}
	if !mismatch {
		t.Errorf("expected a row-sum error, got %v", d.Issues)
	}
}
