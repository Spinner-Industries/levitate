package db

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Per-user caps on coach notes (ADR 071). Past CoachSummaryCap the oldest
// summary is dropped; the other two refuse the write.
const (
	CoachMemoryCap     = 200
	CoachOpenThreadCap = 50
	CoachSummaryCap    = 100

	CoachNoteBodyMax    = 2000
	CoachNoteOutcomeMax = 500

	CoachNoteListDefault = 50
	CoachNoteListMax     = 200
)

var (
	ErrCoachNoteKind      = errors.New("kind must be memory, thread or summary")
	ErrCoachNoteStatus    = errors.New("status must be open or resolved")
	ErrCoachNoteSource    = errors.New("source must be mcp or app")
	ErrCoachNoteBody      = errors.New("body must be 1 to 2000 characters")
	ErrCoachNoteOutcome   = errors.New("outcome must be at most 500 characters")
	ErrCoachNoteNotThread = errors.New("only a thread can be resolved or have an outcome")
	ErrCoachMemoryCap     = errors.New("memory cap reached: at most 200 memory notes; forget one first")
	ErrCoachThreadCap     = errors.New("open thread cap reached: at most 50 open threads; resolve one first")
)

// CoachNote is something the coach keeps across conversations (ADR 071): a
// memory, a thread (open until resolved) or a conversation summary.
type CoachNote struct {
	ID         string     `json:"id"`
	UserID     string     `json:"user_id"`
	Kind       string     `json:"kind"`
	Body       string     `json:"body"`
	Status     string     `json:"status"`
	Outcome    *string    `json:"outcome"`
	Source     string     `json:"source"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
	ResolvedAt *time.Time `json:"resolved_at"`
}

// CoachNoteFilter narrows List; an empty Kind or Status matches all, and a
// Limit of zero means CoachNoteListDefault.
type CoachNoteFilter struct {
	Kind   string
	Status string
	Limit  int
}

// CoachNoteUpdate carries the fields a PUT sets; nil leaves a field alone.
type CoachNoteUpdate struct {
	Body    *string
	Status  *string
	Outcome *string
}

type CoachNoteStore struct {
	pool *pgxpool.Pool
}

func NewCoachNoteStore(pool *pgxpool.Pool) *CoachNoteStore {
	return &CoachNoteStore{pool: pool}
}

const coachNoteCols = `id, user_id, kind, body, status, outcome, source, created_at, updated_at, resolved_at`

func scanCoachNote(row interface{ Scan(...any) error }, n *CoachNote) error {
	return row.Scan(&n.ID, &n.UserID, &n.Kind, &n.Body, &n.Status, &n.Outcome, &n.Source,
		&n.CreatedAt, &n.UpdatedAt, &n.ResolvedAt)
}

func validCoachNoteKind(kind string) bool {
	return kind == "memory" || kind == "thread" || kind == "summary"
}

func validCoachNoteStatus(status string) bool {
	return status == "open" || status == "resolved"
}

func validateCoachNoteBody(body string) (string, error) {
	body = strings.TrimSpace(body)
	if body == "" || utf8.RuneCountInString(body) > CoachNoteBodyMax {
		return "", ErrCoachNoteBody
	}
	return body, nil
}

// lockCoachNotes serializes a user's cap checks, which a count alone does not
// under READ COMMITTED.
func lockCoachNotes(ctx context.Context, tx pgx.Tx, userID string) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('coach_notes:' || $1::text))`, userID)
	return err
}

func (s *CoachNoteStore) List(ctx context.Context, userID string, f CoachNoteFilter) ([]CoachNote, error) {
	if f.Kind != "" && !validCoachNoteKind(f.Kind) {
		return nil, ErrCoachNoteKind
	}
	if f.Status != "" && !validCoachNoteStatus(f.Status) {
		return nil, ErrCoachNoteStatus
	}
	limit := f.Limit
	if limit <= 0 {
		limit = CoachNoteListDefault
	}
	if limit > CoachNoteListMax {
		limit = CoachNoteListMax
	}
	rows, err := s.pool.Query(ctx,
		`SELECT `+coachNoteCols+` FROM coach_notes
		 WHERE user_id=$1 AND ($2 = '' OR kind=$2) AND ($3 = '' OR status=$3)
		 ORDER BY updated_at DESC, created_at DESC
		 LIMIT $4`,
		userID, f.Kind, f.Status, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	notes := []CoachNote{}
	for rows.Next() {
		var n CoachNote
		if err := scanCoachNote(rows, &n); err != nil {
			return nil, err
		}
		notes = append(notes, n)
	}
	return notes, rows.Err()
}

// Create adds an open note; an empty source means mcp. A memory or thread past
// its cap is ErrCoachMemoryCap or ErrCoachThreadCap; a summary past its cap
// deletes the oldest summaries to make room.
func (s *CoachNoteStore) Create(ctx context.Context, userID, kind, body, source string) (CoachNote, error) {
	if !validCoachNoteKind(kind) {
		return CoachNote{}, ErrCoachNoteKind
	}
	if source == "" {
		source = "mcp"
	}
	if source != "mcp" && source != "app" {
		return CoachNote{}, ErrCoachNoteSource
	}
	body, err := validateCoachNoteBody(body)
	if err != nil {
		return CoachNote{}, err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return CoachNote{}, err
	}
	defer tx.Rollback(ctx)
	if err := lockCoachNotes(ctx, tx, userID); err != nil {
		return CoachNote{}, err
	}
	var count int
	if err := tx.QueryRow(ctx,
		`SELECT count(*) FROM coach_notes WHERE user_id=$1 AND kind=$2 AND status='open'`,
		userID, kind,
	).Scan(&count); err != nil {
		return CoachNote{}, err
	}
	switch {
	case kind == "memory" && count >= CoachMemoryCap:
		return CoachNote{}, ErrCoachMemoryCap
	case kind == "thread" && count >= CoachOpenThreadCap:
		return CoachNote{}, ErrCoachThreadCap
	case kind == "summary" && count >= CoachSummaryCap:
		if _, err := tx.Exec(ctx,
			`DELETE FROM coach_notes WHERE id IN (
			   SELECT id FROM coach_notes WHERE user_id=$1 AND kind='summary'
			   ORDER BY created_at, id LIMIT $2)`,
			userID, count-CoachSummaryCap+1,
		); err != nil {
			return CoachNote{}, err
		}
	}

	var n CoachNote
	if err := scanCoachNote(tx.QueryRow(ctx,
		`INSERT INTO coach_notes (user_id, kind, body, source)
		 VALUES ($1, $2, $3, $4)
		 RETURNING `+coachNoteCols,
		userID, kind, body, source,
	), &n); err != nil {
		return CoachNote{}, err
	}
	return n, tx.Commit(ctx)
}

// Update sets the given fields of one of the user's notes (pgx.ErrNoRows when
// it is not theirs). Only a thread takes a resolved status or an outcome
// (ErrCoachNoteNotThread); reopening a thread counts against the open-thread
// cap. Resolving stamps resolved_at and reopening clears it.
func (s *CoachNoteStore) Update(ctx context.Context, id, userID string, u CoachNoteUpdate) (CoachNote, error) {
	if u.Body != nil {
		body, err := validateCoachNoteBody(*u.Body)
		if err != nil {
			return CoachNote{}, err
		}
		u.Body = &body
	}
	if u.Status != nil && !validCoachNoteStatus(*u.Status) {
		return CoachNote{}, ErrCoachNoteStatus
	}
	if u.Outcome != nil && utf8.RuneCountInString(*u.Outcome) > CoachNoteOutcomeMax {
		return CoachNote{}, ErrCoachNoteOutcome
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return CoachNote{}, err
	}
	defer tx.Rollback(ctx)
	if err := lockCoachNotes(ctx, tx, userID); err != nil {
		return CoachNote{}, err
	}
	var kind, status string
	if err := tx.QueryRow(ctx,
		`SELECT kind, status FROM coach_notes WHERE id=$1 AND user_id=$2 FOR UPDATE`,
		id, userID,
	).Scan(&kind, &status); err != nil {
		return CoachNote{}, err
	}
	if kind != "thread" && ((u.Status != nil && *u.Status == "resolved") || u.Outcome != nil) {
		return CoachNote{}, ErrCoachNoteNotThread
	}
	if kind == "thread" && status == "resolved" && u.Status != nil && *u.Status == "open" {
		var open int
		if err := tx.QueryRow(ctx,
			`SELECT count(*) FROM coach_notes WHERE user_id=$1 AND kind='thread' AND status='open'`,
			userID,
		).Scan(&open); err != nil {
			return CoachNote{}, err
		}
		if open >= CoachOpenThreadCap {
			return CoachNote{}, ErrCoachThreadCap
		}
	}

	var n CoachNote
	if err := scanCoachNote(tx.QueryRow(ctx,
		`UPDATE coach_notes SET
		   body = COALESCE($3, body),
		   outcome = COALESCE($5, outcome),
		   resolved_at = CASE
		     WHEN $4::text = 'resolved' AND status <> 'resolved' THEN now()
		     WHEN $4::text = 'open' THEN NULL
		     ELSE resolved_at END,
		   status = COALESCE($4, status),
		   updated_at = now()
		 WHERE id=$1 AND user_id=$2
		 RETURNING `+coachNoteCols,
		id, userID, u.Body, u.Status, u.Outcome,
	), &n); err != nil {
		return CoachNote{}, err
	}
	return n, tx.Commit(ctx)
}

func (s *CoachNoteStore) Delete(ctx context.Context, id, userID string) error {
	tag, err := s.pool.Exec(ctx,
		`DELETE FROM coach_notes WHERE id=$1 AND user_id=$2`,
		id, userID,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}
