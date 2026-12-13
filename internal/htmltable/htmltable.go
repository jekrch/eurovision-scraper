// Package htmltable expands HTML tables into a rectangular grid, applying
// rowspan and colspan the way a browser would, so that columns can be
// addressed by position or header label regardless of how the source markup
// merges cells.
package htmltable

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

// Upper bounds that keep malformed span attributes from exploding the grid.
const (
	maxColspan = 200
	maxRowspan = 500
)

// Cell is one source <td> or <th>. A cell that spans several grid slots is
// shared by all of them.
type Cell struct {
	Header bool               // true for <th>
	Text   string             // cleaned visible text, see Text
	Sel    *goquery.Selection // the source element
	Row    int                // grid row of the top-left slot
	Col    int                // grid column of the top-left slot
	Rows   int                // effective rowspan
	Cols   int                // effective colspan
}

// Table is a rectangular grid of cells. Slots not covered by any source cell
// (ragged rows) are nil.
type Table struct {
	Sel  *goquery.Selection
	Grid [][]*Cell
}

// Parse expands the given <table> element. Rows belonging to nested tables
// are ignored.
func Parse(table *goquery.Selection) *Table {
	t := &Table{Sel: table}
	rows := table.ChildrenFiltered("tr").AddSelection(table.ChildrenFiltered("thead,tbody,tfoot").ChildrenFiltered("tr"))

	// occupied[r] maps column -> cell for slots claimed by earlier rowspans.
	var occupied []map[int]*Cell
	ensure := func(r int) {
		for len(occupied) <= r {
			occupied = append(occupied, map[int]*Cell{})
		}
	}

	rowIdx := 0
	rows.Each(func(_ int, tr *goquery.Selection) {
		ensure(rowIdx)
		col := 0
		tr.ChildrenFiltered("td,th").Each(func(_ int, sel *goquery.Selection) {
			for occupied[rowIdx][col] != nil {
				col++
			}
			c := &Cell{
				Header: goquery.NodeName(sel) == "th",
				Text:   Text(sel),
				Sel:    sel,
				Row:    rowIdx,
				Col:    col,
				Rows:   spanAttr(sel, "rowspan", maxRowspan),
				Cols:   spanAttr(sel, "colspan", maxColspan),
			}
			for dr := 0; dr < c.Rows; dr++ {
				ensure(rowIdx + dr)
				for dc := 0; dc < c.Cols; dc++ {
					occupied[rowIdx+dr][col+dc] = c
				}
			}
			col += c.Cols
		})
		rowIdx++
	})

	// Rowspans that run past the last <tr> are truncated, as in browsers.
	width := 0
	for r := 0; r < rowIdx; r++ {
		for c := range occupied[r] {
			if c+1 > width {
				width = c + 1
			}
		}
	}
	t.Grid = make([][]*Cell, rowIdx)
	for r := 0; r < rowIdx; r++ {
		t.Grid[r] = make([]*Cell, width)
		for c, cell := range occupied[r] {
			t.Grid[r][c] = cell
		}
	}
	return t
}

func spanAttr(sel *goquery.Selection, name string, limit int) int {
	v, ok := sel.Attr(name)
	if !ok {
		return 1
	}
	n, err := strconv.Atoi(strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(v), ";")))
	if err != nil || n < 1 {
		return 1
	}
	if n > limit {
		return limit
	}
	return n
}

// NumRows reports the number of grid rows.
func (t *Table) NumRows() int { return len(t.Grid) }

// NumCols reports the grid width.
func (t *Table) NumCols() int {
	if len(t.Grid) == 0 {
		return 0
	}
	return len(t.Grid[0])
}

// At returns the cell covering slot (r, c), or nil.
func (t *Table) At(r, c int) *Cell {
	if r < 0 || r >= len(t.Grid) || c < 0 || c >= len(t.Grid[r]) {
		return nil
	}
	return t.Grid[r][c]
}

// TextAt returns the text of the cell covering slot (r, c), or "".
func (t *Table) TextAt(r, c int) string {
	if cell := t.At(r, c); cell != nil {
		return cell.Text
	}
	return ""
}

// IsOrigin reports whether slot (r, c) is the top-left slot of its cell.
func (t *Table) IsOrigin(r, c int) bool {
	cell := t.At(r, c)
	return cell != nil && cell.Row == r && cell.Col == c
}

// Caption returns the cleaned text of the table caption.
func (t *Table) Caption() string {
	return Text(t.Sel.ChildrenFiltered("caption").First())
}

// noise matches elements whose text is never part of a cell's visible value:
// footnote and citation markers, inline styles, hidden sort keys, and so on.
const noise = "sup.reference, sup.mw-ref, sup.noprint, style, script, link, .sortkey, .mw-empty-elt, .noprint, [style*='display:none'], [style*='display: none']"

var (
	spaceRun        = regexp.MustCompile(`\s+`)
	bracketFootnote = regexp.MustCompile(`\[(?:[a-zA-Z]{1,3}|\d{1,3}|note \d+|nb \d+|citation needed)\]`)
)

// Text returns the visible text of an element with citation markers, hidden
// elements and inline styles removed, non-breaking spaces normalised and
// whitespace collapsed. <br> and list items become single spaces.
func Text(sel *goquery.Selection) string {
	if sel == nil || sel.Length() == 0 {
		return ""
	}
	c := Clean(sel)
	c.Find("br").ReplaceWithHtml(" ")
	c.Find("li").Each(func(_ int, s *goquery.Selection) { s.AppendHtml(" ") })
	return clean(c.Text())
}

// Lines is like Text but returns one entry per line, splitting on <br>,
// list items and block elements. Empty lines are dropped.
func Lines(sel *goquery.Selection) []string {
	if sel == nil || sel.Length() == 0 {
		return nil
	}
	c := Clean(sel)
	c.Find("br").ReplaceWithHtml("\n")
	c.Find("li, p, div").Each(func(_ int, s *goquery.Selection) {
		s.AppendHtml("\n")
	})
	var out []string
	for _, line := range strings.Split(c.Text(), "\n") {
		if line = clean(line); line != "" {
			out = append(out, line)
		}
	}
	return out
}

// Clean returns a detached copy of sel with noise elements removed.
func Clean(sel *goquery.Selection) *goquery.Selection {
	c := sel.First().Clone()
	c.Find(noise).Remove()
	return c
}

func clean(s string) string {
	s = strings.ReplaceAll(s, "\u00a0", " ")
	s = strings.ReplaceAll(s, "\u200b", "")
	s = bracketFootnote.ReplaceAllString(s, "")
	return strings.TrimSpace(spaceRun.ReplaceAllString(s, " "))
}

var leadingInt = regexp.MustCompile(`^[=≈~]?\s*([\-−]?\d+)(?:[^\d.,].*)?$`)

// Int parses a cell that starts with an integer ("12", "15[c]", "12 ‡",
// "=3"). Blank cells, placeholders such as "—", "X" or "N/A", decimals and
// text that merely contains a number return ok=false.
func Int(s string) (int, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	m := leadingInt.FindStringSubmatch(s)
	if m == nil {
		return 0, false
	}
	n, err := strconv.Atoi(strings.Replace(m[1], "−", "-", 1))
	if err != nil {
		return 0, false
	}
	return n, true
}
