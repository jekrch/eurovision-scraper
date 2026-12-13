package htmltable

import (
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

func parse(t *testing.T, html string) *Table {
	t.Helper()
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		t.Fatal(err)
	}
	return Parse(doc.Find("table").First())
}

func gridText(t *Table) [][]string {
	out := make([][]string, t.NumRows())
	for r := range t.Grid {
		for c := range t.Grid[r] {
			out[r] = append(out[r], t.TextAt(r, c))
		}
	}
	return out
}

func TestParseSpans(t *testing.T) {
	tbl := parse(t, `<table>
		<caption>Results<sup class="reference">[1]</sup></caption>
		<tr><th colspan="2" rowspan="2"></th><th rowspan="2">Total</th><th colspan="2">Jury vote</th></tr>
		<tr><th>Sweden</th><th>Norway</th></tr>
		<tr><th rowspan="2">Contestants</th><td>Sweden</td><td>5</td><td></td><td>5</td></tr>
		<tr><td>Norway</td><td>12</td><td>12</td><td></td></tr>
	</table>`)

	want := [][]string{
		{"", "", "Total", "Jury vote", "Jury vote"},
		{"", "", "Total", "Sweden", "Norway"},
		{"Contestants", "Sweden", "5", "", "5"},
		{"Contestants", "Norway", "12", "12", ""},
	}
	got := gridText(tbl)
	if len(got) != len(want) {
		t.Fatalf("rows = %d, want %d: %v", len(got), len(want), got)
	}
	for r := range want {
		if strings.Join(got[r], "|") != strings.Join(want[r], "|") {
			t.Errorf("row %d = %q, want %q", r, got[r], want[r])
		}
	}
	if tbl.Caption() != "Results" {
		t.Errorf("caption = %q", tbl.Caption())
	}
	if !tbl.IsOrigin(2, 0) || tbl.IsOrigin(3, 0) {
		t.Error("rowspan origin tracking is wrong")
	}
	if c := tbl.At(3, 0); c.Rows != 2 || c.Row != 2 {
		t.Errorf("spanned cell = %+v", c)
	}
}

func TestParseRaggedAndNested(t *testing.T) {
	tbl := parse(t, `<table><tbody>
		<tr><td>a</td><td>b</td><td>c</td></tr>
		<tr><td>d<table><tr><td>nested</td></tr></table></td></tr>
	</tbody></table>`)
	if tbl.NumRows() != 2 || tbl.NumCols() != 3 {
		t.Fatalf("size = %dx%d", tbl.NumRows(), tbl.NumCols())
	}
	if tbl.At(1, 2) != nil {
		t.Error("ragged slot should be nil")
	}
}

func TestTextAndLines(t *testing.T) {
	doc, _ := goquery.NewDocumentFromReader(strings.NewReader(`<div id="x">
		<style>.a{}</style><span class="sortkey">zzz</span>Jean&nbsp;Miret<br>Robert Montal<sup class="reference">[3]</sup>
		<div class="hlist"><ul><li>A</li><li>B</li></ul></div></div>`))
	sel := doc.Find("#x")
	if got := Text(sel); got != "Jean Miret Robert Montal A B" {
		t.Errorf("Text = %q", got)
	}
	if got := strings.Join(Lines(sel), "|"); got != "Jean Miret|Robert Montal|A|B" {
		t.Errorf("Lines = %q", got)
	}
}

func TestInt(t *testing.T) {
	ok := map[string]int{"12": 12, " 7 ": 7, "15[c]": 15, "12 ‡": 12, "=3": 3, "0": 0, "1st": 1}
	for in, want := range ok {
		if got, valid := Int(in); !valid || got != want {
			t.Errorf("Int(%q) = %d, %v; want %d", in, got, valid, want)
		}
	}
	for _, in := range []string{"", "—", "-", "X", "N/A", "3.58", "Sweden 12", "Contestants"} {
		if got, valid := Int(in); valid {
			t.Errorf("Int(%q) = %d, want invalid", in, got)
		}
	}
}
