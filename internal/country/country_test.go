package country

import "testing"

func TestLookup(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"Sweden", "se"},
		{"Sweden ‡", "se"},
		{"  Italy[a] ", "it"},
		{"Czech Republic", "cz"},
		{"Czechia", "cz"},
		{"Macedonia", "mk"},
		{"F.Y.R. Macedonia", "mk"},
		{"North Macedonia", "mk"},
		{"Bosnia & Herzegovina", "ba"},
		{"Bosnia and Herzegovina", "ba"},
		{"Serbia & Montenegro", "cs"},
		{"Serbia and Montenegro", "cs"},
		{"Serbia", "rs"},
		{"Türkiye", "tr"},
		{"Turkey", "tr"},
		{"United Kingdom", "gb"},
		{"The Netherlands", "nl"},
		{"Rest of the World", "wld"},
		{"Yugoslavia", "yu"},
		{"Sweden in the Eurovision Song Contest 2008", "se"},
		{"United Kingdom in the Eurovision Song Contest", "gb"},
		{"Germany (host)", "de"},
	}
	for _, tt := range tests {
		got, ok := Lookup(tt.in)
		if !ok || got.Code != tt.want {
			t.Errorf("Lookup(%q) = %q, %v; want %q", tt.in, got.Code, ok, tt.want)
		}
	}
}

func TestLookupRejectsNonCountries(t *testing.T) {
	for _, in := range []string{"", "Total score", "Contestants", "Jury vote", "12", "Place", "Voting procedure used"} {
		if c, ok := Lookup(in); ok {
			t.Errorf("Lookup(%q) unexpectedly resolved to %q", in, c.Code)
		}
	}
}

func TestByCode(t *testing.T) {
	c, ok := ByCode("GB")
	if !ok || c.Name != "United Kingdom" {
		t.Fatalf("ByCode(GB) = %+v, %v", c, ok)
	}
	if len(All()) < 50 {
		t.Fatalf("expected the full participant table, got %d entries", len(All()))
	}
}
