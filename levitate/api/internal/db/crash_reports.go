package db

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// iOS crash reports from MetricKit (ADR 048). Like bug reports they are
// private: only their author submits them and only admins read them.

const (
	CrashReportKindCrash       = "crash"
	CrashReportKindHang        = "hang"
	CrashReportKindExitMetrics = "exit_metrics"
)

var CrashReportKinds = []string{CrashReportKindCrash, CrashReportKindHang, CrashReportKindExitMetrics}

const (
	// CrashReportDailyLimit is how many reports one user may submit per UTC day.
	CrashReportDailyLimit = 25

	crashReportMaxField = 200
)

var (
	// ErrInvalidCrashReport wraps a validation failure on a report's fields.
	ErrInvalidCrashReport = errors.New("invalid crash report")
	// ErrCrashReportLimit rejects a report past the user's daily limit.
	ErrCrashReportLimit = errors.New("crash report limit reached; try again tomorrow")
	// ErrCrashReportIDTaken rejects a report whose client ID another user's
	// report already has.
	ErrCrashReportIDTaken = errors.New("crash report id belongs to another report")
)

// CrashFields are the columns read out of a MetricKit payload. Apple's JSON
// is not a versioned contract, so each is nil when it cannot be read.
type CrashFields struct {
	ExceptionType     *int    `json:"exception_type"`
	ExceptionCode     *int    `json:"exception_code"`
	Signal            *int    `json:"signal"`
	TerminationReason *string `json:"termination_reason"`
	HangDurationMS    *int    `json:"hang_duration_ms"`
	TopFrame          *string `json:"top_frame"`
}

type CrashReport struct {
	ID          string `json:"id"`
	UserID      string `json:"user_id"`
	Kind        string `json:"kind"`
	AppVersion  string `json:"app_version"`
	AppBuild    string `json:"app_build"`
	OSVersion   string `json:"os_version"`
	DeviceModel string `json:"device_model"`
	Environment string `json:"environment"`
	CrashFields
	Payload    json.RawMessage `json:"payload,omitempty"`
	OccurredAt *time.Time      `json:"occurred_at"`
	ReceivedAt time.Time       `json:"received_at"`
}

// CrashReportInput is what the app sends. Payload is one diagnostic's
// jsonRepresentation(), or for exit_metrics an object holding the metric
// payload's applicationExitMetrics, timeStampBegin and timeStampEnd.
type CrashReportInput struct {
	Kind        string
	AppVersion  string
	AppBuild    string
	OSVersion   string
	DeviceModel string
	Environment string
	OccurredAt  *time.Time
	Payload     json.RawMessage
}

func (in *CrashReportInput) validate() error {
	if !slices.Contains(CrashReportKinds, in.Kind) {
		return fmt.Errorf("%w: kind must be one of %s", ErrInvalidCrashReport, strings.Join(CrashReportKinds, ", "))
	}
	for name, field := range map[string]*string{
		"app_version": &in.AppVersion, "app_build": &in.AppBuild, "os_version": &in.OSVersion,
		"device_model": &in.DeviceModel, "environment": &in.Environment,
	} {
		*field = strings.TrimSpace(*field)
		if utf8.RuneCountInString(*field) > crashReportMaxField {
			return fmt.Errorf("%w: %s is too long", ErrInvalidCrashReport, name)
		}
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(in.Payload, &object); err != nil || object == nil {
		return fmt.Errorf("%w: payload must be a JSON object", ErrInvalidCrashReport)
	}
	return nil
}

// ExtractCrashFields reads the crash and hang columns out of a payload: the
// exception, signal, termination reason and hang duration from
// diagnosticMetaData, and the top frame of the attributed thread from
// callStackTree. Anything missing or of an unexpected shape is left nil.
func ExtractCrashFields(payload json.RawMessage) CrashFields {
	var top, meta map[string]json.RawMessage
	if json.Unmarshal(payload, &top) != nil {
		return CrashFields{}
	}
	_ = json.Unmarshal(top["diagnosticMetaData"], &meta)
	return CrashFields{
		ExceptionType:     metricKitInt(meta["exceptionType"]),
		ExceptionCode:     metricKitInt(meta["exceptionCode"]),
		Signal:            metricKitInt(meta["signal"]),
		TerminationReason: metricKitString(meta["terminationReason"]),
		HangDurationMS:    metricKitHangDurationMS(meta["hangDuration"]),
		TopFrame:          metricKitTopFrame(top["callStackTree"]),
	}
}

// metricKitInt reads an integer that fits the INT columns.
func metricKitInt(raw json.RawMessage) *int {
	var n json.Number
	if json.Unmarshal(raw, &n) != nil {
		return nil
	}
	v, err := strconv.ParseInt(n.String(), 10, 32)
	if err != nil {
		return nil
	}
	i := int(v)
	return &i
}

func metricKitString(raw json.RawMessage) *string {
	var s string
	if json.Unmarshal(raw, &s) != nil || s == "" {
		return nil
	}
	return &s
}

// MetricKit writes hangDuration as a formatted measurement, e.g. "3.25 sec".
var hangDurationPattern = regexp.MustCompile(`^\s*([0-9]+(?:\.[0-9]+)?)\s*(ms|s|sec|secs|min)\s*$`)

func metricKitHangDurationMS(raw json.RawMessage) *int {
	s := metricKitString(raw)
	if s == nil {
		return nil
	}
	m := hangDurationPattern.FindStringSubmatch(*s)
	if m == nil {
		return nil
	}
	v, err := strconv.ParseFloat(m[1], 64)
	if err != nil {
		return nil
	}
	switch m[2] {
	case "s", "sec", "secs":
		v *= 1000
	case "min":
		v *= 60 * 1000
	}
	if v > math.MaxInt32 {
		return nil
	}
	ms := int(math.Round(v))
	return &ms
}

// metricKitTopFrame formats the first root frame of the thread marked
// threadAttributed as binaryName@binaryUUID+0xoffset. MetricKit's root frames
// are the innermost, so this is where the thread was when it crashed or hung.
func metricKitTopFrame(raw json.RawMessage) *string {
	var tree struct {
		CallStacks []json.RawMessage `json:"callStacks"`
	}
	if json.Unmarshal(raw, &tree) != nil {
		return nil
	}
	for _, rawStack := range tree.CallStacks {
		var stack struct {
			ThreadAttributed bool              `json:"threadAttributed"`
			RootFrames       []json.RawMessage `json:"callStackRootFrames"`
		}
		if json.Unmarshal(rawStack, &stack) != nil || !stack.ThreadAttributed {
			continue
		}
		if len(stack.RootFrames) == 0 {
			return nil
		}
		var frame struct {
			BinaryName string      `json:"binaryName"`
			BinaryUUID string      `json:"binaryUUID"`
			Offset     json.Number `json:"offsetIntoBinaryTextSegment"`
		}
		if json.Unmarshal(stack.RootFrames[0], &frame) != nil || frame.BinaryName == "" || frame.BinaryUUID == "" {
			return nil
		}
		offset, err := strconv.ParseUint(frame.Offset.String(), 10, 64)
		if err != nil {
			return nil
		}
		s := fmt.Sprintf("%s@%s+0x%x", frame.BinaryName, frame.BinaryUUID, offset)
		return &s
	}
	return nil
}

// CrashExitCount is one exit reason's foreground and background count from
// an exit_metrics payload.
type CrashExitCount struct {
	Reason     string
	Foreground int64
	Background int64
}

// crashExitReasons maps each logged reason to its MXAppExitMetric key.
var crashExitReasons = []struct{ reason, key string }{
	{"normal", "cumulativeNormalAppExitCount"},
	{"abnormal", "cumulativeAbnormalExitCount"},
	{"memory_limit", "cumulativeMemoryResourceLimitExitCount"},
	{"memory_pressure", "cumulativeMemoryPressureExitCount"},
	{"watchdog", "cumulativeAppWatchdogExitCount"},
	{"bad_access", "cumulativeBadAccessExitCount"},
	{"illegal_instruction", "cumulativeIllegalInstructionExitCount"},
	{"cpu_limit", "cumulativeCPUResourceLimitExitCount"},
	{"locked_file", "cumulativeSuspendedWithLockedFileExitCount"},
	{"background_task_timeout", "cumulativeBackgroundTaskAssertionTimeoutExitCount"},
}

// CrashExitCounts reads applicationExitMetrics' counts for every exit
// reason, in a fixed order. A count that is missing or unreadable is zero.
func CrashExitCounts(payload json.RawMessage) []CrashExitCount {
	var top map[string]json.RawMessage
	var exits struct {
		Foreground map[string]json.RawMessage `json:"foregroundExitData"`
		Background map[string]json.RawMessage `json:"backgroundExitData"`
	}
	if json.Unmarshal(payload, &top) == nil {
		_ = json.Unmarshal(top["applicationExitMetrics"], &exits)
	}
	count := func(raw json.RawMessage) int64 {
		var n json.Number
		if json.Unmarshal(raw, &n) != nil {
			return 0
		}
		v, _ := strconv.ParseInt(n.String(), 10, 64)
		return v
	}
	counts := make([]CrashExitCount, 0, len(crashExitReasons))
	for _, r := range crashExitReasons {
		counts = append(counts, CrashExitCount{
			Reason: r.reason, Foreground: count(exits.Foreground[r.key]), Background: count(exits.Background[r.key]),
		})
	}
	return counts
}

// CrashReportQuery filters List. Empty fields and a nil Since match every
// report.
type CrashReportQuery struct {
	Kind     string
	AppBuild string
	TopFrame string
	UserID   string
	Since    *time.Time
	Limit    int
	Offset   int
}

type CrashReportStore struct {
	pool *pgxpool.Pool
}

func NewCrashReportStore(pool *pgxpool.Pool) *CrashReportStore {
	return &CrashReportStore{pool: pool}
}

// crashReportCols leaves out the payload, which only the detail read needs.
const crashReportCols = `id, user_id, kind, app_version, app_build, os_version, device_model, environment,
	exception_type, exception_code, signal, termination_reason, hang_duration_ms, top_frame, occurred_at, received_at`

func scanCrashReport(row pgx.Row, c *CrashReport, extra ...any) error {
	return row.Scan(append([]any{&c.ID, &c.UserID, &c.Kind, &c.AppVersion, &c.AppBuild, &c.OSVersion,
		&c.DeviceModel, &c.Environment, &c.ExceptionType, &c.ExceptionCode, &c.Signal, &c.TerminationReason,
		&c.HangDurationMS, &c.TopFrame, &c.OccurredAt, &c.ReceivedAt}, extra...)...)
}

// Submit stores a report under its client-generated id. Resubmitting an id the
// user already used returns the stored report with created false and does not
// count against the limit, so a retry after a lost response is harmless.
func (s *CrashReportStore) Submit(ctx context.Context, id, userID string, in CrashReportInput) (*CrashReport, bool, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, false, err
	}
	defer tx.Rollback(ctx)

	// Serializes one user's submissions so concurrent requests cannot both
	// pass the limit check.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('crash_reports:' || $1::text))`, userID); err != nil {
		return nil, false, err
	}
	var existing CrashReport
	err = scanCrashReport(tx.QueryRow(ctx, `SELECT `+crashReportCols+` FROM crash_reports WHERE id = $1`, id), &existing)
	switch {
	case err == nil && existing.UserID == userID:
		return &existing, false, nil
	case err == nil:
		return nil, false, ErrCrashReportIDTaken
	case !errors.Is(err, pgx.ErrNoRows):
		return nil, false, err
	}

	if err := in.validate(); err != nil {
		return nil, false, err
	}
	var today int
	if err := tx.QueryRow(ctx,
		`SELECT count(*) FROM crash_reports
		 WHERE user_id = $1 AND received_at >= date_trunc('day', now() AT TIME ZONE 'UTC') AT TIME ZONE 'UTC'`, userID,
	).Scan(&today); err != nil {
		return nil, false, err
	}
	if today >= CrashReportDailyLimit {
		return nil, false, ErrCrashReportLimit
	}

	f := ExtractCrashFields(in.Payload)
	var report CrashReport
	err = scanCrashReport(tx.QueryRow(ctx,
		`INSERT INTO crash_reports (id, user_id, kind, app_version, app_build, os_version, device_model, environment,
		    exception_type, exception_code, signal, termination_reason, hang_duration_ms, top_frame, payload, occurred_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)
		 ON CONFLICT (id) DO NOTHING
		 RETURNING `+crashReportCols,
		id, userID, in.Kind, in.AppVersion, in.AppBuild, in.OSVersion, in.DeviceModel, in.Environment,
		f.ExceptionType, f.ExceptionCode, f.Signal, f.TerminationReason, f.HangDurationMS, f.TopFrame,
		in.Payload, in.OccurredAt,
	), &report)
	if errors.Is(err, pgx.ErrNoRows) {
		// Another user's submission took the id between the check and the
		// insert; their lock is not ours.
		return nil, false, ErrCrashReportIDTaken
	}
	if err != nil {
		return nil, false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, false, err
	}
	return &report, true, nil
}

const crashReportSearch = ` WHERE ($1::text = '' OR kind = $1::text)
	AND ($2::text = '' OR app_build = $2::text)
	AND ($3::text = '' OR top_frame = $3::text)
	AND ($4::text = '' OR user_id::text = $4::text)
	AND ($5::timestamptz IS NULL OR received_at >= $5::timestamptz)`

// List returns reports newest first, without their payloads, and the total
// number of matches.
func (s *CrashReportStore) List(ctx context.Context, q CrashReportQuery) ([]CrashReport, int, error) {
	args := []any{q.Kind, q.AppBuild, q.TopFrame, q.UserID, q.Since}
	var total int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM crash_reports`+crashReportSearch, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.pool.Query(ctx,
		`SELECT `+crashReportCols+` FROM crash_reports`+crashReportSearch+` ORDER BY received_at DESC, id DESC LIMIT $6 OFFSET $7`,
		append(args, q.Limit, q.Offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	reports := []CrashReport{}
	for rows.Next() {
		var report CrashReport
		if err := scanCrashReport(rows, &report); err != nil {
			return nil, 0, err
		}
		reports = append(reports, report)
	}
	return reports, total, rows.Err()
}

// Get returns one report with its payload. A missing report is pgx.ErrNoRows.
func (s *CrashReportStore) Get(ctx context.Context, id string) (*CrashReport, error) {
	var report CrashReport
	if err := scanCrashReport(s.pool.QueryRow(ctx,
		`SELECT `+crashReportCols+`, payload FROM crash_reports WHERE id = $1`, id), &report, &report.Payload); err != nil {
		return nil, err
	}
	return &report, nil
}

// Prune deletes every report received more than 30 days ago and returns how
// many it deleted.
func (s *CrashReportStore) Prune(ctx context.Context) (int64, error) {
	result, err := s.pool.Exec(ctx, `DELETE FROM crash_reports WHERE received_at < now() - interval '30 days'`)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected(), nil
}
