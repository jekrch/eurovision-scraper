package parser

import (
	"strings"

	"github.com/jekrch/eurovision-scraper/internal/esc"
	"github.com/jekrch/eurovision-scraper/internal/htmltable"
)

// parseResults reads the per-round results tables ("Contest overview"):
// tables headed by a running-order column and a country column.
func (p *page) parseResults() {
	seen := map[esc.Round]bool{}
	for _, t := range p.tables {
		if strings.Contains(t.topSection(), "participant") ||
			strings.Contains(t.context(), "spokesperson") ||
			headerRow(t.Table, "spokesperson") >= 0 {
			continue
		}
		hdr := headerRow(t.Table, "r/o", "country")
		if hdr < 0 {
			hdr = headerRow(t.Table, "draw", "country")
		}
		if hdr < 0 {
			continue
		}
		round, ok := p.tableRound(t)
		if !ok {
			p.data.Warnf("results: cannot tell which round %q belongs to", t.caption)
			continue
		}
		if seen[round] {
			p.data.Warnf("results: ignoring additional %s table %q", round.Name(), t.caption)
			continue
		}
		seen[round] = true
		p.parseResultsTable(t.Table, hdr, round)
	}
}

func (p *page) parseResultsTable(t *htmltable.Table, hdr int, round esc.Round) {
	lbl := labels(t, 0, hdr+1)
	cols := struct{ ro, country, artist, song, points, place int }{
		ro:      column(lbl, "r/o", "draw"),
		country: column(lbl, "country"),
		artist:  column(lbl, "artist", "performer"),
		song:    column(lbl, "song"),
		points:  column(lbl, "points", "votes", "score"),
		place:   column(lbl, "place", "rank"),
	}
	n := 0
	for r := hdr + 1; r < t.NumRows(); r++ {
		cell := t.At(r, cols.country)
		if cell == nil || cell.Row != r {
			continue
		}
		cty, ok := resolveCell(cell)
		if !ok {
			if cell.Text != "" {
				p.data.Errorf("results %s: unrecognised country %q", round.Name(), cell.Text)
			}
			continue
		}
		res := esc.Result{
			Year:      p.src.Year,
			Round:     round,
			CountryID: cty.Code,
			Country:   cty.Name,
			Artist:    t.TextAt(r, cols.artist),
			Song:      songTitle(t.TextAt(r, cols.song)),
		}
		if v, ok := htmltable.Int(t.TextAt(r, cols.ro)); ok {
			res.RunningOrder = esc.Int(v)
		}
		if v, ok := htmltable.Int(t.TextAt(r, cols.points)); ok {
			res.Points = esc.Int(v)
		}
		if v, ok := htmltable.Int(t.TextAt(r, cols.place)); ok {
			res.Place = esc.Int(v)
		}
		p.data.Results = append(p.data.Results, res)
		n++
	}
	if n == 0 {
		p.data.Errorf("results %s: table has no recognisable entries", round.Name())
	}
}
