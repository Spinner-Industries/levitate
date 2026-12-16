package db

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// In-app bug reports. Reports are private: only their author submits
// them and only admins (and triage automation, as an admin) read them.

const (
	BugReportStatusNew       = "new"
	BugReportStatusTriaged   = "triaged"
	BugReportStatusDuplicate = "duplicate"
	BugReportStatusDismissed = "dismissed"
)

var BugReportStatuses = []string{
	BugReportStatusNew, BugReportStatusTriaged, BugReportStatusDuplicate, BugReportStatusDismissed,
}

// A report is a bug, or an idea for a feature.
const (
	BugReportKindBug  = "bug"
	BugReportKindIdea = "idea"
)

var BugReportKinds = []string{BugReportKindBug, BugReportKindIdea}

const (
	// BugReportDailyLimit is how many reports one user may submit in 24 hours.
	BugReportDailyLimit = 10

	bugReportMinDescription = 10
	bugReportMaxDescription = 4000
	bugReportMaxExpected    = 1000
	bugReportMaxScreenshot  = 400 * 1024
	bugReportMaxLogEntries  = 200
	bugReportMaxLogBytes    = 64 * 1024
	bugReportMaxField       = 200
	bugReportMaxTriageNote  = 4000
)

var (
	// ErrInvalidBugReport wraps a validation failure on a report's fields.
	ErrInvalidBugReport = errors.New("invalid bug report")
	// ErrBugReportLimit rejects a report past the user's daily limit.
	ErrBugReportLimit = errors.New("bug report limit reached; try again tomorrow")
	// ErrBugReportIDTaken rejects a report whose client ID another user's
	// report already has.
	ErrBugReportIDTaken = errors.New("bug report id belongs to another report")
)

type BugReport struct {
	ID            string          `json:"id"`
	UserID        string          `json:"user_id"`
	Kind          string          `json:"kind"`
	Description   string          `json:"description"`
	Expected      *string         `json:"expected"`
	AppVersion    string          `json:"app_version"`
	Build         string          `json:"build"`
	OSVersion     string          `json:"os_version"`
	DeviceModel   string          `json:"device_model"`
	Environment   string          `json:"environment"`
	Screen        string          `json:"screen"`
	Log           json.RawMessage `json:"log,omitempty"`
	HasScreenshot bool            `json:"has_screenshot"`
	Status        string          `json:"status"`
	GitHubIssue   *int            `json:"github_issue"`
	TriageNote    string          `json:"triage_note"`
	CreatedAt     time.Time       `json:"created_at"`
	TriagedAt     *time.Time      `json:"triaged_at"`
}

// BugReportInput is what the app sends. Log is a JSON array of diagnostics
// entries; Screenshot is a JPEG. An empty Kind is a bug, and an empty
// Expected is stored as null.
type BugReportInput struct {
	Kind        string
	Description string
	Expected    string
	AppVersion  string
	Build       string
	OSVersion   string
	DeviceModel string
	Environment string
	Screen      string
	Log         json.RawMessage
	Screenshot  []byte
}

func (in *BugReportInput) validate() error {
	if in.Kind == "" {
		in.Kind = BugReportKindBug
	}
	if !slices.Contains(BugReportKinds, in.Kind) {
		return fmt.Errorf("%w: kind must be one of %s", ErrInvalidBugReport, strings.Join(BugReportKinds, ", "))
	}
	in.Description = strings.TrimSpace(in.Description)
	if n := utf8.RuneCountInString(in.Description); n < bugReportMinDescription || n > bugReportMaxDescription {
		return fmt.Errorf("%w: description must be %d to %d characters", ErrInvalidBugReport,
			bugReportMinDescription, bugReportMaxDescription)
	}
	in.Expected = strings.TrimSpace(in.Expected)
	if utf8.RuneCountInString(in.Expected) > bugReportMaxExpected {
		return fmt.Errorf("%w: expected must be at most %d characters", ErrInvalidBugReport, bugReportMaxExpected)
	}
	for name, field := range map[string]*string{
		"app_version": &in.AppVersion, "build": &in.Build, "os_version": &in.OSVersion,
		"device_model": &in.DeviceModel, "environment": &in.Environment, "screen": &in.Screen,
	} {
		*field = strings.TrimSpace(*field)
		if utf8.RuneCountInString(*field) > bugReportMaxField {
			return fmt.Errorf("%w: %s is too long", ErrInvalidBugReport, name)
		}
	}
	if len(in.Log) == 0 || string(in.Log) == "null" {
		in.Log = json.RawMessage(`[]`)
	}
	if len(in.Log) > bugReportMaxLogBytes {
		return fmt.Errorf("%w: log is larger than %d KB", ErrInvalidBugReport, bugReportMaxLogBytes/1024)
	}
	var entries []json.RawMessage
	if err := json.Unmarshal(in.Log, &entries); err != nil {
		return fmt.Errorf("%w: log must be an array", ErrInvalidBugReport)
	}
	if len(entries) > bugReportMaxLogEntries {
		return fmt.Errorf("%w: log has more than %d entries", ErrInvalidBugReport, bugReportMaxLogEntries)
	}
	if len(in.Screenshot) == 0 {
		in.Screenshot = nil
		return nil
	}
	if len(in.Screenshot) > bugReportMaxScreenshot {
		return fmt.Errorf("%w: screenshot is larger than %d KB", ErrInvalidBugReport, bugReportMaxScreenshot/1024)
	}
	if !bytes.HasPrefix(in.Screenshot, []byte{0xFF, 0xD8, 0xFF}) {
		return fmt.Errorf("%w: screenshot must be a JPEG", ErrInvalidBugReport)
	}
	return nil
}

// BugReportTriage is what an admin (or the triager) sets on a report.
type BugReportTriage struct {
	Status      string
	TriageNote  string
	GitHubIssue *int
}

func (t *BugReportTriage) validate() error {
	if !slices.Contains(BugReportStatuses, t.Status) {
		return fmt.Errorf("%w: status must be one of %s", ErrInvalidBugReport, strings.Join(BugReportStatuses, ", "))
	}
	t.TriageNote = strings.TrimSpace(t.TriageNote)
	if utf8.RuneCountInString(t.TriageNote) > bugReportMaxTriageNote {
		return fmt.Errorf("%w: triage_note is too long", ErrInvalidBugReport)
	}
	if t.GitHubIssue != nil && *t.GitHubIssue <= 0 {
		return fmt.Errorf("%w: github_issue must be a positive issue number", ErrInvalidBugReport)
	}
	return nil
}

// BugReportQuery filters List. An empty Status lists every status and an
// empty Kind every kind; Q matches the description, screen, app version or
// build; ExcludeEmails leaves out reports filed by the users with those
// addresses.
type BugReportQuery struct {
	Status        string
	Kind          string
	Q             string
	ExcludeEmails []string
	Limit         int
	Offset        int
}

type BugReportStore struct {
	pool *pgxpool.Pool
}

func NewBugReportStore(pool *pgxpool.Pool) *BugReportStore {
	return &BugReportStore{pool: pool}
}

// bugReportCols leaves out the log and the screenshot bytes, which only the
// detail and screenshot reads need.
const bugReportCols = `id, user_id, kind, description, expected, app_version, build, os_version, device_model, environment,
	screen, screenshot IS NOT NULL, status, github_issue, triage_note, created_at, triaged_at`

func scanBugReport(row pgx.Row, b *BugReport, extra ...any) error {
	return row.Scan(append([]any{&b.ID, &b.UserID, &b.Kind, &b.Description, &b.Expected, &b.AppVersion, &b.Build, &b.OSVersion,
		&b.DeviceModel, &b.Environment, &b.Screen, &b.HasScreenshot, &b.Status, &b.GitHubIssue, &b.TriageNote,
		&b.CreatedAt, &b.TriagedAt}, extra...)...)
}

// Submit stores a report under its client-generated id. Resubmitting an id the
// user already used returns the stored report with created false and does not
// count against the limit, so a retry after a lost response is harmless.
func (s *BugReportStore) Submit(ctx context.Context, id, userID string, in BugReportInput) (*BugReport, bool, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, false, err
	}
	defer tx.Rollback(ctx)

	// Serializes one user's submissions so concurrent requests cannot both
	// pass the limit check.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('bug_reports:' || $1::text))`, userID); err != nil {
		return nil, false, err
	}
	var existing BugReport
	err = scanBugReport(tx.QueryRow(ctx, `SELECT `+bugReportCols+` FROM bug_reports WHERE id = $1`, id), &existing)
	switch {
	case err == nil && existing.UserID == userID:
		return &existing, false, nil
	case err == nil:
		return nil, false, ErrBugReportIDTaken
	case !errors.Is(err, pgx.ErrNoRows):
		return nil, false, err
	}

	if err := in.validate(); err != nil {
		return nil, false, err
	}
	var recent int
	if err := tx.QueryRow(ctx,
		`SELECT count(*) FROM bug_reports WHERE user_id = $1 AND created_at > now() - interval '24 hours'`, userID,
	).Scan(&recent); err != nil {
		return nil, false, err
	}
	if recent >= BugReportDailyLimit {
		return nil, false, ErrBugReportLimit
	}

	var report BugReport
	err = scanBugReport(tx.QueryRow(ctx,
		`INSERT INTO bug_reports (id, user_id, kind, description, expected, app_version, build, os_version,
		    device_model, environment, screen, log, screenshot)
		 VALUES ($1, $2, $3, $4, NULLIF($5::text, ''), $6, $7, $8, $9, $10, $11, $12, $13)
		 ON CONFLICT (id) DO NOTHING
		 RETURNING `+bugReportCols,
		id, userID, in.Kind, in.Description, in.Expected, in.AppVersion, in.Build, in.OSVersion, in.DeviceModel,
		in.Environment, in.Screen, in.Log, in.Screenshot,
	), &report)
	if errors.Is(err, pgx.ErrNoRows) {
		// Another user's submission took the id between the check and the
		// insert; their lock is not ours.
		return nil, false, ErrBugReportIDTaken
	}
	if err != nil {
		return nil, false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, false, err
	}
	return &report, true, nil
}

const bugReportSearch = ` WHERE ($1::text = '' OR status = $1::text)
	AND ($2::text = '' OR description ILIKE '%'||$2::text||'%' OR screen ILIKE '%'||$2::text||'%'
	     OR app_version = $2::text OR build = $2::text)
	AND user_id NOT IN (SELECT id FROM users WHERE email = ANY($3::text[]))
	AND ($4::text = '' OR kind = $4::text)`

// List returns reports newest first, without their logs, and the total number
// of matches.
func (s *BugReportStore) List(ctx context.Context, q BugReportQuery) ([]BugReport, int, error) {
	var total int
	exclude := q.ExcludeEmails
	if exclude == nil {
		exclude = []string{}
	}
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM bug_reports`+bugReportSearch, q.Status, q.Q, exclude, q.Kind).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.pool.Query(ctx,
		`SELECT `+bugReportCols+` FROM bug_reports`+bugReportSearch+` ORDER BY created_at DESC, id DESC LIMIT $5 OFFSET $6`,
		q.Status, q.Q, exclude, q.Kind, q.Limit, q.Offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	reports := []BugReport{}
	for rows.Next() {
		var report BugReport
		if err := scanBugReport(rows, &report); err != nil {
			return nil, 0, err
		}
		reports = append(reports, report)
	}
	return reports, total, rows.Err()
}

// Get returns one report with its log. A missing report is pgx.ErrNoRows.
func (s *BugReportStore) Get(ctx context.Context, id string) (*BugReport, error) {
	var report BugReport
	if err := scanBugReport(s.pool.QueryRow(ctx,
		`SELECT `+bugReportCols+`, log FROM bug_reports WHERE id = $1`, id), &report, &report.Log); err != nil {
		return nil, err
	}
	return &report, nil
}

// Screenshot returns a report's JPEG. A missing report, or one without a
// screenshot (never attached, or purged), is pgx.ErrNoRows.
func (s *BugReportStore) Screenshot(ctx context.Context, id string) ([]byte, error) {
	var jpeg []byte
	err := s.pool.QueryRow(ctx,
		`SELECT screenshot FROM bug_reports WHERE id = $1 AND screenshot IS NOT NULL`, id).Scan(&jpeg)
	return jpeg, err
}

// Triage sets a report's status, note and GitHub issue. triaged_at is set
// when the report first leaves new and cleared if it is put back.
func (s *BugReportStore) Triage(ctx context.Context, id string, t BugReportTriage) (*BugReport, error) {
	if err := t.validate(); err != nil {
		return nil, err
	}
	var report BugReport
	if err := scanBugReport(s.pool.QueryRow(ctx,
		`UPDATE bug_reports SET status = $2, triage_note = $3, github_issue = $4,
		    triaged_at = CASE WHEN $2 = 'new' THEN NULL ELSE COALESCE(triaged_at, now()) END
		 WHERE id = $1
		 RETURNING `+bugReportCols+`, log`,
		id, t.Status, t.TriageNote, t.GitHubIssue), &report, &report.Log); err != nil {
		return nil, err
	}
	return &report, nil
}

// PurgeScreenshots drops the screenshot of every report older than 90 days
// and returns how many it dropped. The rest of the report is kept.
func (s *BugReportStore) PurgeScreenshots(ctx context.Context) (int64, error) {
	result, err := s.pool.Exec(ctx,
		`UPDATE bug_reports SET screenshot = NULL
		 WHERE screenshot IS NOT NULL AND created_at < now() - interval '90 days'`)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected(), nil
}
