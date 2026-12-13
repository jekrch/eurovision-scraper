package parser

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"

	"github.com/jekrch/eurovision-scraper/internal/country"
	"github.com/jekrch/eurovision-scraper/internal/esc"
	"github.com/jekrch/eurovision-scraper/internal/htmltable"
)

// infoboxWinner holds the "Winning song" field, used to place the winner in
// 1956 when no other placings were published.
type infoboxWinner struct {
	countryID string
	song      string
}

func (p *page) parseInfobox(box *goquery.Selection) {
	if box.Length() == 0 {
		p.data.Warnf("no infobox found")
		return
	}
	c := &p.data.Contest
	if sub := box.Find(".infobox-subheader").First(); sub.Length() > 0 {
		c.Slogan = strings.Trim(htmltable.Text(sub), `"“” `)
	}
	if strings.Contains(strings.ToLower(htmltable.Text(box)), "cancelled") {
		p.cancelled = true
	}

	box.Find("tr").Each(func(_ int, tr *goquery.Selection) {
		label := strings.ToLower(htmltable.Text(tr.ChildrenFiltered("th.infobox-label").First()))
		data := tr.ChildrenFiltered("td.infobox-data").First()
		if label == "" || data.Length() == 0 {
			return
		}
		switch {
		case label == "final":
			c.FinalDate = isoDate(htmltable.Text(data))
		case label == "semi-final 1" || label == "first semi-final":
			c.SemiFinal1Date = isoDate(htmltable.Text(data))
		case label == "semi-final 2" || label == "second semi-final":
			c.SemiFinal2Date = isoDate(htmltable.Text(data))
		case label == "semi-final":
			c.SemiFinalDate = isoDate(htmltable.Text(data))
		case label == "venue":
			lines := htmltable.Lines(data)
			if len(lines) > 0 {
				c.Venue = lines[0]
			}
			if len(lines) > 1 {
				place := lines[len(lines)-1]
				if i := strings.LastIndex(place, ","); i >= 0 {
					if cty, ok := country.Lookup(place[i+1:]); ok {
						c.HostCountryID = cty.Code
					}
					place = place[:i]
				}
				c.HostCity = strings.TrimSpace(place)
			}
		case strings.HasPrefix(label, "presenter"):
			c.Presenters = people(htmltable.Lines(data))
		case label == "host broadcaster":
			c.HostBroadcaster = strings.Join(htmltable.Lines(data), "; ")
		case label == "voting system":
			c.VotingSystem = htmltable.Text(data)
		case label == "number of entries":
			if n, ok := htmltable.Int(htmltable.Text(data)); ok {
				c.Entries = esc.Int(n)
			}
		case label == "number of finalists":
			if n, ok := htmltable.Int(htmltable.Text(data)); ok {
				c.Finalists = esc.Int(n)
			}
		case strings.HasPrefix(label, "winning song"):
			lines := htmltable.Lines(data)
			if len(lines) >= 2 {
				if cty, ok := country.Lookup(lines[0]); ok {
					p.winner = &infoboxWinner{countryID: cty.Code, song: songTitle(lines[1])}
				}
			}
		}
	})
}

var (
	reISODate  = regexp.MustCompile(`\b(\d{4}-\d{2}-\d{2})\b`)
	reLongDate = regexp.MustCompile(`\b(\d{1,2})\s+(January|February|March|April|May|June|July|August|September|October|November|December)\s+(\d{4})\b`)
)

// isoDate converts "24 May 1956 (1956-05-24)" or "12 May 2026" to
// "YYYY-MM-DD", or returns "".
func isoDate(s string) string {
	if m := reISODate.FindStringSubmatch(s); m != nil {
		return m[1]
	}
	if m := reLongDate.FindStringSubmatch(s); m != nil {
		t, err := time.Parse("2 January 2006", fmt.Sprintf("%s %s %s", m[1], m[2], m[3]))
		if err == nil {
			return t.Format("2006-01-02")
		}
	}
	return ""
}
