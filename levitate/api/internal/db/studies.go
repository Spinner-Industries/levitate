package db

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Science library (epic #1630): curated, human-reviewed summaries of research.
// Only published studies are ever shown to users.

const (
	StudyStatusDraft     = "draft"
	StudyStatusPublished = "published"
	StudyStatusArchived  = "archived"
)

// Draft queue states (ADR 046). A nil draft_state means nothing is pending.
const (
	DraftStateQueued   = "queued"
	DraftStateDrafting = "drafting"
	DraftStateFailed   = "failed"
)

const (
	// MaxDraftAttempts is how many claims a study gets before the queue gives
	// up on it.
	MaxDraftAttempts = 3
	// DraftLease is how long a claim holds a study before another worker may
	// take it over from one that died.
	DraftLease = 30 * time.Minute
)

// StudyTags is the fixed tag taxonomy, in display order. The study_tags check
// constraint holds the same list.
var StudyTags = []string{
	"hypertrophy", "strength", "training_volume", "training_frequency", "rest_intervals",
	"progressive_overload", "proximity_to_failure", "deload", "recovery", "sleep",
	"protein", "cardio", "mobility", "beginners", "older_adults", "women",
}

// StudyTypes is the set of study designs a study can be classified as.
var StudyTypes = []string{
	"meta_analysis", "systematic_review", "rct", "cohort",
	"cross_sectional", "case_series", "narrative_review", "other",
}

func IsStudyTag(tag string) bool { return slices.Contains(StudyTags, tag) }

var (
	// ErrInvalidStudy wraps a validation failure on a study's fields.
	ErrInvalidStudy = errors.New("invalid study")
	// ErrStudyNotPublishable wraps the reason a study cannot be (or stay)
	// published.
	ErrStudyNotPublishable = errors.New("study is not publishable")
	// ErrDuplicateStudy rejects a DOI or PMID another study already has.
	ErrDuplicateStudy = errors.New("a study with this DOI or PMID already exists")
	// ErrInvalidStudyCursor rejects a pagination cursor List did not issue.
	ErrInvalidStudyCursor = errors.New("invalid cursor")
	// ErrDraftPending rejects a change to a study whose AI draft is queued or
	// in progress, so it cannot race the agent's write.
	ErrDraftPending = errors.New("the study is still being drafted")
	// ErrStudyNotDraft rejects queueing a draft of a published or archived
	// study.
	ErrStudyNotDraft = errors.New("only draft studies can be redrafted")
	// ErrDraftNotClaimed rejects a worker's submit, fail or release on a
	// study that is not currently drafting.
	ErrDraftNotClaimed = errors.New("the study is not being drafted")
)

// AIDraft is the drafted half of a study as the drafting agent submits it.
type AIDraft struct {
	StudyType     string
	Population    string
	SampleSize    *int
	DurationWeeks *float64
	Takeaway      string
	Details       string
	Limitations   string
	Tags          []string
}

type Study struct {
	ID            string     `json:"id"`
	DOI           *string    `json:"doi"`
	PMID          *string    `json:"pmid"`
	Title         string     `json:"title"`
	Authors       []string   `json:"authors"`
	Journal       string     `json:"journal"`
	PublishedOn   string     `json:"published_on"` // "YYYY-MM-DD"
	ArticleURL    string     `json:"article_url"`
	OpenAccessURL *string    `json:"open_access_url"`
	StudyType     *string    `json:"study_type"`
	Population    string     `json:"population"`
	SampleSize    *int       `json:"sample_size"`
	DurationWeeks *float64   `json:"duration_weeks"`
	Takeaway      string     `json:"takeaway"`
	Details       string     `json:"details"`
	Limitations   string     `json:"limitations"`
	Status        string     `json:"status"`
	AIDrafted     bool       `json:"ai_drafted"`
	ReviewedBy    *string    `json:"reviewed_by"`
	PublishedAt   *time.Time `json:"published_at"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
	Tags          []string   `json:"tags"`
	DraftState    *string    `json:"draft_state"`
	DraftError    *string    `json:"draft_error"`
}

// draftPending reports whether the agent may still write s's draft.
func (s *Study) draftPending() bool {
	return s.DraftState != nil && (*s.DraftState == DraftStateQueued || *s.DraftState == DraftStateDrafting)
}

// StudyInput is every editable field of a study; Update replaces them all.
type StudyInput struct {
	DOI           *string
	PMID          *string
	Title         string
	Authors       []string
	Journal       string
	PublishedOn   string // "YYYY-MM-DD"
	ArticleURL    string
	OpenAccessURL *string
	StudyType     *string
	Population    string
	SampleSize    *int
	DurationWeeks *float64
	Takeaway      string
	Details       string
	Limitations   string
	AIDrafted     bool
	Tags          []string
}

func (in *StudyInput) validate() error {
	for _, p := range []**string{&in.DOI, &in.PMID, &in.OpenAccessURL, &in.StudyType} {
		if *p != nil && strings.TrimSpace(**p) == "" {
			*p = nil
		}
	}
	if in.DOI == nil && in.PMID == nil {
		return fmt.Errorf("%w: a DOI or PMID is required", ErrInvalidStudy)
	}
	if strings.TrimSpace(in.Title) == "" {
		return fmt.Errorf("%w: title is required", ErrInvalidStudy)
	}
	if strings.TrimSpace(in.ArticleURL) == "" {
		return fmt.Errorf("%w: article_url is required", ErrInvalidStudy)
	}
	if _, err := time.Parse("2006-01-02", in.PublishedOn); err != nil {
		return fmt.Errorf("%w: published_on must be YYYY-MM-DD", ErrInvalidStudy)
	}
	if in.StudyType != nil && !slices.Contains(StudyTypes, *in.StudyType) {
		return fmt.Errorf("%w: unknown study_type %q", ErrInvalidStudy, *in.StudyType)
	}
	if in.SampleSize != nil && *in.SampleSize <= 0 {
		return fmt.Errorf("%w: sample_size must be positive", ErrInvalidStudy)
	}
	if in.DurationWeeks != nil && *in.DurationWeeks <= 0 {
		return fmt.Errorf("%w: duration_weeks must be positive", ErrInvalidStudy)
	}
	for _, tag := range in.Tags {
		if !IsStudyTag(tag) {
			return fmt.Errorf("%w: unknown tag %q", ErrInvalidStudy, tag)
		}
	}
	if in.Authors == nil {
		in.Authors = []string{}
	}
	return nil
}

// publishable reports why a study with these fields cannot be published.
func publishable(s *Study) error {
	switch {
	case strings.TrimSpace(s.Takeaway) == "":
		return fmt.Errorf("%w: takeaway is required", ErrStudyNotPublishable)
	case strings.TrimSpace(s.Details) == "":
		return fmt.Errorf("%w: details are required", ErrStudyNotPublishable)
	case s.StudyType == nil:
		return fmt.Errorf("%w: study_type is required", ErrStudyNotPublishable)
	case len(s.Tags) == 0:
		return fmt.Errorf("%w: at least one tag is required", ErrStudyNotPublishable)
	}
	return nil
}

// StudyQuery filters List. An empty Status lists every status.
type StudyQuery struct {
	Status string
	Tag    string
	Q      string
	Cursor string
	Limit  int
}

type StudyPage struct {
	Studies    []Study `json:"studies"`
	NextCursor *string `json:"next_cursor"`
}

// studyCursor is the sort key of the last row on a page.
type studyCursor struct {
	Rank        float32 `json:"r"`
	PublishedOn string  `json:"p"`
	ID          string  `json:"i"`
}

type StudyStore struct {
	pool *pgxpool.Pool
}

func NewStudyStore(pool *pgxpool.Pool) *StudyStore {
	return &StudyStore{pool: pool}
}

const studyCols = `s.id, s.doi, s.pmid, s.title, s.authors, s.journal, s.published_on::text, s.article_url,
	s.open_access_url, s.study_type, s.population, s.sample_size, s.duration_weeks::float8, s.takeaway,
	s.details, s.limitations, s.status, s.ai_drafted, s.reviewed_by, s.published_at, s.created_at, s.updated_at,
	ARRAY(SELECT t.tag FROM study_tags t WHERE t.study_id = s.id ORDER BY t.tag), s.draft_state, s.draft_error`

func scanStudy(row pgx.Row, s *Study, extra ...any) error {
	return row.Scan(append([]any{&s.ID, &s.DOI, &s.PMID, &s.Title, &s.Authors, &s.Journal, &s.PublishedOn,
		&s.ArticleURL, &s.OpenAccessURL, &s.StudyType, &s.Population, &s.SampleSize, &s.DurationWeeks,
		&s.Takeaway, &s.Details, &s.Limitations, &s.Status, &s.AIDrafted, &s.ReviewedBy, &s.PublishedAt,
		&s.CreatedAt, &s.UpdatedAt, &s.Tags, &s.DraftState, &s.DraftError}, extra...)...)
}

func isDuplicateStudyErr(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func getStudy(ctx context.Context, q pgx.Tx, id string, forUpdate bool) (*Study, error) {
	lock := ""
	if forUpdate {
		lock = " FOR UPDATE OF s"
	}
	var s Study
	if err := scanStudy(q.QueryRow(ctx, `SELECT `+studyCols+` FROM studies s WHERE s.id = $1`+lock, id), &s); err != nil {
		return nil, err
	}
	return &s, nil
}

// saveTags replaces a study's tags and rebuilds its search vector from them.
func saveTags(ctx context.Context, tx pgx.Tx, id string, tags []string) error {
	if _, err := tx.Exec(ctx, `DELETE FROM study_tags WHERE study_id = $1`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO study_tags (study_id, tag) SELECT $1::uuid, unnest($2::text[]) ON CONFLICT DO NOTHING`,
		id, tags,
	); err != nil {
		return err
	}
	_, err := tx.Exec(ctx,
		`UPDATE studies s SET search_vector =
		    setweight(to_tsvector('english', s.title), 'A') ||
		    setweight(to_tsvector('english', s.takeaway), 'B') ||
		    setweight(to_tsvector('english', coalesce(
		        (SELECT string_agg(replace(t.tag, '_', ' '), ' ') FROM study_tags t WHERE t.study_id = s.id), '')), 'B') ||
		    setweight(to_tsvector('english', s.details), 'C')
		 WHERE s.id = $1`, id)
	return err
}

// Create inserts a draft study.
func (s *StudyStore) Create(ctx context.Context, in StudyInput) (*Study, error) {
	return s.create(ctx, in, nil)
}

// CreateQueued inserts a draft study queued for the drafting agent, recording
// who asked for it.
func (s *StudyStore) CreateQueued(ctx context.Context, in StudyInput, requestedBy string) (*Study, error) {
	return s.create(ctx, in, &requestedBy)
}

// create inserts a draft study, queued for drafting when requestedBy is set.
func (s *StudyStore) create(ctx context.Context, in StudyInput, requestedBy *string) (*Study, error) {
	if err := in.validate(); err != nil {
		return nil, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var id string
	err = tx.QueryRow(ctx,
		`INSERT INTO studies (doi, pmid, title, authors, journal, published_on, article_url, open_access_url,
		    study_type, population, sample_size, duration_weeks, takeaway, details, limitations, ai_drafted,
		    draft_state, draft_requested_by)
		 VALUES ($1, $2, $3, $4, $5, $6::date, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16,
		    CASE WHEN $17::uuid IS NULL THEN NULL ELSE 'queued' END, $17)
		 RETURNING id`,
		in.DOI, in.PMID, in.Title, in.Authors, in.Journal, in.PublishedOn, in.ArticleURL, in.OpenAccessURL,
		in.StudyType, in.Population, in.SampleSize, in.DurationWeeks, in.Takeaway, in.Details, in.Limitations, in.AIDrafted,
		requestedBy,
	).Scan(&id)
	if isDuplicateStudyErr(err) {
		return nil, ErrDuplicateStudy
	}
	if err != nil {
		return nil, err
	}
	if err := saveTags(ctx, tx, id, in.Tags); err != nil {
		return nil, err
	}
	study, err := getStudy(ctx, tx, id, false)
	if err != nil {
		return nil, err
	}
	return study, tx.Commit(ctx)
}

// Update replaces a study's editable fields. A published study must stay
// publishable, and a study being drafted cannot be edited.
func (s *StudyStore) Update(ctx context.Context, id string, in StudyInput) (*Study, error) {
	if err := in.validate(); err != nil {
		return nil, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	current, err := getStudy(ctx, tx, id, true)
	if err != nil {
		return nil, err
	}
	if current.draftPending() {
		return nil, ErrDraftPending
	}
	tag, err := tx.Exec(ctx,
		`UPDATE studies SET doi = $2, pmid = $3, title = $4, authors = $5, journal = $6, published_on = $7::date,
		    article_url = $8, open_access_url = $9, study_type = $10, population = $11, sample_size = $12,
		    duration_weeks = $13, takeaway = $14, details = $15, limitations = $16, ai_drafted = $17,
		    updated_at = now()
		 WHERE id = $1`,
		id, in.DOI, in.PMID, in.Title, in.Authors, in.Journal, in.PublishedOn, in.ArticleURL, in.OpenAccessURL,
		in.StudyType, in.Population, in.SampleSize, in.DurationWeeks, in.Takeaway, in.Details, in.Limitations, in.AIDrafted,
	)
	if isDuplicateStudyErr(err) {
		return nil, ErrDuplicateStudy
	}
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, pgx.ErrNoRows
	}
	if err := saveTags(ctx, tx, id, in.Tags); err != nil {
		return nil, err
	}
	study, err := getStudy(ctx, tx, id, false)
	if err != nil {
		return nil, err
	}
	if study.Status == StudyStatusPublished {
		if err := publishable(study); err != nil {
			return nil, err
		}
	}
	return study, tx.Commit(ctx)
}

// Get returns a study in any status.
func (s *StudyStore) Get(ctx context.Context, id string) (*Study, error) {
	var study Study
	if err := scanStudy(s.pool.QueryRow(ctx, `SELECT `+studyCols+` FROM studies s WHERE s.id = $1`, id), &study); err != nil {
		return nil, err
	}
	return &study, nil
}

// GetPublished returns a published study; any other status is pgx.ErrNoRows.
func (s *StudyStore) GetPublished(ctx context.Context, id string) (*Study, error) {
	var study Study
	if err := scanStudy(s.pool.QueryRow(ctx,
		`SELECT `+studyCols+` FROM studies s WHERE s.id = $1 AND s.status = 'published'`, id), &study); err != nil {
		return nil, err
	}
	return &study, nil
}

// List returns one page of studies, newest published_on first. With a search
// query Q it returns only matches, best ts_rank first, newest breaking ties.
func (s *StudyStore) List(ctx context.Context, q StudyQuery) (*StudyPage, error) {
	if q.Limit <= 0 {
		q.Limit = 20
	}
	var after *studyCursor
	if q.Cursor != "" {
		raw, err := base64.RawURLEncoding.DecodeString(q.Cursor)
		if err != nil {
			return nil, ErrInvalidStudyCursor
		}
		after = &studyCursor{}
		if err := json.Unmarshal(raw, after); err != nil {
			return nil, ErrInvalidStudyCursor
		}
		if _, err := time.Parse("2006-01-02", after.PublishedOn); err != nil || uuid.Validate(after.ID) != nil {
			return nil, ErrInvalidStudyCursor
		}
	}
	var afterRank *float32
	var afterDate, afterID *string
	if after != nil {
		afterRank, afterDate, afterID = &after.Rank, &after.PublishedOn, &after.ID
	}

	// Without a query every rank is 0, so the order is published_on, id.
	rows, err := s.pool.Query(ctx,
		`SELECT `+studyCols+`, s.rank FROM (
		    SELECT st.*, CASE WHEN $3::text = '' THEN 0::real
		                      ELSE ts_rank(st.search_vector, websearch_to_tsquery('english', $3)) END AS rank
		    FROM studies st
		    WHERE ($1::text = '' OR st.status = $1)
		      AND ($2::text = '' OR EXISTS (SELECT 1 FROM study_tags t WHERE t.study_id = st.id AND t.tag = $2))
		      AND ($3 = '' OR st.search_vector @@ websearch_to_tsquery('english', $3))
		 ) s
		 WHERE $4::date IS NULL OR (s.rank, s.published_on, s.id) < ($5::real, $4::date, $6::uuid)
		 ORDER BY s.rank DESC, s.published_on DESC, s.id DESC
		 LIMIT $7`,
		q.Status, q.Tag, q.Q, afterDate, afterRank, afterID, q.Limit+1,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	page := &StudyPage{Studies: []Study{}}
	var lastRank float32
	for rows.Next() {
		var study Study
		var rank float32
		if err := scanStudy(rows, &study, &rank); err != nil {
			return nil, err
		}
		if len(page.Studies) == q.Limit {
			last := page.Studies[len(page.Studies)-1]
			raw, _ := json.Marshal(studyCursor{Rank: lastRank, PublishedOn: last.PublishedOn, ID: last.ID})
			next := base64.RawURLEncoding.EncodeToString(raw)
			page.NextCursor = &next
			break
		}
		page.Studies = append(page.Studies, study)
		lastRank = rank
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return page, nil
}

// Publish makes a publishable draft or archived study public, recording who
// reviewed it. A study being drafted cannot be published; publishing a study
// whose draft failed clears the failure, since a person has reviewed it.
func (s *StudyStore) Publish(ctx context.Context, id, reviewerID string) (*Study, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	study, err := getStudy(ctx, tx, id, true)
	if err != nil {
		return nil, err
	}
	if study.draftPending() {
		return nil, ErrDraftPending
	}
	if err := publishable(study); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx,
		`UPDATE studies SET status = 'published', reviewed_by = $2, published_at = now(), updated_at = now(),
		    draft_state = NULL, draft_error = NULL
		 WHERE id = $1`, id, reviewerID,
	); err != nil {
		return nil, err
	}
	if study, err = getStudy(ctx, tx, id, false); err != nil {
		return nil, err
	}
	return study, tx.Commit(ctx)
}

// Requeue queues a draft study for the drafting agent again, with a fresh
// set of attempts. It is also how a failed draft is retried. A study already
// queued or drafting is ErrDraftPending, so a second click cannot pull it out
// from under the worker holding it.
func (s *StudyStore) Requeue(ctx context.Context, id, requestedBy string) (*Study, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	study, err := getStudy(ctx, tx, id, true)
	if err != nil {
		return nil, err
	}
	if study.Status != StudyStatusDraft {
		return nil, ErrStudyNotDraft
	}
	if study.draftPending() {
		return nil, ErrDraftPending
	}
	if _, err := tx.Exec(ctx,
		`UPDATE studies SET draft_state = 'queued', draft_error = NULL, draft_attempts = 0,
		    draft_claimed_at = NULL, draft_requested_by = $2, updated_at = now()
		 WHERE id = $1`, id, requestedBy,
	); err != nil {
		return nil, err
	}
	if study, err = getStudy(ctx, tx, id, false); err != nil {
		return nil, err
	}
	return study, tx.Commit(ctx)
}

// ClaimDraft claims the oldest claimable study for a drafting worker: one
// that is queued, or drafting under a lease older than DraftLease. It marks
// the study drafting and spends an attempt. A study that has used all its
// attempts is failed instead, and the claim moves on. pgx.ErrNoRows means
// there is nothing to claim.
func (s *StudyStore) ClaimDraft(ctx context.Context) (*Study, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	for {
		var id string
		var attempts int
		err := tx.QueryRow(ctx,
			`SELECT id, draft_attempts FROM studies
			 WHERE draft_state = 'queued'
			    OR (draft_state = 'drafting' AND draft_claimed_at < now() - make_interval(secs => $1))
			 ORDER BY created_at, id
			 LIMIT 1
			 FOR UPDATE SKIP LOCKED`, DraftLease.Seconds(),
		).Scan(&id, &attempts)
		if errors.Is(err, pgx.ErrNoRows) {
			if err := tx.Commit(ctx); err != nil {
				return nil, err
			}
			return nil, pgx.ErrNoRows
		}
		if err != nil {
			return nil, err
		}
		if attempts >= MaxDraftAttempts {
			if _, err := tx.Exec(ctx,
				`UPDATE studies SET draft_state = 'failed', draft_error = $2, draft_claimed_at = NULL, updated_at = now()
				 WHERE id = $1`, id, fmt.Sprintf("gave up after %d attempts", MaxDraftAttempts),
			); err != nil {
				return nil, err
			}
			continue
		}
		if _, err := tx.Exec(ctx,
			`UPDATE studies SET draft_state = 'drafting', draft_claimed_at = now(),
			    draft_attempts = draft_attempts + 1, updated_at = now()
			 WHERE id = $1`, id,
		); err != nil {
			return nil, err
		}
		study, err := getStudy(ctx, tx, id, false)
		if err != nil {
			return nil, err
		}
		return study, tx.Commit(ctx)
	}
}

// claimedStudy locks a study a worker holds; ErrDraftNotClaimed when it is
// not drafting.
func claimedStudy(ctx context.Context, tx pgx.Tx, id string) (*Study, error) {
	study, err := getStudy(ctx, tx, id, true)
	if err != nil {
		return nil, err
	}
	if study.DraftState == nil || *study.DraftState != DraftStateDrafting {
		return nil, ErrDraftNotClaimed
	}
	return study, nil
}

// SubmitDraft writes the drafting agent's fields onto the study it holds,
// marks it AI-drafted and clears its place in the queue. The caller validates
// the draft.
func (s *StudyStore) SubmitDraft(ctx context.Context, id string, d AIDraft) (*Study, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	if _, err := claimedStudy(ctx, tx, id); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx,
		`UPDATE studies SET study_type = $2, population = $3, sample_size = $4, duration_weeks = $5,
		    takeaway = $6, details = $7, limitations = $8, ai_drafted = true,
		    draft_state = NULL, draft_error = NULL, draft_attempts = 0, draft_claimed_at = NULL, updated_at = now()
		 WHERE id = $1`,
		id, d.StudyType, d.Population, d.SampleSize, d.DurationWeeks, d.Takeaway, d.Details, d.Limitations,
	); err != nil {
		return nil, err
	}
	if err := saveTags(ctx, tx, id, d.Tags); err != nil {
		return nil, err
	}
	study, err := getStudy(ctx, tx, id, false)
	if err != nil {
		return nil, err
	}
	return study, tx.Commit(ctx)
}

// FailDraft records why a worker could not draft the study it holds. The
// study goes back to the queue while it has attempts left, and fails when it
// has none or when final says a retry would fail the same way.
func (s *StudyStore) FailDraft(ctx context.Context, id, message string, final bool) (*Study, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	if _, err := claimedStudy(ctx, tx, id); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx,
		`UPDATE studies SET draft_error = $2, draft_claimed_at = NULL, updated_at = now(),
		    draft_state = CASE WHEN $3 OR draft_attempts >= $4 THEN 'failed' ELSE 'queued' END
		 WHERE id = $1`, id, message, final, MaxDraftAttempts,
	); err != nil {
		return nil, err
	}
	study, err := getStudy(ctx, tx, id, false)
	if err != nil {
		return nil, err
	}
	return study, tx.Commit(ctx)
}

// ReleaseDraft hands a claimed study back untried: it is queued again and
// the claim's attempt is undone, for a worker that cannot draft at all right
// now.
func (s *StudyStore) ReleaseDraft(ctx context.Context, id string) (*Study, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	if _, err := claimedStudy(ctx, tx, id); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx,
		`UPDATE studies SET draft_state = 'queued', draft_claimed_at = NULL,
		    draft_attempts = GREATEST(draft_attempts - 1, 0), updated_at = now()
		 WHERE id = $1`, id,
	); err != nil {
		return nil, err
	}
	study, err := getStudy(ctx, tx, id, false)
	if err != nil {
		return nil, err
	}
	return study, tx.Commit(ctx)
}

// Archive withdraws a study from every public response.
func (s *StudyStore) Archive(ctx context.Context, id string) (*Study, error) {
	var study Study
	if err := scanStudy(s.pool.QueryRow(ctx,
		`UPDATE studies s SET status = 'archived', updated_at = now() WHERE s.id = $1
		 RETURNING `+studyCols, id), &study); err != nil {
		return nil, err
	}
	return &study, nil
}

// ImportedIdentifiers reports which of dois and pmids already belong to a
// study, in any status. DOIs match case-insensitively and come back lowercased.
func (s *StudyStore) ImportedIdentifiers(ctx context.Context, dois, pmids []string) (map[string]bool, map[string]bool, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT lower(doi), pmid FROM studies
		 WHERE lower(doi) = ANY(SELECT lower(d) FROM unnest($1::text[]) d) OR pmid = ANY($2::text[])`,
		dois, pmids,
	)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	importedDOIs, importedPMIDs := map[string]bool{}, map[string]bool{}
	for rows.Next() {
		var doi, pmid *string
		if err := rows.Scan(&doi, &pmid); err != nil {
			return nil, nil, err
		}
		if doi != nil {
			importedDOIs[*doi] = true
		}
		if pmid != nil {
			importedPMIDs[*pmid] = true
		}
	}
	return importedDOIs, importedPMIDs, rows.Err()
}

// FindByIdentifier returns the ID of the study, in any status, with this DOI
// (case-insensitively) or PMID; pgx.ErrNoRows when there is none.
func (s *StudyStore) FindByIdentifier(ctx context.Context, doi, pmid string) (string, error) {
	var id string
	err := s.pool.QueryRow(ctx,
		`SELECT id FROM studies
		 WHERE ($1 <> '' AND lower(doi) = lower($1)) OR ($2 <> '' AND pmid = $2)
		 ORDER BY created_at LIMIT 1`,
		doi, pmid,
	).Scan(&id)
	return id, err
}
