// Package esc defines the Eurovision Song Contest data model produced by the
// scraper.
package esc

import "fmt"

// Round identifies a show within a contest year. The short codes match the
// ones used by downstream consumers (eurovision-ranker).
type Round string

const (
	Final         Round = "f"   // grand final
	SemiFinal     Round = "sf"  // the single semi-final of 2004–2007
	SemiFinal1    Round = "sf1" // first semi-final (2008–)
	SemiFinal2    Round = "sf2" // second semi-final (2008–)
	Qualifying    Round = "q"   // the audio-only pre-qualifying round of 1996
	PreQualifying Round = "pq"  // Kvalifikacija za Millstreet (1993)
)

// Order sorts rounds chronologically within a year.
func (r Round) Order() int {
	switch r {
	case PreQualifying:
		return 0
	case Qualifying:
		return 1
	case SemiFinal, SemiFinal1:
		return 2
	case SemiFinal2:
		return 3
	case Final:
		return 4
	}
	return 9
}

// Name returns a human-readable round name.
func (r Round) Name() string {
	switch r {
	case Final:
		return "Final"
	case SemiFinal:
		return "Semi-final"
	case SemiFinal1:
		return "Semi-final 1"
	case SemiFinal2:
		return "Semi-final 2"
	case Qualifying:
		return "Qualifying round"
	case PreQualifying:
		return "Pre-qualifying round"
	}
	return string(r)
}

// IsSemi reports whether the round feeds qualifiers into the final.
func (r Round) IsSemi() bool { return r != Final && r != "" }

// Contest status values.
const (
	StatusHeld      = "held"
	StatusCancelled = "cancelled"
	StatusUpcoming  = "upcoming"
)

// Contest is one edition of the contest, mostly taken from the article
// infobox.
type Contest struct {
	Year            int      `json:"year"`
	Edition         int      `json:"edition,omitempty"` // 1-based count of contests held; 0 if not held
	Status          string   `json:"status"`
	HostCountryID   string   `json:"host_country_id,omitempty"`
	HostCity        string   `json:"host_city,omitempty"`
	Venue           string   `json:"venue,omitempty"`
	SemiFinalDate   string   `json:"sf_date,omitempty"`  // ISO 8601
	SemiFinal1Date  string   `json:"sf1_date,omitempty"` // ISO 8601
	SemiFinal2Date  string   `json:"sf2_date,omitempty"` // ISO 8601
	FinalDate       string   `json:"final_date,omitempty"`
	Slogan          string   `json:"slogan,omitempty"`
	Presenters      []string `json:"presenters"`
	HostBroadcaster string   `json:"host_broadcaster,omitempty"`
	VotingSystem    string   `json:"voting_system,omitempty"`
	Entries         *int     `json:"entries"`
	Finalists       *int     `json:"finalists"`
	WinnerIDs       []string `json:"winner_country_ids"` // several in 1969
	WinningArtists  []string `json:"winning_artists"`
	WinningSongs    []string `json:"winning_songs"`
	URL             string   `json:"url"`
	RevisionID      int64    `json:"revision_id"`
}

// Participant is one competing entry as listed in the article's participants
// table.
type Participant struct {
	Year        int      `json:"year"`
	CountryID   string   `json:"country_id"`
	Country     string   `json:"country"`
	Broadcaster string   `json:"broadcaster,omitempty"`
	Artist      string   `json:"artist"`
	ArtistURL   string   `json:"artist_url,omitempty"`
	Song        string   `json:"song"`
	SongURL     string   `json:"song_url,omitempty"`
	Languages   []string `json:"languages"`
	Songwriters []string `json:"songwriters"`
	Conductors  []string `json:"conductors"`
}

// Result is an entry's placing in one round.
type Result struct {
	Year         int    `json:"year"`
	Round        Round  `json:"round"`
	RunningOrder *int   `json:"running_order"`
	CountryID    string `json:"country_id"`
	Country      string `json:"country"`
	Artist       string `json:"artist"`
	Song         string `json:"song"`
	Points       *int   `json:"points"`
	Place        *int   `json:"place"`
	JuryPoints   *int   `json:"jury_points"` // only where juries and televoters were scored separately (2016–)
	TelePoints   *int   `json:"tele_points"`
	Qualified    *bool  `json:"qualified"` // semi-finals only
}

// Vote is the points one country awarded another in one round.
//
// TotalPoints is always set. JuryPoints and TelePoints are set only when the
// article reports the two sets separately: they are nil for the combined
// scoreboards used up to 2015 and for a set the voter did not cast (for
// example the jury of the "Rest of the World", or semi-final juries in
// 2023–2025).
type Vote struct {
	Year          int    `json:"year"`
	Round         Round  `json:"round"`
	FromCountryID string `json:"from_country_id"`
	ToCountryID   string `json:"to_country_id"`
	TotalPoints   int    `json:"total_points"`
	TelePoints    *int   `json:"tele_points"`
	JuryPoints    *int   `json:"jury_points"`
}

// Severity of a data-quality issue.
type Severity string

const (
	SeverityError   Severity = "error"   // data is known to be wrong or missing
	SeverityWarning Severity = "warning" // data is unusual and worth a look
)

// Issue is a data-quality problem found while parsing or validating.
type Issue struct {
	Year     int      `json:"year"`
	Severity Severity `json:"severity"`
	Message  string   `json:"message"`
}

func (i Issue) String() string { return fmt.Sprintf("%d %s: %s", i.Year, i.Severity, i.Message) }

// YearData is everything extracted from one contest article.
type YearData struct {
	Contest      Contest       `json:"contest"`
	Participants []Participant `json:"participants"`
	Results      []Result      `json:"results"`
	Votes        []Vote        `json:"votes"`
	Issues       []Issue       `json:"issues"`
}

// Errorf records an error-level issue.
func (d *YearData) Errorf(format string, args ...any) {
	d.Issues = append(d.Issues, Issue{Year: d.Contest.Year, Severity: SeverityError, Message: fmt.Sprintf(format, args...)})
}

// Warnf records a warning-level issue.
func (d *YearData) Warnf(format string, args ...any) {
	d.Issues = append(d.Issues, Issue{Year: d.Contest.Year, Severity: SeverityWarning, Message: fmt.Sprintf(format, args...)})
}

// Edition returns the 1-based edition number of the contest held in year
// (the cancelled 2020 contest is not counted), or 0 for 2020 and years
// before 1956.
func Edition(year int) int {
	switch {
	case year < 1956 || year == 2020:
		return 0
	case year > 2020:
		return year - 1956
	default:
		return year - 1955
	}
}

// Int returns a pointer to n.
func Int(n int) *int { return &n }

// Bool returns a pointer to b.
func Bool(b bool) *bool { return &b }
