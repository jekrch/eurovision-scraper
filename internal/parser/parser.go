// Package parser extracts contest data from a rendered "Eurovision Song
// Contest YYYY" Wikipedia article.
//
// Rather than hard-coding captions, column offsets or per-year branches, it
// classifies tables by their structure (which header labels they carry and
// whether a header row is made of country names) and by the article section
// they sit in. Every table is expanded into a grid that honours rowspan and
// colspan so that columns line up exactly, and scoreboards are checked
// against their own total columns as they are read.
package parser

import (
	"bytes"
	"fmt"
	"net/url"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"golang.org/x/net/html"

	"github.com/jekrch/eurovision-scraper/internal/country"
	"github.com/jekrch/eurovision-scraper/internal/esc"
	"github.com/jekrch/eurovision-scraper/internal/htmltable"
)

// Source describes the article being parsed.
type Source struct {
	Year       int
	URL        string
	RevisionID int64
}

// table is a wikitable together with the article headings it sits under.
type table struct {
	*htmltable.Table
	path    []string // heading texts, outermost first
	caption string
}

// context returns the heading path and caption as one lowercase string,
// innermost heading first, for keyword matching.
func (t *table) context() string {
	parts := []string{t.caption}
	for i := len(t.path) - 1; i >= 0; i-- {
		parts = append(parts, t.path[i])
	}
	return strings.ToLower(strings.Join(parts, " | "))
}

// topSection returns the outermost heading, lowercased.
func (t *table) topSection() string {
	if len(t.path) == 0 {
		return ""
	}
	return strings.ToLower(t.path[0])
}

type page struct {
	src    Source
	base   *url.URL
	doc    *goquery.Document
	tables []*table
	data   *esc.YearData

	boards            []*scoreboard
	extraParticipants []esc.Participant
	winner            *infoboxWinner
	cancelled         bool
}

// Parse extracts everything it can from an article. Problems that make part
// of the data unusable are recorded as issues on the result rather than
// returned as errors; an error means the document could not be read at all.
func Parse(src Source, body []byte) (*esc.YearData, error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("parse %d article: %w", src.Year, err)
	}
	root := doc.Find("#mw-content-text").First()
	if root.Length() == 0 {
		return nil, fmt.Errorf("parse %d article: no #mw-content-text element", src.Year)
	}

	p := &page{
		src: src,
		doc: doc,
		data: &esc.YearData{Contest: esc.Contest{
			Year:       src.Year,
			URL:        src.URL,
			RevisionID: src.RevisionID,
			Presenters: []string{},
		}},
	}
	p.base, _ = url.Parse(src.URL)
	p.tables = collectTables(root)

	p.parseInfobox(root.Find("table.infobox").First())
	p.parseParticipants()
	p.parseScoreboards()
	if !p.isCancelled() {
		p.parseResults()
	}
	p.finish()
	return p.data, nil
}

// isCancelled reports whether the contest was called off: the infobox says
// so and there are no scoreboards. Its "results" tables are then only the
// planned line-ups.
func (p *page) isCancelled() bool { return p.cancelled && len(p.boards) == 0 }

// collectTables walks the article in document order, tracking the current
// heading at each level, and returns every wikitable with its heading path.
// This works both for Parsoid output (headings nested in <section>s) and for
// the legacy flat layout.
func collectTables(root *goquery.Selection) []*table {
	var (
		out      []*table
		headings [6]string // h2..h6 (index 0 = h2); h1 is never used in content
	)
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			switch n.Data {
			case "h2", "h3", "h4", "h5", "h6":
				level := int(n.Data[1] - '2')
				headings[level] = htmltable.Text(goquery.NewDocumentFromNode(n).Selection)
				for i := level + 1; i < len(headings); i++ {
					headings[i] = ""
				}
				return
			case "table":
				sel := goquery.NewDocumentFromNode(n).Selection
				if sel.HasClass("wikitable") {
					var path []string
					for _, h := range headings {
						if h != "" {
							path = append(path, h)
						}
					}
					t := htmltable.Parse(sel)
					out = append(out, &table{Table: t, path: path, caption: t.Caption()})
				}
				// Never descend: nested tables are layout, not data.
				return
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	for _, n := range root.Nodes {
		walk(n)
	}
	return out
}

// resolveCell identifies the country named in a cell. Links to
// "<Country> in the Eurovision Song Contest[ YYYY]" articles are the most
// reliable signal; the visible text is the fallback.
func resolveCell(c *htmltable.Cell) (country.Country, bool) {
	if c == nil {
		return country.Country{}, false
	}
	var found country.Country
	ok := false
	c.Sel.Find("a[title]").EachWithBreak(func(_ int, a *goquery.Selection) bool {
		title, _ := a.Attr("title")
		if strings.Contains(strings.ToLower(title), "eurovision") {
			found, ok = country.Lookup(title)
		}
		return !ok
	})
	if ok {
		return found, true
	}
	return country.Lookup(c.Text)
}

// link returns the absolute URL of the first article link in a cell, ignoring
// red links, citations and in-page anchors.
func (p *page) link(c *htmltable.Cell) string {
	if c == nil {
		return ""
	}
	var out string
	htmltable.Clean(c.Sel).Find("a[href]").EachWithBreak(func(_ int, a *goquery.Selection) bool {
		href, _ := a.Attr("href")
		if a.HasClass("new") || strings.HasPrefix(href, "#") || strings.Contains(href, "redlink=1") || strings.Contains(href, "action=edit") {
			return true
		}
		u, err := url.Parse(href)
		if err != nil {
			return true
		}
		if p.base != nil {
			u = p.base.ResolveReference(u)
		}
		if !strings.Contains(u.Path, "/wiki/") || isNamespaced(u.Path) {
			return true
		}
		u.Fragment = ""
		out = u.String()
		return false
	})
	return out
}

// isNamespaced reports whether a /wiki/ path points into a non-article
// namespace such as File: or Help:.
func isNamespaced(path string) bool {
	name := path[strings.LastIndex(path, "/wiki/")+len("/wiki/"):]
	if i := strings.Index(name, ":"); i > 0 {
		switch strings.ToLower(name[:i]) {
		case "file", "image", "help", "wikipedia", "template", "category", "special", "portal", "talk":
			return true
		}
	}
	return false
}

// labels returns, for each grid column, the distinct header texts found in
// rows [from, to), joined with " / ", lowercased.
func labels(t *htmltable.Table, from, to int) []string {
	out := make([]string, t.NumCols())
	for c := 0; c < t.NumCols(); c++ {
		var parts []string
		var last *htmltable.Cell
		for r := from; r < to; r++ {
			cell := t.At(r, c)
			if cell == nil || cell == last || cell.Text == "" {
				continue
			}
			last = cell
			parts = append(parts, strings.ToLower(cell.Text))
		}
		out[c] = strings.Join(parts, " / ")
	}
	return out
}

// headerRow returns the index of the first row (within the first few rows)
// whose header cells include every required keyword, or -1.
func headerRow(t *htmltable.Table, required ...string) int {
	for r := 0; r < t.NumRows() && r < 6; r++ {
		var row []string
		for c := 0; c < t.NumCols(); c++ {
			if cell := t.At(r, c); cell != nil && cell.Header {
				row = append(row, strings.ToLower(cell.Text))
			}
		}
		joined := strings.Join(row, " | ")
		all := true
		for _, kw := range required {
			if !strings.Contains(joined, kw) {
				all = false
				break
			}
		}
		if all && len(row) > 0 {
			return r
		}
	}
	return -1
}

// column returns the first column whose label matches any of the keywords,
// or -1.
func column(labels []string, keywords ...string) int {
	for c, l := range labels {
		for _, kw := range keywords {
			if strings.Contains(l, kw) {
				return c
			}
		}
	}
	return -1
}
