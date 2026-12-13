// Package validate cross-checks the datasets extracted from one contest
// article. The parser already verifies each scoreboard against its own total
// column; these checks compare tables with each other, which catches a wrong
// round assignment, a missed table, or a results table that disagrees with
// the scoreboard.
package validate

import (
	"fmt"
	"sort"

	"github.com/jekrch/eurovision-scraper/internal/esc"
)

// Year validates one year's data and returns the issues found. It does not
// modify d.
func Year(d *esc.YearData) []esc.Issue {
	v := &validator{year: d.Contest.Year}
	if d.Contest.Status != esc.StatusHeld {
		return nil
	}
	v.resultsAgainstVotes(d)
	v.runningOrders(d)
	v.participants(d)
	return v.issues
}

type validator struct {
	year   int
	issues []esc.Issue
}

func (v *validator) errorf(format string, args ...any) {
	v.issues = append(v.issues, esc.Issue{Year: v.year, Severity: esc.SeverityError, Message: fmt.Sprintf(format, args...)})
}

func (v *validator) warnf(format string, args ...any) {
	v.issues = append(v.issues, esc.Issue{Year: v.year, Severity: esc.SeverityWarning, Message: fmt.Sprintf(format, args...)})
}

// resultsAgainstVotes checks that the points in each results table equal the
// points received according to the scoreboard, and that the split jury and
// televote scores add up.
func (v *validator) resultsAgainstVotes(d *esc.YearData) {
	received := map[esc.Round]map[string]int{}
	for _, vote := range d.Votes {
		if received[vote.Round] == nil {
			received[vote.Round] = map[string]int{}
		}
		received[vote.Round][vote.ToCountryID] += vote.TotalPoints
	}

	rounds := map[esc.Round]bool{}
	for _, r := range d.Results {
		rounds[r.Round] = true
	}
	for _, round := range sortedRounds(rounds) {
		got, haveVotes := received[round]
		if !haveVotes {
			// 1956 published no scoreboard; every later contest did.
			if v.year > 1956 && round != esc.PreQualifying {
				v.errorf("%s: results but no voting data", round.Name())
			}
			continue
		}
		for _, r := range d.Results {
			if r.Round != round || r.Points == nil {
				continue
			}
			if got[r.CountryID] != *r.Points {
				v.errorf("%s: %s has %d points in the results table but receives %d in the scoreboard", round.Name(), r.Country, *r.Points, got[r.CountryID])
			}
			if r.JuryPoints != nil && r.TelePoints != nil && *r.JuryPoints+*r.TelePoints != *r.Points {
				v.errorf("%s: %s jury (%d) and televote (%d) points do not add up to %d", round.Name(), r.Country, *r.JuryPoints, *r.TelePoints, *r.Points)
			}
		}
	}
	for round := range received {
		if !rounds[round] {
			v.errorf("%s: voting data but no results table", round.Name())
		}
	}
}

// runningOrders checks that each round's running order is 1..n without gaps
// or repeats.
func (v *validator) runningOrders(d *esc.YearData) {
	byRound := map[esc.Round][]int{}
	for _, r := range d.Results {
		if r.RunningOrder != nil {
			byRound[r.Round] = append(byRound[r.Round], *r.RunningOrder)
		}
	}
	for round, ros := range byRound {
		sort.Ints(ros)
		for i, ro := range ros {
			if ro != i+1 {
				v.warnf("%s: running order is not 1..%d (found %v)", round.Name(), len(ros), ros)
				break
			}
		}
	}
}

// participants checks the participants table against the infobox entry
// count and the results tables.
func (v *validator) participants(d *esc.YearData) {
	if n := d.Contest.Entries; n != nil && *n != len(d.Participants) {
		v.warnf("infobox lists %d entries but the participants table has %d", *n, len(d.Participants))
	}
	entered := map[string]bool{}
	for _, p := range d.Participants {
		entered[p.CountryID] = true
	}
	for _, r := range d.Results {
		if r.Round != esc.PreQualifying && !entered[r.CountryID] {
			v.errorf("%s: %s is in the results but not in the participants table", r.Round.Name(), r.Country)
		}
	}
	if f := d.Contest.Finalists; f != nil {
		n := 0
		for _, r := range d.Results {
			// Entries without points kept their running-order slot but did
			// not perform (Netherlands, disqualified in 2024).
			if r.Round == esc.Final && r.Points != nil {
				n++
			}
		}
		if n != *f {
			v.warnf("infobox lists %d finalists but the final has %d entries", *f, n)
		}
	}
}

func sortedRounds(m map[esc.Round]bool) []esc.Round {
	out := make([]esc.Round, 0, len(m))
	for r := range m {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Order() < out[j].Order() })
	return out
}
