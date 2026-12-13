// Package country resolves the many spellings of Eurovision participant names
// found on Wikipedia ("Czech Republic", "Czechia", "F.Y.R. Macedonia",
// "Bosnia & Herzegovina", "Türkiye", ...) to stable lowercase codes.
//
// Codes are ISO 3166-1 alpha-2 where one exists. Historical states use their
// former ISO codes (yu = Yugoslavia, cs = Serbia and Montenegro) and the
// aggregated online vote from non-participating countries uses "wld".
package country

import (
	"regexp"
	"sort"
	"strings"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

// Country is a Eurovision participant (or pseudo-participant such as the
// "Rest of the World" televote).
type Country struct {
	Code string // stable lowercase identifier, e.g. "se"
	Name string // canonical English name, e.g. "Sweden"
}

// RestOfWorld is the code used for the aggregated online vote cast by
// viewers in non-participating countries (introduced in 2023).
const RestOfWorld = "wld"

type entry struct {
	code    string
	name    string
	aliases []string
}

var table = []entry{
	{"al", "Albania", nil},
	{"ad", "Andorra", nil},
	{"am", "Armenia", nil},
	{"au", "Australia", nil},
	{"at", "Austria", nil},
	{"az", "Azerbaijan", nil},
	{"by", "Belarus", nil},
	{"be", "Belgium", nil},
	{"ba", "Bosnia and Herzegovina", []string{"Bosnia & Herzegovina", "Bosnia-Herzegovina", "Bosnia"}},
	{"bg", "Bulgaria", nil},
	{"hr", "Croatia", nil},
	{"cy", "Cyprus", nil},
	{"cz", "Czechia", []string{"Czech Republic"}},
	{"dk", "Denmark", nil},
	{"ee", "Estonia", nil},
	{"fi", "Finland", nil},
	{"fr", "France", nil},
	{"ge", "Georgia", nil},
	{"de", "Germany", []string{"West Germany", "FR Germany"}},
	{"gr", "Greece", nil},
	{"hu", "Hungary", nil},
	{"is", "Iceland", nil},
	{"ie", "Ireland", nil},
	{"il", "Israel", nil},
	{"it", "Italy", nil},
	{"lv", "Latvia", nil},
	{"lb", "Lebanon", nil},
	{"li", "Liechtenstein", nil},
	{"lt", "Lithuania", nil},
	{"lu", "Luxembourg", nil},
	{"mt", "Malta", nil},
	{"md", "Moldova", nil},
	{"mc", "Monaco", nil},
	{"me", "Montenegro", nil},
	{"ma", "Morocco", nil},
	{"nl", "Netherlands", []string{"Holland"}},
	{"mk", "North Macedonia", []string{"Macedonia", "FYR Macedonia", "F.Y.R. Macedonia", "Former Yugoslav Republic of Macedonia"}},
	{"no", "Norway", nil},
	{"pl", "Poland", nil},
	{"pt", "Portugal", nil},
	{"ro", "Romania", nil},
	{"ru", "Russia", nil},
	{"sm", "San Marino", nil},
	{"rs", "Serbia", nil},
	{"cs", "Serbia and Montenegro", []string{"Serbia & Montenegro"}},
	{"sk", "Slovakia", nil},
	{"si", "Slovenia", nil},
	{"es", "Spain", nil},
	{"se", "Sweden", nil},
	{"ch", "Switzerland", nil},
	{"tn", "Tunisia", nil},
	{"tr", "Turkey", []string{"Türkiye", "Turkiye"}},
	{"ua", "Ukraine", nil},
	{"gb", "United Kingdom", []string{"UK", "Great Britain"}},
	{"yu", "Yugoslavia", nil},
	{RestOfWorld, "Rest of the World", []string{"Rest of World", "RoW"}},
}

var (
	byKey  = map[string]Country{}
	byCode = map[string]Country{}
)

func init() {
	for _, e := range table {
		c := Country{Code: e.code, Name: e.name}
		byCode[e.code] = c
		byKey[normalize(e.name)] = c
		for _, a := range e.aliases {
			byKey[normalize(a)] = c
		}
	}
}

var (
	// "Sweden in the Eurovision Song Contest 2008" -> "Sweden"
	eurovisionArticle = regexp.MustCompile(`(?i)^(.+?)\s+in\s+the\s+eurovision\s+song\s+contest(\s+\d{4})?$`)
	bracketed         = regexp.MustCompile(`\[[^\]]*\]|\([^)]*\)`)
	nonLetters        = regexp.MustCompile(`[^a-z&]+`)
)

var stripMarks = transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)

// normalize reduces a display name to a lookup key: lowercase ASCII letters
// separated by single spaces, with diacritics, footnote markers, bracketed
// notes and a leading "the" removed.
func normalize(s string) string {
	s = bracketed.ReplaceAllString(s, " ")
	if folded, _, err := transform.String(stripMarks, s); err == nil {
		s = folded
	}
	s = strings.ToLower(s)
	s = strings.ReplaceAll(s, "&", " and ")
	s = strings.TrimSpace(nonLetters.ReplaceAllString(s, " "))
	s = strings.TrimPrefix(s, "the ")
	return s
}

// Lookup resolves a country name as it appears on Wikipedia. It tolerates
// footnote markers ("Sweden ‡", "Italy[a]"), diacritics, alternative and
// historical names, and article titles such as
// "Sweden in the Eurovision Song Contest 2008".
func Lookup(name string) (Country, bool) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Country{}, false
	}
	if m := eurovisionArticle.FindStringSubmatch(name); m != nil {
		name = m[1]
	}
	c, ok := byKey[normalize(name)]
	return c, ok
}

// ByCode returns the country with the given code.
func ByCode(code string) (Country, bool) {
	c, ok := byCode[strings.ToLower(code)]
	return c, ok
}

// All returns every known country sorted by code.
func All() []Country {
	out := make([]Country, 0, len(byCode))
	for _, c := range byCode {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Code < out[j].Code })
	return out
}
