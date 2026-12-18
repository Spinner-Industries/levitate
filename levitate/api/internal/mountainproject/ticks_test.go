package mountainproject

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
)

func parseFile(t *testing.T, name string) Export {
	t.Helper()
	f, err := os.Open("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	export, err := Parse(f)
	if err != nil {
		t.Fatalf("Parse(%s): %v", name, err)
	}
	return export
}

func str(p *string) string {
	if p == nil {
		return "<nil>"
	}
	return *p
}

func TestParse_Fixture(t *testing.T) {
	export := parseFile(t, "ticks.csv")

	if export.From != "2026-10-04" || export.To != "2026-10-11" {
		t.Errorf("range = %s..%s, want 2026-10-04..2026-10-11", export.From, export.To)
	}
	type day struct {
		date, name, externalID string
		climbs                 []string
	}
	want := []day{
		{"2026-10-04", "Climbing: Flatirons", "2026-10-04|Colorado", []string{"The Maiden"}},
		{"2026-10-10", "Climbing: Red Rock", "2026-10-10|Nevada", []string{"Potato Chip", "Potato Chip", "Sunny and Steep", "Yaak Crack"}},
		{"2026-10-11", "Climbing: Red Rock", "2026-10-11|Nevada", []string{"Crimson Chrysalis"}},
	}
	if len(export.Days) != len(want) {
		t.Fatalf("days = %+v, want %d", export.Days, len(want))
	}
	for i, w := range want {
		d := export.Days[i]
		routes := []string{}
		for _, c := range d.Climbs {
			routes = append(routes, c.RouteName)
		}
		if d.LocalDate != w.date || d.Name != w.name || d.ExternalID != w.externalID || d.Sport != "climbing" ||
			strings.Join(routes, ",") != strings.Join(w.climbs, ",") {
			t.Errorf("day %d = %s %q %q %s %v, want %+v", i, d.LocalDate, d.Name, d.ExternalID, d.Sport, routes, w)
		}
		if got := d.StartedAt.Format("2006-01-02T15:04:05Z07:00"); got != w.date+"T12:00:00Z" {
			t.Errorf("day %d started_at = %s, want noon UTC", i, got)
		}
	}
	if len(export.Skipped) != 1 || export.Skipped[0].Row != 7 || !strings.Contains(export.Skipped[0].Reason, "10/32/2026") {
		t.Errorf("skipped = %+v, want row 7's bad date", export.Skipped)
	}
}

func TestParse_MultiPitchAndBoulder(t *testing.T) {
	export := parseFile(t, "ticks.csv")

	multi := export.Days[2].Climbs[0]
	if multi.Row != 2 || multi.Pitches != 9 || multi.LengthMeters == nil || *multi.LengthMeters != 304.8 ||
		multi.RouteType != "trad" || str(multi.Style) != "lead" || str(multi.LeadStyle) != "onsight" ||
		str(multi.Grade) != "5.8" || multi.Stars == nil || *multi.Stars != 4 ||
		str(multi.Location) != "Nevada > Southern Nevada > Red Rock > Juniper Canyon > Cloud Tower" ||
		str(multi.ExternalURL) != "https://www.mountainproject.com/route/105732281/crimson-chrysalis" ||
		str(multi.Notes) != "Long day. Nine pitches of fun, cold at the top." {
		t.Errorf("multi-pitch = %+v", multi)
	}

	boulder := export.Days[1].Climbs[0]
	if boulder.RouteType != "boulder" || str(boulder.Grade) != "V4" || str(boulder.Style) != "send" ||
		str(boulder.LeadStyle) != "flash" || boulder.Pitches != 1 || boulder.LengthMeters != nil ||
		boulder.Stars != nil || boulder.Notes != nil {
		t.Errorf("boulder = %+v", boulder)
	}

	topRope := export.Days[1].Climbs[3]
	if topRope.RouteType != "trad" || str(topRope.Style) != "top_rope" || topRope.LeadStyle != nil {
		t.Errorf("top rope = %+v", topRope)
	}
	if fell := export.Days[1].Climbs[2]; str(fell.LeadStyle) != "fell_hung" || fell.RouteType != "sport" {
		t.Errorf("fell/hung = %+v", fell)
	}
}

func TestParse_ByHeaderNameWithMissingOptionalColumns(t *testing.T) {
	csv := "\ufeffRoute,Location,Date,Rating\n" +
		"Snake Dike,California > Yosemite National Park > Yosemite Valley > Half Dome,2026-09-01,5.7 R\n" +
		"Royal Arches,California > Yosemite National Park > Yosemite Valley > Royal Arches Area,2026-09-01,5.10b\n" +
		"Some Route,Utah > Southeast Utah > Indian Creek,2026-09-01,5.10\n" +
		",Utah,2026-09-02,5.10\n" +
		",,,\n"
	export, err := Parse(strings.NewReader(csv))
	if err != nil {
		t.Fatal(err)
	}
	if len(export.Days) != 2 {
		t.Fatalf("days = %+v, want one per top-level area", export.Days)
	}
	ca, ut := export.Days[0], export.Days[1]
	if ca.Name != "Climbing: Yosemite Valley" || ca.ExternalID != "2026-09-01|California" || len(ca.Climbs) != 2 {
		t.Errorf("california day = %+v", ca)
	}
	if ut.Name != "Climbing: Indian Creek" || ut.ExternalID != "2026-09-01|Utah" || len(ut.Climbs) != 1 {
		t.Errorf("utah day = %+v", ut)
	}
	c := ca.Climbs[0]
	if str(c.Grade) != "5.7 R" || c.RouteType != "other" || c.Style != nil || c.Pitches != 1 || c.ExternalURL != nil {
		t.Errorf("climb without optional columns = %+v", c)
	}
	if len(export.Skipped) != 1 || export.Skipped[0] != (db.ImportSkip{Row: 5, Reason: "no route name"}) {
		t.Errorf("skipped = %+v, want row 5 without a route (the blank row ignored)", export.Skipped)
	}
}

func TestParse_NotATickExport(t *testing.T) {
	for name, body := range map[string]string{
		"strava export": "Activity ID,Activity Date,Activity Name,Activity Type,Elapsed Time\n1,\"Oct 4, 2026\",Ride,Ride,3600\n",
		"empty":         "",
		"no rating":     "Date,Route\n2026-10-04,The Maiden\n",
	} {
		if _, err := Parse(strings.NewReader(body)); !errors.Is(err, ErrNotTickExport) {
			t.Errorf("%s: err = %v, want ErrNotTickExport", name, err)
		}
	}
}

func TestParse_NoTicks(t *testing.T) {
	export, err := Parse(strings.NewReader("Date,Route,Rating\n"))
	if err != nil || len(export.Days) != 0 || export.From != "" || export.To != "" {
		t.Errorf("header only = %+v, %v", export, err)
	}
}
