package db_test

import (
	"errors"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
)

func TestReadinessValidate(t *testing.T) {
	valid := []db.Readiness{
		{},
		{Sleep: intPtr(1), Soreness: intPtr(3), Energy: intPtr(5)},
		{Energy: intPtr(2)},
	}
	for _, r := range valid {
		if err := r.Validate(); err != nil {
			t.Errorf("%+v: err = %v", r, err)
		}
	}
	invalid := []db.Readiness{
		{Sleep: intPtr(0)},
		{Soreness: intPtr(6)},
		{Energy: intPtr(-1)},
	}
	for _, r := range invalid {
		if err := r.Validate(); !errors.Is(err, db.ErrReadinessOutOfRange) {
			t.Errorf("%+v: err = %v, want ErrReadinessOutOfRange", r, err)
		}
	}
}
