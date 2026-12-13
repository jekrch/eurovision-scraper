package parser

import (
	"regexp"
	"strings"

	"github.com/jekrch/eurovision-scraper/internal/esc"
	"github.com/jekrch/eurovision-scraper/internal/htmltable"
)

// parseParticipants reads the participants tables in the top-level
// "Participants" section: tables whose header names a country, an artist and
// a song. The first is the main list. Later ones (entries eliminated in the
// 1996 qualifying round, or in the separate 1993 pre-selection) are held back
// and kept only for countries that competed in a round of the contest; see
// finish. Subsection tables ("Other countries") are ignored.
func (p *page) parseParticipants() {
	var found []*table
	var hdrs []int
	for _, t := range p.tables {
		if !strings.Contains(t.topSection(), "participant") || len(t.path) > 1 {
			continue
		}
		if r := headerRow(t.Table, "country", "artist", "song"); r >= 0 {
			found, hdrs = append(found, t), append(hdrs, r)
		}
	}
	if len(found) == 0 {
		// Fall back to a captioned participants table anywhere in the article.
		for _, t := range p.tables {
			if !strings.Contains(strings.ToLower(t.caption), "participants") {
				continue
			}
			if r := headerRow(t.Table, "country", "artist", "song"); r >= 0 {
				found, hdrs = append(found, t), append(hdrs, r)
				break
			}
		}
	}
	if len(found) == 0 {
		p.data.Warnf("no participants table found")
		return
	}
	for i, t := range found {
		entries := p.readParticipants(t.Table, hdrs[i])
		if i == 0 {
			p.data.Participants = append(p.data.Participants, entries...)
			if len(entries) == 0 {
				p.data.Errorf("participants table has no recognisable entries")
			}
		} else {
			p.extraParticipants = append(p.extraParticipants, entries...)
		}
	}
}

func (p *page) readParticipants(t *htmltable.Table, hdr int) []esc.Participant {
	lbl := labels(t, 0, hdr+1)
	cols := struct{ country, broadcaster, artist, song, language, writers, conductor int }{
		country:     column(lbl, "country"),
		broadcaster: column(lbl, "broadcaster"),
		artist:      column(lbl, "artist", "performer"),
		song:        column(lbl, "song"),
		language:    column(lbl, "language"),
		writers:     column(lbl, "songwriter", "composer", "writer"),
		conductor:   column(lbl, "conductor"),
	}

	var out []esc.Participant
	for r := hdr + 1; r < t.NumRows(); r++ {
		songCell := t.At(r, cols.song)
		// One entry per song; a song cell spanning several rows (or a ragged
		// row without one) does not start a new entry.
		if songCell == nil || songCell.Row != r || songCell.Text == "" {
			continue
		}
		cty, ok := resolveCell(t.At(r, cols.country))
		if !ok {
			if txt := t.TextAt(r, cols.country); txt != "" {
				p.data.Errorf("participants: unrecognised country %q", txt)
			}
			continue
		}
		out = append(out, esc.Participant{
			Year:        p.src.Year,
			CountryID:   cty.Code,
			Country:     cty.Name,
			Broadcaster: t.TextAt(r, cols.broadcaster),
			Artist:      t.TextAt(r, cols.artist),
			ArtistURL:   p.link(t.At(r, cols.artist)),
			Song:        songTitle(songCell.Text),
			SongURL:     p.link(songCell),
			Languages:   splitList(cellLines(t.At(r, cols.language))),
			Songwriters: people(cellLines(t.At(r, cols.writers))),
			Conductors:  people(cellLines(t.At(r, cols.conductor))),
		})
	}
	return out
}

func cellLines(c *htmltable.Cell) []string {
	if c == nil {
		return nil
	}
	return htmltable.Lines(c.Sel)
}

var quoted = regexp.MustCompile(`^["“”„«»]+(.+?)["“”„«»]+`)

// songTitle extracts the title from a cell such as
// `"Qélé, Qélé" (Քելե Քելե)`; text outside the quotes is a transliteration
// or translation and is dropped.
func songTitle(s string) string {
	s = strings.TrimSpace(s)
	if m := quoted.FindStringSubmatch(s); m != nil {
		return strings.TrimSpace(m[1])
	}
	return strings.Trim(s, `"“”„ `)
}

var listSep = regexp.MustCompile(`\s*(?:,|;|/|\band\b)\s*`)

// splitList splits "English, Armenian" or "French and Italian" into
// separate values.
func splitList(lines []string) []string {
	out := []string{}
	for _, l := range lines {
		for _, v := range listSep.Split(l, -1) {
			if v = strings.TrimSpace(v); v != "" && !isPlaceholder(v) {
				out = append(out, v)
			}
		}
	}
	return out
}

// people normalises a list of names, one per line. Lines are only split
// further on semicolons, since names themselves may contain commas
// ("Harry Belafonte, Jr.").
func people(lines []string) []string {
	out := []string{}
	for _, l := range lines {
		for _, v := range strings.Split(l, ";") {
			if v = strings.TrimSpace(v); v != "" && !isPlaceholder(v) {
				out = append(out, v)
			}
		}
	}
	return out
}

func isPlaceholder(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "—", "–", "-", "n/a", "none", "no conductor", "?", "tba", "tbd", "unknown":
		return true
	}
	return false
}
