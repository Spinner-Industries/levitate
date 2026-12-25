package db

import (
	"os"
	"regexp"
	"slices"
	"testing"
)

// The app decides what the card shows and the server what the records count,
// each from its own copy of the lists.
func TestDumbbellNames_MatchTheApp(t *testing.T) {
	src, err := os.ReadFile("../../../ios/Levitate/Levitate/Models/DumbbellTotal.swift")
	if err != nil {
		t.Fatal(err)
	}
	for list, want := range map[string][]string{
		"singleDumbbellNames": singleDumbbellNames,
		"legByLegNames":       legByLegNames,
	} {
		body := regexp.MustCompile(`static let ` + list + ` = \[([^\]]*)\]`).FindSubmatch(src)
		if body == nil {
			t.Fatalf("no %s in DumbbellTotal.swift", list)
		}
		var got []string
		for _, m := range regexp.MustCompile(`"([^"]*)"`).FindAllSubmatch(body[1], -1) {
			got = append(got, string(m[1]))
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: the app has %q, the server %q", list, got, want)
		}
	}
}
