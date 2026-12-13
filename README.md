# Eurovision Scraper

[![Release](https://img.shields.io/github/v/release/jekrch/eurovision-scraper?label=version&color=blue)](https://github.com/jekrch/eurovision-scraper/releases/latest)
[![ci](https://github.com/jekrch/eurovision-scraper/actions/workflows/ci.yml/badge.svg)](https://github.com/jekrch/eurovision-scraper/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

A command-line tool that collects Eurovision Song Contest data from English
Wikipedia: every contest from 1956 to today, with its participants, the
results of every round and every country's detailed votes.

The output is checked as it is produced. Every scoreboard row must add up to
the total printed next to it, and the points in every results table must equal
the votes received according to the scoreboard. The current dataset
(1956–2026, in [`data/`](data/)) passes all checks with no errors or warnings.

## Quick start

Download the data directly from [`data/`](data/), or run the scraper yourself.
Prebuilt binaries for Linux, macOS and Windows are attached to each
[release](https://github.com/jekrch/eurovision-scraper/releases/latest), or
install with Go 1.26 or later:

```sh
go install github.com/jekrch/eurovision-scraper/cmd/eurovision-scraper@latest
eurovision-scraper scrape                 # all years, CSV, into ./data
eurovision-scraper scrape -years 2025     # one year
eurovision-scraper scrape -years 2016- -format csv,json -out out
```

Or with Docker:

```sh
docker build -t eurovision-scraper .
docker run --rm --user "$(id -u):$(id -g)" -v "$PWD:/work" eurovision-scraper     # writes ./data
docker run --rm --user "$(id -u):$(id -g)" -v "$PWD:/work" eurovision-scraper \
  scrape -years 2026 -out /work/data
```

The image runs as an unprivileged user; `--user` lets it write to the
mounted directory.

A full run fetches 71 articles, one per second, and takes about two minutes.
Articles are cached on disk, so a second run within a day makes no requests at
all.

## Datasets

Each run writes four datasets plus a manifest. Lists inside a CSV cell are
separated by `|`; JSON output (`-format json`) uses arrays and writes one
record per line. An empty CSV cell (or `null` in JSON) means *not applicable
or not published*, which is different from `0`.

### `votes.csv`: points from one country to another

| column            | description                                                        |
| ----------------- | ------------------------------------------------------------------ |
| `year`            | contest year                                                       |
| `round`           | `f`, `sf`, `sf1`, `sf2` or `q`, see [Rounds](#rounds)              |
| `from_country_id` | country awarding the points                                        |
| `to_country_id`   | country receiving them                                             |
| `total_points`    | all points awarded                                                 |
| `tele_points`     | televote points, where reported separately                         |
| `jury_points`     | jury points, where reported separately                             |

There is one row for every voter and every entry in a round, including pairs
that exchanged no points (`total_points` = 0), so absences are explicit. Use
`-skip-zero-votes` to drop them.

`tele_points` and `jury_points` are empty for contests up to 2015, when
Wikipedia reports one combined set of points per country. From 2016 they are
filled whenever that set of points was cast: for example, the Rest of the
World has no jury, and the 2023–2025 semi-finals were decided by televote
alone.

The column layout is the one used by
[eurovision-ranker](https://github.com/jekrch/eurovision-ranker).

### `results.csv`: an entry's placing in a round

`year, round, running_order, country_id, country, artist, song, points, place,
jury_points, tele_points, qualified`

`jury_points` and `tele_points` are filled from 2016 onwards. `qualified` is
set for semi-final and qualifying-round entries and says whether the entry
reached the final.

### `participants.csv`: each competing entry

`year, country_id, country, broadcaster, artist, artist_url, song, song_url,
languages, songwriters, conductors`

### `contests.csv`: one row per year

`year, edition, status, host_country_id, host_city, venue, sf_date, sf1_date,
sf2_date, final_date, slogan, presenters, host_broadcaster, voting_system,
entries, finalists, winner_country_ids, winning_artists, winning_songs, url,
revision_id`

`status` is `held`, `cancelled` (2020) or `upcoming` (an article exists but
the contest has not taken place). `edition` counts the contests actually held,
so 2026 is the 70th.

### `manifest.json`

When the run happened, the Wikipedia revision ID of every article read, row
counts, and any data-quality issues found. Revision IDs make a dataset
reproducible: `https://en.wikipedia.org/w/index.php?oldid=<revision_id>` shows
exactly the version that was scraped.

## Conventions

### Country codes

Countries are lowercase ISO 3166-1 alpha-2 codes (`se`, `gb`, `mk`, ...). The
exceptions are:

* `yu`: Yugoslavia
* `cs`: Serbia and Montenegro
* `wld`: the Rest of the World online vote, from 2023

`eurovision-scraper countries` prints the full list. Historical and alternative
names ("Czech Republic", "Macedonia", "Türkiye") all map to one code.

### Rounds

| code  | round                                                  |
| ----- | ------------------------------------------------------ |
| `f`   | final                                                  |
| `sf`  | the single semi-final (2004–2007)                      |
| `sf1` | first semi-final (2008 onwards)                        |
| `sf2` | second semi-final (2008 onwards)                       |
| `q`   | the audio-only qualifying round of 1996                |

### Edge cases worth knowing

* **1956**: each country sent two songs and only the winner was announced.
  There are no votes, and `place` is set for the winner only.
* **Votes instead of points**: in years when juries awarded *votes* rather
  than points (1957–1961, for example), the votes are reported in the points
  columns as published.
* **1969**: four countries tied for first. `winner_country_ids` lists all four.
* **Ties**: `place` is copied from Wikipedia, so tied entries share a place
  (2008 semi-final 1: Moldova and Slovenia are both 11th).
* **1996**: the qualifying round is included as round `q`, and the seven
  countries eliminated there appear in `participants.csv`.
* **2020**: the contest was cancelled. Its 41 selected entries are listed in
  `participants.csv`, with no results or votes.
* **2024**: the Netherlands qualified (`sf2`) but was disqualified before the
  final. It keeps its running-order slot in the final, with no points or place.

## How it works

1. **Fetch.** The scraper downloads `https://en.wikipedia.org/wiki/Eurovision_Song_Contest_<year>`
   one request at a time, at least a second apart. It identifies itself with
   a descriptive User-Agent, retries on rate limiting and server errors while
   honouring `Retry-After`, and caches each article (gzipped, with its
   revision ID).
2. **Read tables as grids.** Every table is expanded into a rectangular grid
   with `rowspan` and `colspan` applied, so columns line up exactly however
   the source markup merges cells.
3. **Classify by structure.** Tables are recognised by what they contain, not
   by their caption or the year:
   * a participants table has *Country*, *Artist* and *Song* headers;
   * a results table has *R/O* and *Country*;
   * a scoreboard has a header row of three or more country names.

   The round comes from the section heading the table sits under. Footnote
   markers, hidden sort keys and inline styles are stripped from cells.
4. **Check.** Each scoreboard row is summed and compared with the table's own
   total, jury score or televote score column. The datasets are then compared
   with each other. Problems are reported in the log and in `manifest.json`,
   and `-strict` turns them into a non-zero exit status.

### Flags

```
eurovision-scraper scrape [flags]

  -years string        years to scrape: "2025", "1956-1999", "2016-", "2004,2008-2010" or "all" (default "all")
  -out string          output directory (default "data")
  -format string       "csv", "json" or "csv,json" (default "csv")
  -cache-dir string    article cache (default: the user cache directory)
  -max-age duration    refetch cached articles older than this; 0 = never (default 24h)
  -offline             use only cached articles
  -no-cache            neither read nor write the cache
  -delay duration      minimum delay between requests (default 1s)
  -user-agent string   User-Agent sent to Wikipedia (also $EUROVISION_SCRAPER_USER_AGENT)
  -strict              exit 1 if any data-quality errors are found
  -skip-zero-votes     omit voter/recipient pairs that exchanged no points
  -v, -q               more or less logging
```

If you run the scraper regularly from your own infrastructure, set
`-user-agent` to something that identifies you, as the
[Wikimedia User-Agent policy](https://foundation.wikimedia.org/wiki/Policy:Wikimedia_Foundation_User-Agent_Policy)
asks.

## Development

```sh
make test      # unit tests and the full 1956–2026 regression suite (offline)
make lint      # gofmt and go vet
make build     # ./bin/eurovision-scraper
make data      # regenerate ./data from Wikipedia, failing on any data error
```

The parser is tested against a minimised copy of every contest article in
[`internal/parser/testdata`](internal/parser/testdata) (about 1.3 MB in
total). The suite requires every year to parse with no data-quality issues. It
checks known facts from contest history, and it compares a per-year summary
against [`golden.txt`](internal/parser/testdata/golden.txt).

When Wikipedia changes, refresh the fixtures from your article cache and
review the diff:

```sh
make data        # fetch current articles into the cache
make fixtures    # rebuild internal/parser/testdata from the cache
make test        # if the golden summary changed on purpose: make golden
```

### Releasing

Versions are semver tags (`v1.0.0`), which `go install ...@v1.0.0` needs.
Tag the commit, then publish a release with notes:

```sh
git tag v1.1.0 && git push origin v1.1.0
gh release create v1.1.0 --title v1.1.0 --notes-file notes.md
```

Publishing the release runs [`release.yml`](.github/workflows/release.yml),
which tests the tagged commit, builds binaries for each platform with the
version embedded, and attaches them with a `checksums.txt`. The version badge
follows the latest release on its own.

### Layout

```
cmd/eurovision-scraper   command-line interface
internal/wiki            polite HTTP client and on-disk cache
internal/htmltable       rowspan/colspan-aware table grids, cell text cleaning
internal/country         country name -> code resolution
internal/parser          article -> contests, participants, results, votes
internal/validate        cross-dataset consistency checks
internal/export          CSV/JSON writers and the manifest
internal/esc             the data model
internal/tools           fixture generator
```

## License

The code is released under the [MIT License](LICENSE).

The data is derived from Wikipedia articles, whose text is available under
[CC BY-SA 4.0](https://creativecommons.org/licenses/by-sa/4.0/). If you
redistribute the data, credit Wikipedia's contributors and share it under the
same license. `manifest.json` lists the exact article revisions used.
