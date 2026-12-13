// Package export writes the scraped datasets to disk as CSV and/or JSON.
package export

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/jekrch/eurovision-scraper/internal/esc"
)

// ListSeparator joins multi-valued fields (languages, songwriters, ...) in
// CSV output. JSON output uses real arrays.
const ListSeparator = "|"

// Bundle is the full output of a run.
type Bundle struct {
	Contests     []esc.Contest
	Participants []esc.Participant
	Results      []esc.Result
	Votes        []esc.Vote
}

// Add appends one year's data.
func (b *Bundle) Add(d *esc.YearData) {
	b.Contests = append(b.Contests, d.Contest)
	b.Participants = append(b.Participants, d.Participants...)
	b.Results = append(b.Results, d.Results...)
	b.Votes = append(b.Votes, d.Votes...)
}

// Format is an output format.
type Format string

const (
	CSV  Format = "csv"
	JSON Format = "json"
)

// ParseFormats parses a comma-separated list such as "csv,json".
func ParseFormats(s string) ([]Format, error) {
	var out []Format
	seen := map[Format]bool{}
	for _, f := range strings.Split(s, ",") {
		f := Format(strings.ToLower(strings.TrimSpace(f)))
		switch f {
		case CSV, JSON:
			if !seen[f] {
				out = append(out, f)
				seen[f] = true
			}
		case "":
		default:
			return nil, fmt.Errorf("unknown format %q (want csv or json)", f)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no output format given")
	}
	return out, nil
}

type dataset struct {
	name   string
	header []string
	rows   func() [][]string
	value  any
}

func (b *Bundle) datasets() []dataset {
	return []dataset{
		{
			name: "contests",
			header: []string{"year", "edition", "status", "host_country_id", "host_city", "venue",
				"sf_date", "sf1_date", "sf2_date", "final_date", "slogan", "presenters", "host_broadcaster",
				"voting_system", "entries", "finalists", "winner_country_ids", "winning_artists", "winning_songs",
				"url", "revision_id"},
			value: b.Contests,
			rows: func() [][]string {
				out := make([][]string, 0, len(b.Contests))
				for _, c := range b.Contests {
					edition := ""
					if c.Edition > 0 {
						edition = strconv.Itoa(c.Edition)
					}
					out = append(out, []string{
						strconv.Itoa(c.Year), edition, c.Status, c.HostCountryID, c.HostCity, c.Venue,
						c.SemiFinalDate, c.SemiFinal1Date, c.SemiFinal2Date, c.FinalDate, c.Slogan,
						list(c.Presenters), c.HostBroadcaster, c.VotingSystem, optInt(c.Entries), optInt(c.Finalists),
						list(c.WinnerIDs), list(c.WinningArtists), list(c.WinningSongs),
						c.URL, strconv.FormatInt(c.RevisionID, 10),
					})
				}
				return out
			},
		},
		{
			name: "participants",
			header: []string{"year", "country_id", "country", "broadcaster", "artist", "artist_url", "song", "song_url",
				"languages", "songwriters", "conductors"},
			value: b.Participants,
			rows: func() [][]string {
				out := make([][]string, 0, len(b.Participants))
				for _, p := range b.Participants {
					out = append(out, []string{
						strconv.Itoa(p.Year), p.CountryID, p.Country, p.Broadcaster, p.Artist, p.ArtistURL, p.Song, p.SongURL,
						list(p.Languages), list(p.Songwriters), list(p.Conductors),
					})
				}
				return out
			},
		},
		{
			name: "results",
			header: []string{"year", "round", "running_order", "country_id", "country", "artist", "song",
				"points", "place", "jury_points", "tele_points", "qualified"},
			value: b.Results,
			rows: func() [][]string {
				out := make([][]string, 0, len(b.Results))
				for _, r := range b.Results {
					q := ""
					if r.Qualified != nil {
						q = strconv.FormatBool(*r.Qualified)
					}
					out = append(out, []string{
						strconv.Itoa(r.Year), string(r.Round), optInt(r.RunningOrder), r.CountryID, r.Country, r.Artist, r.Song,
						optInt(r.Points), optInt(r.Place), optInt(r.JuryPoints), optInt(r.TelePoints), q,
					})
				}
				return out
			},
		},
		{
			// Column order matches the votes CSV consumed by eurovision-ranker.
			name:   "votes",
			header: []string{"year", "round", "from_country_id", "to_country_id", "total_points", "tele_points", "jury_points"},
			value:  b.Votes,
			rows: func() [][]string {
				out := make([][]string, 0, len(b.Votes))
				for _, v := range b.Votes {
					out = append(out, []string{
						strconv.Itoa(v.Year), string(v.Round), v.FromCountryID, v.ToCountryID,
						strconv.Itoa(v.TotalPoints), optInt(v.TelePoints), optInt(v.JuryPoints),
					})
				}
				return out
			},
		},
	}
}

// Write writes every dataset in each format to dir and returns the paths
// written. Files are replaced atomically.
func Write(dir string, b *Bundle, formats []Format) ([]string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	var written []string
	for _, ds := range b.datasets() {
		for _, f := range formats {
			var buf bytes.Buffer
			switch f {
			case CSV:
				w := csv.NewWriter(&buf)
				_ = w.Write(ds.header)
				_ = w.WriteAll(ds.rows())
				if err := w.Error(); err != nil {
					return written, err
				}
			case JSON:
				if err := writeJSONArray(&buf, ds.value); err != nil {
					return written, err
				}
			}
			path := filepath.Join(dir, ds.name+"."+string(f))
			if err := WriteFileAtomic(path, buf.Bytes()); err != nil {
				return written, err
			}
			written = append(written, path)
		}
	}
	return written, nil
}

// writeJSONArray encodes a slice as a JSON array with one compact object per
// line: valid JSON, a third of the size of indented output, and friendly to
// line-based diffs.
func writeJSONArray(buf *bytes.Buffer, slice any) error {
	raw, err := marshal(slice)
	if err != nil {
		return err
	}
	var items []json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil {
		return err
	}
	buf.WriteString("[")
	for i, it := range items {
		if i > 0 {
			buf.WriteString(",")
		}
		buf.WriteString("\n")
		buf.Write(it)
	}
	buf.WriteString("\n]\n")
	return nil
}

// marshal is json.Marshal without HTML escaping, so "&" stays readable.
func marshal(v any) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(b.Bytes(), "\n"), nil
}

// SourcePage records which article revision a year's data came from.
type SourcePage struct {
	Year       int       `json:"year"`
	URL        string    `json:"url"`
	RevisionID int64     `json:"revision_id"`
	FetchedAt  time.Time `json:"fetched_at"`
}

// Manifest describes a run: when it happened, what it read, what it wrote
// and which data-quality issues it found.
type Manifest struct {
	Generator   string         `json:"generator"`
	Version     string         `json:"version"`
	GeneratedAt time.Time      `json:"generated_at"`
	Source      string         `json:"source"`
	License     string         `json:"license"`
	Pages       []SourcePage   `json:"pages"`
	Counts      map[string]int `json:"counts"`
	Issues      []esc.Issue    `json:"issues"`
}

// NewManifest returns a manifest with counts filled in from b.
func NewManifest(version string, b *Bundle) *Manifest {
	return &Manifest{
		Generator:   "eurovision-scraper",
		Version:     version,
		GeneratedAt: time.Now().UTC().Truncate(time.Second),
		Source:      "English Wikipedia, https://en.wikipedia.org/",
		License:     "Text and data derived from Wikipedia are available under CC BY-SA 4.0 (https://creativecommons.org/licenses/by-sa/4.0/)",
		Pages:       []SourcePage{},
		Issues:      []esc.Issue{},
		Counts: map[string]int{
			"contests":     len(b.Contests),
			"participants": len(b.Participants),
			"results":      len(b.Results),
			"votes":        len(b.Votes),
		},
	}
}

// WriteManifest writes manifest.json to dir.
func WriteManifest(dir string, m *Manifest) (string, error) {
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, "manifest.json")
	return path, WriteFileAtomic(path, append(data, '\n'))
}

// WriteFileAtomic writes data to a temporary file in the same directory and
// renames it into place.
func WriteFileAtomic(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func optInt(p *int) string {
	if p == nil {
		return ""
	}
	return strconv.Itoa(*p)
}

func list(v []string) string { return strings.Join(v, ListSeparator) }
