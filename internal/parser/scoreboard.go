package parser

import (
	"sort"
	"strings"

	"github.com/jekrch/eurovision-scraper/internal/country"
	"github.com/jekrch/eurovision-scraper/internal/esc"
	"github.com/jekrch/eurovision-scraper/internal/htmltable"
)

// voteSource distinguishes the sets of points a scoreboard reports.
type voteSource int

const (
	combined voteSource = iota // one set per voter (all contests up to 2015)
	jury
	tele
)

func (s voteSource) String() string {
	return [...]string{"combined", "jury", "televote"}[s]
}

// scoreboard is one "Detailed voting results" grid.
type scoreboard struct {
	round      esc.Round
	source     voteSource
	caption    string
	voters     []string                  // in column order
	recipients []string                  // in row order
	points     map[string]map[string]int // recipient -> voter -> points
}

// minCountryHeaders is how many country names a header row needs before the
// table is treated as a scoreboard.
const minCountryHeaders = 3

// parseScoreboards finds every scoreboard in the article.
func (p *page) parseScoreboards() {
	for _, t := range p.tables {
		if sb := p.readScoreboard(t); sb != nil {
			p.boards = append(p.boards, sb)
		}
	}
}

func (p *page) readScoreboard(t *table) *scoreboard {
	g := t.Table

	// 1. The voter row: the header row with the most country names.
	voterRow, best := -1, 0
	for r := 0; r < g.NumRows() && r < 8; r++ {
		n := 0
		for c := 0; c < g.NumCols(); c++ {
			cell := g.At(r, c)
			if cell == nil || !cell.Header || cell.Col != c || cell.Cols != 1 {
				continue
			}
			if _, ok := resolveCell(cell); ok {
				n++
			}
		}
		if n > best {
			voterRow, best = r, n
		}
	}
	if best < minCountryHeaders {
		return nil
	}

	voterCols := map[int]string{}
	firstVoter := g.NumCols()
	var voters []string
	for c := 0; c < g.NumCols(); c++ {
		cell := g.At(voterRow, c)
		if cell == nil || !cell.Header || cell.Col != c || cell.Cols != 1 {
			continue
		}
		if cty, ok := resolveCell(cell); ok {
			voterCols[c] = cty.Code
			voters = append(voters, cty.Code)
			firstVoter = min(firstVoter, c)
		}
	}

	// 2. The recipient column: left of the voters, mostly country names.
	recipCol, bestRecip := -1, 0
	for c := 0; c < firstVoter; c++ {
		n := 0
		for r := voterRow + 1; r < g.NumRows(); r++ {
			if cell := g.At(r, c); cell != nil && cell.Row == r && cell.Col == c {
				if _, ok := resolveCell(cell); ok {
					n++
				}
			}
		}
		if n > bestRecip {
			recipCol, bestRecip = c, n
		}
	}
	if recipCol < 0 || bestRecip < 2 {
		return nil
	}

	round, ok := p.tableRound(t)
	if !ok {
		p.data.Warnf("scoreboard %q: cannot tell which round it belongs to", t.caption)
		return nil
	}

	// 3. Summary columns between the recipient and the first voter.
	lbl := labels(g, 0, voterRow+1)
	totalCol, juryCol, teleCol := -1, -1, -1
	for c := recipCol + 1; c < firstVoter; c++ {
		switch l := lbl[c]; {
		case strings.Contains(l, "jury"):
			juryCol = c
		case strings.Contains(l, "televot") || strings.Contains(l, "televote"):
			teleCol = c
		case strings.Contains(l, "total") || strings.Contains(l, "score") || strings.Contains(l, "points"):
			totalCol = c
		}
	}

	// 4. Which set of points the grid holds: from the caption or the header
	// spanning the voter columns ("Jury vote", "Televote").
	group := ""
	if voterRow > 0 {
		group = labels(g, 0, voterRow)[firstVoter]
	}
	sb := &scoreboard{
		round:   round,
		source:  classifySource(t.caption + " " + group),
		caption: t.caption,
		voters:  voters,
		points:  map[string]map[string]int{},
	}
	if sb.source == combined && p.src.Year >= 2016 {
		// 2023–2025 semi-finals were decided by televote alone and their
		// single grid is unlabelled; the "Rest of the World" column gives it
		// away.
		for _, v := range voters {
			if v == country.RestOfWorld {
				sb.source = tele
			}
		}
		if sb.source == combined {
			p.data.Warnf("scoreboard %q: cannot tell whether it holds jury or televote points; treating as combined", t.caption)
		}
	}

	// 5. The grid itself.
	check := totalCol
	switch sb.source {
	case jury:
		check = juryCol
	case tele:
		check = teleCol
	}
	for r := voterRow + 1; r < g.NumRows(); r++ {
		cell := g.At(r, recipCol)
		if cell == nil || cell.Row != r {
			continue
		}
		recip, ok := resolveCell(cell)
		if !ok {
			continue
		}
		if _, dup := sb.points[recip.Code]; dup {
			p.data.Errorf("scoreboard %s (%s): %s appears twice", round.Name(), sb.source, recip.Name)
			continue
		}
		row := map[string]int{}
		sum := 0
		for c, voter := range voterCols {
			if voter == recip.Code {
				continue // countries cannot vote for themselves
			}
			txt := g.TextAt(r, c)
			v, ok := htmltable.Int(txt)
			if !ok {
				if txt != "" && !isPlaceholder(txt) && !strings.EqualFold(txt, "x") {
					p.data.Warnf("scoreboard %s (%s): unreadable points %q from %s to %s", round.Name(), sb.source, txt, voter, recip.Code)
				}
				v = 0
			}
			row[voter] = v
			sum += v
		}
		if want, ok := htmltable.Int(g.TextAt(r, check)); ok && check >= 0 && want != sum {
			p.data.Errorf("scoreboard %s (%s): points to %s add up to %d but the table says %d", round.Name(), sb.source, recip.Name, sum, want)
		}
		sb.points[recip.Code] = row
		sb.recipients = append(sb.recipients, recip.Code)
	}
	if len(sb.recipients) == 0 {
		return nil
	}
	return sb
}

func classifySource(s string) voteSource {
	s = strings.ToLower(s)
	hasJury := strings.Contains(s, "jury")
	hasTele := strings.Contains(s, "televot") || strings.Contains(s, "tele-vot")
	switch {
	case hasJury && !hasTele:
		return jury
	case hasTele && !hasJury:
		return tele
	}
	return combined
}

// buildVotes merges the scoreboards of each round into one row per
// (voter, recipient) pair.
func (p *page) buildVotes() {
	type key struct {
		round    esc.Round
		from, to string
	}
	byRound := map[esc.Round]map[voteSource]*scoreboard{}
	for _, sb := range p.boards {
		if byRound[sb.round] == nil {
			byRound[sb.round] = map[voteSource]*scoreboard{}
		}
		if prev := byRound[sb.round][sb.source]; prev != nil {
			p.data.Warnf("scoreboard %s (%s): ignoring duplicate table %q", sb.round.Name(), sb.source, sb.caption)
			continue
		}
		byRound[sb.round][sb.source] = sb
	}

	for round, boards := range byRound {
		if boards[combined] != nil && (boards[jury] != nil || boards[tele] != nil) {
			p.data.Warnf("scoreboard %s: both combined and split tables found; using the combined one", round.Name())
			delete(boards, jury)
			delete(boards, tele)
		}
		pairs := map[key]*esc.Vote{}
		var order []key
		for _, src := range []voteSource{combined, jury, tele} {
			sb := boards[src]
			if sb == nil {
				continue
			}
			for _, to := range sb.recipients {
				for _, from := range sb.voters {
					if from == to {
						continue
					}
					k := key{round, from, to}
					v := pairs[k]
					if v == nil {
						v = &esc.Vote{Year: p.src.Year, Round: round, FromCountryID: from, ToCountryID: to}
						pairs[k] = v
						order = append(order, k)
					}
					pts := sb.points[to][from]
					switch src {
					case combined:
						v.TotalPoints = pts
					case jury:
						v.JuryPoints = esc.Int(pts)
					case tele:
						v.TelePoints = esc.Int(pts)
					}
				}
			}
		}
		for _, k := range order {
			v := pairs[k]
			if boards[combined] == nil {
				if v.JuryPoints != nil {
					v.TotalPoints += *v.JuryPoints
				}
				if v.TelePoints != nil {
					v.TotalPoints += *v.TelePoints
				}
			}
			p.data.Votes = append(p.data.Votes, *v)
		}

		// Per-entry jury and televote scores for the results table.
		if boards[jury] != nil || boards[tele] != nil {
			for i := range p.data.Results {
				res := &p.data.Results[i]
				if res.Round != round {
					continue
				}
				if sb := boards[jury]; sb != nil {
					if row, ok := sb.points[res.CountryID]; ok {
						res.JuryPoints = esc.Int(sum(row))
					}
				}
				if sb := boards[tele]; sb != nil {
					if row, ok := sb.points[res.CountryID]; ok {
						res.TelePoints = esc.Int(sum(row))
					}
				}
			}
		}
	}

	sort.SliceStable(p.data.Votes, func(i, j int) bool {
		a, b := p.data.Votes[i], p.data.Votes[j]
		if a.Round != b.Round {
			return a.Round.Order() < b.Round.Order()
		}
		if a.FromCountryID != b.FromCountryID {
			return a.FromCountryID < b.FromCountryID
		}
		return a.ToCountryID < b.ToCountryID
	})
}

func sum(m map[string]int) int {
	n := 0
	for _, v := range m {
		n += v
	}
	return n
}
