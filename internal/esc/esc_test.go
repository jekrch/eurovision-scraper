package esc

import "testing"

func TestEdition(t *testing.T) {
	for year, want := range map[int]int{1955: 0, 1956: 1, 2019: 64, 2020: 0, 2021: 65, 2025: 69, 2026: 70} {
		if got := Edition(year); got != want {
			t.Errorf("Edition(%d) = %d, want %d", year, got, want)
		}
	}
}

func TestRoundOrder(t *testing.T) {
	order := []Round{PreQualifying, Qualifying, SemiFinal1, SemiFinal2, Final}
	for i := 1; i < len(order); i++ {
		if order[i-1].Order() >= order[i].Order() {
			t.Errorf("%s should sort before %s", order[i-1], order[i])
		}
	}
	if Final.IsSemi() || !SemiFinal.IsSemi() || Final.Name() != "Final" {
		t.Error("round helpers")
	}
}
