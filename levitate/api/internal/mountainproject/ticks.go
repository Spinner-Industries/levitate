// Package mountainproject reads a Mountain Project tick export, the CSV file
// a user downloads from their profile (Ticks → Export CSV); Mountain Project
// has no API for a user's climbs.
package mountainproject

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
)

// Source is the activities' source for an imported tick.
const Source = "mountain_project"

// ErrNotTickExport is a file without a tick export's header row.
var ErrNotTickExport = errors.New("not a Mountain Project tick export: expected a CSV file whose header row has " +
	"Date, Route and Rating columns, as Ticks → Export CSV on your Mountain Project profile downloads")

// Export is a parsed tick export: one climbing day per date and top-level
// area, in date order, and the rows that could not be read.
type Export struct {
	Days    []db.ActivityImport
	Skipped []db.ImportSkip
	// From and To are the first and last dates of the days; empty when the
	// file has none.
	From, To string
}

// areaNameDepth is how deep in the area path a day's name looks: state, then
// region, then the area people name a trip by ("Nevada > Southern Nevada >
// Red Rock").
const areaNameDepth = 3

const feetToMeters = 0.3048

// Parse reads a tick export by its header's column names, so a reordered or
// added column is fine and a missing optional one is left empty. Only Date,
// Route and Rating are required; without them the file is ErrNotTickExport.
// A row with no route or a date that is not YYYY-MM-DD is skipped and
// reported. Ticks are grouped into one climbing day per date and top-level
// area (the first segment of Location), its climbs in file order.
func Parse(r io.Reader) (Export, error) {
	reader := csv.NewReader(r)
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true

	header, err := reader.Read()
	if err != nil {
		return Export{}, ErrNotTickExport
	}
	columns := map[string]int{}
	for i, name := range header {
		name = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(name, "\ufeff")))
		if _, seen := columns[name]; !seen {
			columns[name] = i
		}
	}
	for _, required := range []string{"date", "route", "rating"} {
		if _, ok := columns[required]; !ok {
			return Export{}, ErrNotTickExport
		}
	}

	export := Export{Days: []db.ActivityImport{}, Skipped: []db.ImportSkip{}}
	type dayKey struct{ date, area string }
	days := map[dayKey]int{}
	paths := [][]string{}
	for row := 2; ; row++ {
		record, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return Export{}, fmt.Errorf("row %d of the tick export could not be read: %w", row, err)
		}
		field := func(name string) string {
			i, ok := columns[name]
			if !ok || i >= len(record) {
				return ""
			}
			return strings.TrimSpace(record[i])
		}
		if strings.TrimSpace(strings.Join(record, "")) == "" {
			continue
		}

		date := field("date")
		day, err := time.Parse(time.DateOnly, date)
		if err != nil {
			reason := fmt.Sprintf("date %q is not a date (YYYY-MM-DD)", date)
			if date == "" {
				reason = "no date"
			}
			export.Skipped = append(export.Skipped, db.ImportSkip{Row: row, Reason: reason})
			continue
		}
		route := field("route")
		if route == "" {
			export.Skipped = append(export.Skipped, db.ImportSkip{Row: row, Reason: "no route name"})
			continue
		}

		path := areaPath(field("location"))
		area := ""
		if len(path) > 0 {
			area = path[0]
		}
		key := dayKey{date, area}
		i, ok := days[key]
		if !ok {
			i = len(export.Days)
			days[key] = i
			export.Days = append(export.Days, db.ActivityImport{
				ExternalID: date + "|" + area,
				Sport:      "climbing",
				// Noon UTC keeps started_at on the same date in most time
				// zones; the export has no time of day.
				StartedAt: day.Add(12 * time.Hour),
				LocalDate: date,
			})
			paths = append(paths, path)
		} else {
			paths[i] = commonPrefix(paths[i], path)
		}
		lead := leadStyle(field("lead style"))
		if lead == nil && strings.EqualFold(field("style"), "flash") {
			lead = leadStyle("flash")
		}
		export.Days[i].Climbs = append(export.Days[i].Climbs, db.ActivityClimbInput{
			Row:          row,
			RouteName:    route,
			Grade:        optional(field("rating")),
			RouteType:    routeType(field("route type")),
			Style:        style(field("style")),
			LeadStyle:    lead,
			Pitches:      pitches(field("pitches")),
			LengthMeters: lengthMeters(field("length")),
			Location:     optional(field("location")),
			Notes:        optional(field("notes")),
			Stars:        stars(field("your stars")),
			ExternalURL:  optional(field("url")),
		})
	}

	for i := range export.Days {
		export.Days[i].Name = dayName(paths[i])
	}
	// By date, keeping file order within one; YYYY-MM-DD sorts as text.
	slices.SortStableFunc(export.Days, func(a, b db.ActivityImport) int {
		return strings.Compare(a.LocalDate, b.LocalDate)
	})
	if len(export.Days) > 0 {
		export.From = export.Days[0].LocalDate
		export.To = export.Days[len(export.Days)-1].LocalDate
	}
	return export, nil
}

// areaPath splits a Location ("Nevada > Southern Nevada > Red Rock > …")
// into its areas, top-level first.
func areaPath(location string) []string {
	path := []string{}
	for _, area := range strings.Split(location, ">") {
		if area = strings.TrimSpace(area); area != "" {
			path = append(path, area)
		}
	}
	return path
}

func commonPrefix(a, b []string) []string {
	n := 0
	for n < len(a) && n < len(b) && a[n] == b[n] {
		n++
	}
	return a[:n]
}

// dayName names a day for the deepest area all its ticks share, looking no
// deeper than areaNameDepth: "Climbing: Red Rock".
func dayName(shared []string) string {
	if len(shared) == 0 {
		return "Climbing"
	}
	return "Climbing: " + shared[min(len(shared), areaNameDepth)-1]
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// routeType is the first type Route Type lists ("Trad, TR" is trad), or other
// for one with no counterpart (ice, aid, mixed).
func routeType(s string) string {
	for _, t := range strings.Split(s, ",") {
		switch strings.ToLower(strings.TrimSpace(t)) {
		case "sport":
			return "sport"
		case "trad":
			return "trad"
		case "boulder":
			return "boulder"
		case "tr", "top rope":
			return "top_rope"
		case "alpine":
			return "alpine"
		}
	}
	return "other"
}

func style(s string) *string {
	var v string
	switch strings.ToLower(s) {
	case "lead":
		v = "lead"
	case "follow":
		v = "follow"
	case "tr", "top rope":
		v = "top_rope"
	case "solo":
		v = "solo"
	case "send", "flash":
		// A boulder's Flash is a send; its lead style says flash.
		v = "send"
	case "attempt":
		v = "attempt"
	default:
		return nil
	}
	return &v
}

func leadStyle(s string) *string {
	var v string
	switch strings.ToLower(s) {
	case "onsight":
		v = "onsight"
	case "flash":
		v = "flash"
	case "redpoint":
		v = "redpoint"
	case "pinkpoint":
		v = "pinkpoint"
	case "fell/hung":
		v = "fell_hung"
	default:
		return nil
	}
	return &v
}

// pitches is at least 1: a boulder or a row without the column is one.
func pitches(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 {
		return 1
	}
	return n
}

// lengthMeters converts the export's feet to meters, to the centimeter; a
// zero or missing length is none.
func lengthMeters(s string) *float64 {
	feet, err := strconv.ParseFloat(s, 64)
	if err != nil || !(feet > 0) || math.IsInf(feet, 0) {
		return nil
	}
	m := math.Round(feet*feetToMeters*100) / 100
	return &m
}

// stars is the user's own rating, 0 to 4; the export writes -1 for none.
func stars(s string) *int {
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 || n > 4 {
		return nil
	}
	return &n
}
