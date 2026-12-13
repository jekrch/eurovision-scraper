package parser

import (
	"regexp"
	"strings"

	"github.com/jekrch/eurovision-scraper/internal/esc"
)

var (
	rePreQualifying = regexp.MustCompile(`kvalifikacija|pre-?qualif`)
	reQualifying    = regexp.MustCompile(`qualifying round|qualification round`)
	reSemi1         = regexp.MustCompile(`semi-?\s?final\s*(1|one)\b|first semi-?\s?final`)
	reSemi2         = regexp.MustCompile(`semi-?\s?final\s*(2|two)\b|second semi-?\s?final`)
	reSemi          = regexp.MustCompile(`semi-?\s?final`)
	reFinal         = regexp.MustCompile(`\bfinal\b`)
)

// roundOf infers the round from text fragments ordered from most to least
// specific (innermost heading first). The first fragment that names a round
// wins, so a "Semi-final 1" heading overrides a generic caption.
func roundOf(fragments ...string) (esc.Round, bool) {
	for _, f := range fragments {
		f = strings.ToLower(f)
		switch {
		case rePreQualifying.MatchString(f):
			return esc.PreQualifying, true
		case reQualifying.MatchString(f):
			return esc.Qualifying, true
		case reSemi1.MatchString(f):
			return esc.SemiFinal1, true
		case reSemi2.MatchString(f):
			return esc.SemiFinal2, true
		case reSemi.MatchString(f):
			return esc.SemiFinal, true
		case reFinal.MatchString(f):
			return esc.Final, true
		}
	}
	return "", false
}

// tableRound infers a table's round from its headings and caption. Before
// 2004 every contest was a single show, so unlabelled tables are the final.
func (p *page) tableRound(t *table) (esc.Round, bool) {
	frags := make([]string, 0, len(t.path)+1)
	for i := len(t.path) - 1; i >= 0; i-- {
		frags = append(frags, t.path[i])
	}
	// The caption is consulted after the innermost heading but before outer
	// headings, which are too generic ("Contest overview").
	if len(frags) > 0 {
		frags = append([]string{frags[0], t.caption}, frags[1:]...)
	} else {
		frags = append(frags, t.caption)
	}
	if r, ok := roundOf(frags...); ok {
		return r, true
	}
	if p.src.Year < 2004 {
		return esc.Final, true
	}
	return "", false
}
