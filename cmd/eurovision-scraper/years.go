package main

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// firstContest is the year of the first Eurovision Song Contest.
const firstContest = 1956

// parseYears parses a year specification such as "2023", "1956-1960",
// "2015,2017-2019" or "all". Ranges are inclusive; "all" and open ranges
// ("2016-") end at latest.
func parseYears(spec string, latest int) ([]int, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" || strings.EqualFold(spec, "all") {
		spec = fmt.Sprintf("%d-%d", firstContest, latest)
	}
	set := map[int]bool{}
	for _, part := range strings.Split(spec, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		lo, hi := part, part
		if i := strings.Index(part, "-"); i >= 0 {
			lo, hi = strings.TrimSpace(part[:i]), strings.TrimSpace(part[i+1:])
			if lo == "" {
				lo = strconv.Itoa(firstContest)
			}
			if hi == "" {
				hi = strconv.Itoa(latest)
			}
		}
		from, err1 := strconv.Atoi(lo)
		to, err2 := strconv.Atoi(hi)
		if err1 != nil || err2 != nil {
			return nil, fmt.Errorf("invalid year or range %q", part)
		}
		if from > to {
			return nil, fmt.Errorf("invalid range %q: start is after end", part)
		}
		if from < firstContest {
			return nil, fmt.Errorf("invalid year %d: the first contest was held in %d", from, firstContest)
		}
		if to > latest+1 {
			return nil, fmt.Errorf("invalid year %d: no article exists that far ahead", to)
		}
		for y := from; y <= to; y++ {
			set[y] = true
		}
	}
	if len(set) == 0 {
		return nil, fmt.Errorf("no years in %q", spec)
	}
	years := make([]int, 0, len(set))
	for y := range set {
		years = append(years, y)
	}
	sort.Ints(years)
	return years, nil
}
