package db

import (
	"reflect"
	"testing"
)

func TestAllocateCatalogReviewMix(t *testing.T) {
	share := map[string]int{"exercise": 70, "workout": 20, "movement": 10}
	for _, tc := range []struct {
		name     string
		limit    int
		live     map[string]int
		eligible map[string]int
		want     map[string]int
	}{
		{
			name:     "proportional to live share",
			limit:    10,
			live:     share,
			eligible: share,
			want:     map[string]int{"exercise": 7, "workout": 2, "movement": 1},
		},
		{
			name:     "every eligible type gets one",
			limit:    3,
			live:     map[string]int{"exercise": 27, "workout": 2, "movement": 1},
			eligible: map[string]int{"exercise": 27, "workout": 2, "movement": 1},
			want:     map[string]int{"exercise": 1, "workout": 1, "movement": 1},
		},
		{
			name:     "limit below the number of types favours the largest share",
			limit:    1,
			live:     share,
			eligible: share,
			want:     map[string]int{"exercise": 1},
		},
		{
			name:     "a type with nothing eligible passes its share on",
			limit:    10,
			live:     share,
			eligible: map[string]int{"exercise": 70, "workout": 20},
			want:     map[string]int{"exercise": 8, "workout": 2},
		},
		{
			name:     "a capped type passes its unused share on",
			limit:    10,
			live:     share,
			eligible: map[string]int{"exercise": 2, "workout": 4, "movement": 2},
			want:     map[string]int{"exercise": 2, "workout": 4, "movement": 2},
		},
		{
			name:     "nothing eligible",
			limit:    10,
			live:     share,
			eligible: map[string]int{},
			want:     map[string]int{},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := allocateCatalogReviewMix(tc.limit, tc.live, tc.eligible); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("allocateCatalogReviewMix(%d): got %v, want %v", tc.limit, got, tc.want)
			}
		})
	}
}
