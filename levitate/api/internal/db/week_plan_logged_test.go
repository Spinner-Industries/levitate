package db_test

import (
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
)

func TestLogged(t *testing.T) {
	tests := []struct {
		name      string
		durations []int
		want      *db.LoggedDurations
	}{
		{"never logged", nil, nil},
		{"odd count", []int{3000, 4000, 3600}, &db.LoggedDurations{Sessions: 3, MedianSec: 3600, LastSec: 3000}},
		{"even count averages the middle two", []int{4000, 3000}, &db.LoggedDurations{Sessions: 2, MedianSec: 3500, LastSec: 4000}},
	}
	for _, tt := range tests {
		got := db.SummarizeLogged(tt.durations)
		if (got == nil) != (tt.want == nil) || (got != nil && *got != *tt.want) {
			t.Errorf("%s: SummarizeLogged(%v) = %+v, want %+v", tt.name, tt.durations, got, tt.want)
		}
	}
}
