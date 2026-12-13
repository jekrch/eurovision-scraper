package validate

import (
	"strings"
	"testing"

	"github.com/jekrch/eurovision-scraper/internal/esc"
)

func sample() *esc.YearData {
	return &esc.YearData{
		Contest: esc.Contest{Year: 2030, Status: esc.StatusHeld, Entries: esc.Int(2), Finalists: esc.Int(2)},
		Participants: []esc.Participant{
			{Year: 2030, CountryID: "se", Country: "Sweden"},
			{Year: 2030, CountryID: "no", Country: "Norway"},
		},
		Results: []esc.Result{
			{Round: esc.Final, CountryID: "se", Country: "Sweden", RunningOrder: esc.Int(1), Points: esc.Int(12), JuryPoints: esc.Int(12), TelePoints: esc.Int(0)},
			{Round: esc.Final, CountryID: "no", Country: "Norway", RunningOrder: esc.Int(2), Points: esc.Int(10), JuryPoints: esc.Int(4), TelePoints: esc.Int(6)},
		},
		Votes: []esc.Vote{
			{Round: esc.Final, FromCountryID: "no", ToCountryID: "se", TotalPoints: 12},
			{Round: esc.Final, FromCountryID: "se", ToCountryID: "no", TotalPoints: 10},
		},
	}
}

func messages(issues []esc.Issue) string {
	var out []string
	for _, is := range issues {
		out = append(out, string(is.Severity)+": "+is.Message)
	}
	return strings.Join(out, "\n")
}

func TestCleanYear(t *testing.T) {
	if issues := Year(sample()); len(issues) != 0 {
		t.Fatalf("unexpected issues:\n%s", messages(issues))
	}
}

func TestDetectsProblems(t *testing.T) {
	d := sample()
	d.Votes[0].TotalPoints = 8                                 // scoreboard disagrees with results
	d.Results[1].JuryPoints = esc.Int(5)                       // split does not add up
	d.Results[1].RunningOrder = esc.Int(3)                     // gap in running order
	d.Participants = d.Participants[:1]                        // Norway missing
	d.Votes = append(d.Votes, esc.Vote{Round: esc.SemiFinal1}) // votes for a round without results

	got := messages(Year(d))
	for _, want := range []string{
		"Sweden has 12 points in the results table but receives 8",
		"Norway jury (5) and televote (6) points do not add up to 10",
		"running order is not 1..2",
		"Norway is in the results but not in the participants table",
		"infobox lists 2 entries but the participants table has 1",
		"Semi-final 1: voting data but no results table",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing issue %q in:\n%s", want, got)
		}
	}
}

func TestSkipsContestsNotHeld(t *testing.T) {
	d := sample()
	d.Contest.Status = esc.StatusCancelled
	d.Votes = nil
	if issues := Year(d); len(issues) != 0 {
		t.Fatalf("unexpected issues:\n%s", messages(issues))
	}
}
