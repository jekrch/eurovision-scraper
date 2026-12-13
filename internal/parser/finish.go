package parser

import (
	"sort"
	"strings"

	"github.com/jekrch/eurovision-scraper/internal/esc"
)

// finish derives fields that depend on several tables and puts every
// dataset in a stable order.
func (p *page) finish() {
	d := p.data
	c := &d.Contest

	// A cancelled contest (2020): only the selected entries are real data.
	if p.isCancelled() {
		c.Status = esc.StatusCancelled
		p.extraParticipants = nil
	}

	p.buildVotes()

	competed := map[string]bool{}
	for _, r := range d.Results {
		competed[r.CountryID] = true
	}
	inMain := map[string]bool{}
	for _, pt := range d.Participants {
		inMain[pt.CountryID+"\x00"+pt.Song] = true
	}
	for _, pt := range p.extraParticipants {
		if competed[pt.CountryID] && !inMain[pt.CountryID+"\x00"+pt.Song] {
			d.Participants = append(d.Participants, pt)
		}
	}

	finalists := map[string]bool{}
	hasFinal := false
	for _, r := range d.Results {
		if r.Round == esc.Final {
			finalists[r.CountryID] = true
			hasFinal = true
		}
	}

	// Qualification is read off the final's line-up rather than table
	// styling, which differs from year to year.
	if hasFinal {
		for i := range d.Results {
			if r := &d.Results[i]; r.Round.IsSemi() {
				r.Qualified = esc.Bool(finalists[r.CountryID])
			}
		}
	}

	// 1956: only the winner was announced. Place it from the infobox.
	if p.winner != nil {
		placed := false
		for _, r := range d.Results {
			if r.Round == esc.Final && r.Place != nil {
				placed = true
				break
			}
		}
		if !placed {
			for i := range d.Results {
				r := &d.Results[i]
				if r.Round == esc.Final && r.CountryID == p.winner.countryID && strings.EqualFold(r.Song, p.winner.song) {
					r.Place = esc.Int(1)
				}
			}
		}
	}

	c.WinnerIDs, c.WinningArtists, c.WinningSongs = []string{}, []string{}, []string{}
	for _, r := range d.Results {
		if r.Round == esc.Final && r.Place != nil && *r.Place == 1 {
			c.WinnerIDs = append(c.WinnerIDs, r.CountryID)
			c.WinningArtists = append(c.WinningArtists, r.Artist)
			c.WinningSongs = append(c.WinningSongs, r.Song)
		}
	}

	switch {
	case c.Status == esc.StatusCancelled:
	case hasFinal:
		c.Status = esc.StatusHeld
		c.Edition = esc.Edition(c.Year)
	default:
		c.Status = esc.StatusUpcoming
	}

	sort.SliceStable(d.Results, func(i, j int) bool {
		a, b := d.Results[i], d.Results[j]
		if a.Round != b.Round {
			return a.Round.Order() < b.Round.Order()
		}
		return intOr(a.RunningOrder, 1<<30) < intOr(b.RunningOrder, 1<<30)
	})
	sort.SliceStable(d.Participants, func(i, j int) bool {
		return d.Participants[i].Country < d.Participants[j].Country
	})
}

func intOr(p *int, def int) int {
	if p == nil {
		return def
	}
	return *p
}
