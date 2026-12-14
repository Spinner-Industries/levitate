package handlers

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"time"

	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
)

type ReportHandler struct {
	store *db.ReportStore
}

func NewReportHandler(store *db.ReportStore) *ReportHandler {
	return &ReportHandler{store: store}
}

// History serves the per-bucket history report (ADR 047). Every parameter is
// optional; see db.ReportParams for the defaults.
func (h *ReportHandler) History(w http.ResponseWriter, r *http.Request) {
	report, ok := h.history(w, r)
	if !ok {
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(report)
}

// HistoryCSV flattens the report into one row per bucket × series, followed by
// a __total__ series whose distinct column counts the bucket's series.
func (h *ReportHandler) HistoryCSV(w http.ResponseWriter, r *http.Request) {
	report, ok := h.history(w, r)
	if !ok {
		return
	}
	startCSV(w, "levitate-report-"+report.From+"-"+report.To+".csv")
	cw := csv.NewWriter(w)
	cw.Write([]string{"bucket_start", "bucket_end", "series_key", "series_name", "sessions", "sets", "reps",
		"volume_" + report.Unit, "duration_seconds", "distance_m", "distinct"})
	row := func(b db.ReportBucket, key, name string, m db.ReportMetrics, distinct string) {
		cw.Write([]string{b.Start, b.End, key, name, strconv.Itoa(m.Sessions), strconv.Itoa(m.Sets), strconv.Itoa(m.Reps),
			csvFloat(&m.Volume), strconv.Itoa(m.DurationSeconds), csvFloat(&m.DistanceM), distinct})
	}
	for _, s := range report.Series {
		for i, v := range s.Values {
			row(report.Buckets[i], s.Key, s.Name, v.ReportMetrics, "")
		}
	}
	for i, t := range report.Totals {
		row(report.Buckets[i], "__total__", "Total", t.ReportMetrics, strconv.Itoa(t.Distinct))
	}
	cw.Flush()
	if err := cw.Error(); err != nil {
		log.Printf("history csv: %v", err)
	}
}

// SetsCSV streams one row per logged set in the range. ?from, ?to, ?tz and
// ?unit work as for the report.
func (h *ReportHandler) SetsCSV(w http.ResponseWriter, r *http.Request) {
	params, ok := reportParams(w, r)
	if !ok {
		return
	}
	export, err := h.store.Sets(r.Context(), authmiddleware.GetUserID(r), params)
	if !reportStoreOK(w, r, err) {
		return
	}
	startCSV(w, "levitate-sets-"+export.From+"-"+export.To+".csv")
	cw := csv.NewWriter(w)
	cw.Write([]string{"date", "time", "workout", "exercise", "movement", "body_areas", "set_number", "set_type",
		"weight_" + export.Unit, "reps", "rir", "rpe", "duration_seconds", "distance_m",
		"weight_right_" + export.Unit, "reps_right", "rir_right", "rpe_right", "duration_seconds_right", "distance_right_m",
		"termination_reason", "gym", "session_notes"})
	// The headers are sent, so a failure part-way can only truncate the file.
	err = export.Each(func(s db.ReportSet) error {
		return cw.Write([]string{s.LocalDate, s.LocalTime, s.Workout, s.Exercise, s.Movement, s.BodyAreas,
			strconv.Itoa(s.SetNumber), s.SetType, csvFloat(s.Weight), csvInt(s.Reps), csvInt(s.RIR), csvInt(s.RPE),
			csvInt(s.DurationSeconds), csvFloat(s.DistanceM), csvFloat(s.WeightRight), csvInt(s.RepsRight),
			csvInt(s.RIRRight), csvInt(s.RPERight), csvInt(s.DurationRight), csvFloat(s.DistanceRightM),
			s.TerminationReason, s.Gym, s.Notes})
	})
	cw.Flush()
	if err == nil {
		err = cw.Error()
	}
	if err != nil {
		log.Printf("sets csv: %v", err)
	}
}

func (h *ReportHandler) history(w http.ResponseWriter, r *http.Request) (*db.HistoryReport, bool) {
	params, ok := reportParams(w, r)
	if !ok {
		return nil, false
	}
	report, err := h.store.History(r.Context(), authmiddleware.GetUserID(r), params)
	return report, reportStoreOK(w, r, err)
}

func reportParams(w http.ResponseWriter, r *http.Request) (db.ReportParams, bool) {
	q := r.URL.Query()
	params := db.ReportParams{
		Bucket:    q.Get("bucket"),
		Dimension: q.Get("dimension"),
		TZ:        q.Get("tz"),
		WeekStart: q.Get("week_start"),
		Unit:      q.Get("unit"),
	}
	for name, dst := range map[string]*time.Time{"from": &params.From, "to": &params.To} {
		if v := q.Get(name); v != "" {
			d, err := time.Parse(time.DateOnly, v)
			if err != nil {
				http.Error(w, name+" must be a YYYY-MM-DD date", http.StatusBadRequest)
				return params, false
			}
			*dst = d
		}
	}
	return params, true
}

func reportStoreOK(w http.ResponseWriter, r *http.Request, err error) bool {
	if errors.Is(err, db.ErrInvalidReportParams) {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return false
	}
	if err != nil {
		telemetry.Logf(r.Context(), "reportStoreOK: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return false
	}
	return true
}

func startCSV(w http.ResponseWriter, filename string) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
}

func csvInt(v *int) string {
	if v == nil {
		return ""
	}
	return strconv.Itoa(*v)
}

func csvFloat(v *float64) string {
	if v == nil {
		return ""
	}
	return strconv.FormatFloat(*v, 'f', -1, 64)
}
