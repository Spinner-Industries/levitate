package db

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Together sessions (ADR 063): two to six people run one workout in App
// Leads on a shared clock. This file covers getting people in and out; the
// clock that moves step_index, phase and phase_ends_at is in
// together_clock.go.

const (
	// TogetherMaxParticipants caps a session, the host included.
	TogetherMaxParticipants = 6
	// TogetherCodeLen is the length of a session's join code.
	TogetherCodeLen = 6
	// togetherStaleAfter is how long a lobby or active session may go
	// without activity before a read marks it abandoned.
	togetherStaleAfter = `4 hours`
	// togetherCodeAlphabet leaves out 0/O and 1/I, which read alike.
	togetherCodeAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
)

var (
	// ErrTogetherNotFriends refuses an invite to someone who is not a mutual
	// follow, or is on either side of a block with the host.
	ErrTogetherNotFriends = errors.New("you can only invite people who follow you and whom you follow")
	// ErrTogetherFull refuses a join when the session already has six people.
	ErrTogetherFull = errors.New("this session is full")
	// ErrTogetherEnded refuses a join to a session that has finished or was
	// abandoned.
	ErrTogetherEnded = errors.New("this session has ended")
	// ErrTogetherNotParticipant refuses a workout log's together_session_id
	// from someone who never joined that session.
	ErrTogetherNotParticipant = errors.New("you did not take part in that together session")
)

// TogetherStep is one step of the flat list the host's client built from
// the workout: what to show, how long to rest after it and, for a timed
// step, how long the work lasts.
type TogetherStep struct {
	Label       string `json:"label"`
	RestSeconds int    `json:"rest_seconds"`
	WorkSeconds *int   `json:"work_seconds,omitempty"`
}

// TogetherParticipant is a person in a session as the other participants
// see them. LoggedStep is whether they have logged the current step.
type TogetherParticipant struct {
	User       PostAuthor `json:"user"`
	Status     string     `json:"status"`
	IsHost     bool       `json:"is_host"`
	LoggedStep bool       `json:"logged_step"`
	JoinedAt   *time.Time `json:"joined_at"`
	LeftAt     *time.Time `json:"left_at"`
	LastSeenAt *time.Time `json:"last_seen_at"`
}

// TogetherSession is a session's state document. MyWorkoutID is the workout
// the viewer runs in it; ServerNow lets a client work out its clock offset.
// A paused session has PausedAt, and a timed phase's time left in
// PausedRemainingSeconds instead of PhaseEndsAt. RecentSets is the last 20
// set events, newest first.
type TogetherSession struct {
	ID                     string                `json:"id"`
	HostUserID             string                `json:"host_user_id"`
	Code                   string                `json:"code"`
	WorkoutID              string                `json:"workout_id"`
	WorkoutName            string                `json:"workout_name"`
	Steps                  []TogetherStep        `json:"steps"`
	Status                 string                `json:"status"`
	StepIndex              int                   `json:"step_index"`
	Phase                  string                `json:"phase"`
	PhaseEndsAt            *time.Time            `json:"phase_ends_at"`
	PhaseTotalSeconds      *int                  `json:"phase_total_seconds"`
	PausedRemainingSeconds *int                  `json:"paused_remaining_seconds"`
	PausedAt               *time.Time            `json:"paused_at"`
	Version                int                   `json:"version"`
	CreatedAt              time.Time             `json:"created_at"`
	StartedAt              *time.Time            `json:"started_at"`
	EndedAt                *time.Time            `json:"ended_at"`
	ServerNow              time.Time             `json:"server_now"`
	MyWorkoutID            *string               `json:"my_workout_id"`
	Participants           []TogetherParticipant `json:"participants"`
	RecentSets             []TogetherSetEvent    `json:"recent_sets"`
}

// TogetherInvite is a session the viewer has been invited to and can join.
type TogetherInvite struct {
	SessionID        string     `json:"session_id"`
	Code             string     `json:"code"`
	Status           string     `json:"status"`
	WorkoutName      string     `json:"workout_name"`
	Host             PostAuthor `json:"host"`
	ParticipantCount int        `json:"participant_count"`
	CreatedAt        time.Time  `json:"created_at"`
}

type TogetherStore struct {
	pool     *pgxpool.Pool
	workouts *WorkoutStore
	records  *PersonalRecordStore
	now      func() time.Time
}

func NewTogetherStore(pool *pgxpool.Pool) *TogetherStore {
	return &TogetherStore{pool: pool, workouts: NewWorkoutStore(pool), records: NewPersonalRecordStore(pool), now: time.Now}
}

// SetClock replaces the store's clock, for tests. Every time the store
// writes or compares (phase ends, last seen, staleness) comes from it.
func (s *TogetherStore) SetClock(now func() time.Time) {
	s.now = now
}

// NormalizeTogetherCode is code as stored: trimmed and upper-cased.
func NormalizeTogetherCode(code string) string {
	out := make([]byte, 0, len(code))
	for i := 0; i < len(code); i++ {
		c := code[i]
		switch {
		case c == ' ' || c == '-' || c == '\t' || c == '\n':
			continue
		case c >= 'a' && c <= 'z':
			c -= 'a' - 'A'
		}
		out = append(out, c)
	}
	return string(out)
}

func newTogetherCode() (string, error) {
	b := make([]byte, TogetherCodeLen)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	for i := range b {
		b[i] = togetherCodeAlphabet[int(b[i])%len(togetherCodeAlphabet)]
	}
	return string(b), nil
}

// abandonStale marks every lobby or active session with no activity for
// four hours abandoned, hiding its participants' session copies. Activity is
// the session starting and anyone joining, leaving or being seen.
func abandonStale(ctx context.Context, q notificationExecer, now time.Time) error {
	_, err := q.Exec(ctx,
		`WITH stale AS (
		     UPDATE together_sessions s
		     SET status = 'abandoned', ended_at = $1, version = s.version + 1
		     WHERE s.status IN ('lobby', 'active')
		       AND GREATEST(s.created_at, s.started_at,
		                    (SELECT max(GREATEST(p.joined_at, p.left_at, p.last_seen_at))
		                     FROM together_participants p WHERE p.session_id = s.id))
		           < $1::timestamptz - interval '`+togetherStaleAfter+`'
		     RETURNING s.id)
		 UPDATE workouts w SET deleted_at = $1
		 FROM together_participants p JOIN workouts pw ON pw.id = p.workout_id
		 WHERE p.session_id IN (SELECT id FROM stale)
		   AND w.root_id = pw.root_id AND w.created_by = p.user_id
		   AND w.origin = '`+OriginTogether+`' AND w.deleted_at IS NULL`,
		now,
	)
	return err
}

// hideSessionCopy takes userID's session copy of workoutID, every version,
// out of their library. The rows stay, so a workout log still resolves its
// workout; a workout that is not a session copy is left alone.
func hideSessionCopy(ctx context.Context, tx pgx.Tx, userID string, workoutID *string, now time.Time) error {
	if workoutID == nil {
		return nil
	}
	_, err := tx.Exec(ctx,
		`UPDATE workouts w SET deleted_at = $3
		 FROM workouts pw
		 WHERE pw.id = $2 AND w.root_id = pw.root_id AND w.created_by = $1
		   AND w.origin = '`+OriginTogether+`' AND w.deleted_at IS NULL`,
		userID, *workoutID, now,
	)
	return err
}

// Create opens a session in the lobby with hostID running workoutID, and
// invites inviteIDs. The caller has checked hostID may see the workout and
// that steps is valid. Each invitee must actively follow the host and be
// followed back, with no block either way, or nothing is created and the
// error is ErrTogetherNotFriends. Each invite writes a together_invite
// notification in the same transaction.
func (s *TogetherStore) Create(ctx context.Context, hostID, workoutID string, steps []TogetherStep, inviteIDs []string) (TogetherSession, error) {
	stepsJSON, err := json.Marshal(steps)
	if err != nil {
		return TogetherSession{}, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return TogetherSession{}, err
	}
	defer tx.Rollback(ctx)

	now := s.now()
	if err := abandonStale(ctx, tx, now); err != nil {
		return TogetherSession{}, err
	}
	if err := checkTogetherFriends(ctx, tx, hostID, inviteIDs); err != nil {
		return TogetherSession{}, err
	}

	var id, code string
	for attempt := 0; ; attempt++ {
		if code, err = newTogetherCode(); err != nil {
			return TogetherSession{}, err
		}
		sp, err := tx.Begin(ctx)
		if err != nil {
			return TogetherSession{}, err
		}
		err = sp.QueryRow(ctx,
			`INSERT INTO together_sessions (host_user_id, code, workout_id, steps)
			 VALUES ($1, $2, $3, $4) RETURNING id`,
			hostID, code, workoutID, stepsJSON,
		).Scan(&id)
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && attempt < 10 {
			_ = sp.Rollback(ctx)
			continue
		}
		if err != nil {
			return TogetherSession{}, err
		}
		if err := sp.Commit(ctx); err != nil {
			return TogetherSession{}, err
		}
		break
	}

	if _, err := tx.Exec(ctx,
		`INSERT INTO together_participants (session_id, user_id, status, workout_id, joined_at, last_seen_at)
		 VALUES ($1, $2, 'joined', $3, $4, $4)`,
		id, hostID, workoutID, now,
	); err != nil {
		return TogetherSession{}, err
	}
	if err := inviteTogether(ctx, tx, id, code, hostID, inviteIDs); err != nil {
		return TogetherSession{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return TogetherSession{}, err
	}
	return s.load(ctx, id, hostID)
}

// checkTogetherFriends refuses, with ErrTogetherNotFriends, any of ids who
// is not a mutual follow of hostID or is on either side of a block with them.
func checkTogetherFriends(ctx context.Context, tx pgx.Tx, hostID string, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	var friends int
	if err := tx.QueryRow(ctx,
		`SELECT count(*) FROM user_profiles p
		 WHERE p.id = ANY($2::uuid[]) AND p.id <> $1 AND `+visibleToViewer+`
		   AND EXISTS (SELECT 1 FROM user_follows f
		               WHERE f.status = 'active' AND f.follower_id = $1 AND f.followee_id = p.id)
		   AND EXISTS (SELECT 1 FROM user_follows f
		               WHERE f.status = 'active' AND f.follower_id = p.id AND f.followee_id = $1)`,
		hostID, ids,
	).Scan(&friends); err != nil {
		return err
	}
	if friends != len(ids) {
		return ErrTogetherNotFriends
	}
	return nil
}

// inviteTogether invites ids to session id, each with a together_invite
// notification. Someone who left or declined is invited again; someone
// already invited, joined or finished is left as they are and not notified.
func inviteTogether(ctx context.Context, tx pgx.Tx, sessionID, code, hostID string, ids []string) error {
	for _, inviteeID := range ids {
		tag, err := tx.Exec(ctx,
			`INSERT INTO together_participants (session_id, user_id) VALUES ($1, $2)
			 ON CONFLICT (session_id, user_id) DO UPDATE SET status = 'invited', left_at = NULL
			 WHERE together_participants.status = 'left'`,
			sessionID, inviteeID,
		)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			continue
		}
		if err := EnqueueNotification(ctx, tx, inviteeID, hostID, NotificationTogetherInvite,
			map[string]string{"session_id": sessionID, "code": code}); err != nil {
			return err
		}
	}
	return nil
}

// Invite invites ids, mutual follows of the host, to a lobby or active
// session from its lobby (#2675). Host only: anyone else in the session is
// ErrTogetherNotHost, anyone not in it pgx.ErrNoRows; a session that has
// ended is ErrTogetherEnded; anyone who is not a friend fails the whole call
// with ErrTogetherNotFriends.
func (s *TogetherStore) Invite(ctx context.Context, hostID, sessionID string, ids []string) (TogetherSession, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return TogetherSession{}, err
	}
	defer tx.Rollback(ctx)
	if err := abandonStale(ctx, tx, s.now()); err != nil {
		return TogetherSession{}, err
	}
	var host, code, status string
	if err := tx.QueryRow(ctx,
		`SELECT s.host_user_id, s.code, s.status FROM together_sessions s
		 WHERE s.id = $1
		   AND EXISTS (SELECT 1 FROM together_participants p WHERE p.session_id = s.id AND p.user_id = $2)
		 FOR UPDATE`,
		sessionID, hostID,
	).Scan(&host, &code, &status); err != nil {
		return TogetherSession{}, err
	}
	if host != hostID {
		return TogetherSession{}, ErrTogetherNotHost
	}
	if status != "lobby" && status != "active" {
		return TogetherSession{}, ErrTogetherEnded
	}
	if err := checkTogetherFriends(ctx, tx, hostID, ids); err != nil {
		return TogetherSession{}, err
	}
	if err := inviteTogether(ctx, tx, sessionID, code, hostID, ids); err != nil {
		return TogetherSession{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE together_sessions SET version = version + 1 WHERE id = $1`, sessionID); err != nil {
		return TogetherSession{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return TogetherSession{}, err
	}
	return s.load(ctx, sessionID, hostID)
}

// JoinByCode adds userID to the lobby or active session with code, as Join
// describes. No such session, or one where a block stands between userID and
// someone in it, is pgx.ErrNoRows.
func (s *TogetherStore) JoinByCode(ctx context.Context, userID, code string) (TogetherSession, string, error) {
	return s.join(ctx, userID,
		`SELECT id, workout_id, status FROM together_sessions
		 WHERE code = $1 AND status IN ('lobby', 'active') FOR UPDATE`,
		NormalizeTogetherCode(code), false)
}

// Join adds userID to session id, which they were invited to (or were in
// before). It returns the session and the workout userID runs in it: a copy
// of the same root they already hold, or else a session copy of the host's
// workout (origin together). Someone already joined gets the same answer
// again. A session userID has no place in, or where a block stands between
// them and someone in it, is pgx.ErrNoRows; one that has ended is
// ErrTogetherEnded; one with six people is ErrTogetherFull.
func (s *TogetherStore) Join(ctx context.Context, userID, sessionID string) (TogetherSession, string, error) {
	return s.join(ctx, userID,
		`SELECT s.id, s.workout_id, s.status FROM together_sessions s
		 WHERE s.id = $1
		   AND EXISTS (SELECT 1 FROM together_participants p WHERE p.session_id = s.id AND p.user_id = $2)
		 FOR UPDATE`,
		sessionID, true)
}

func (s *TogetherStore) join(ctx context.Context, userID, lockQuery, key string, byID bool) (TogetherSession, string, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return TogetherSession{}, "", err
	}
	defer tx.Rollback(ctx)

	now := s.now()
	if err := abandonStale(ctx, tx, now); err != nil {
		return TogetherSession{}, "", err
	}
	var sessionID, hostWorkoutID, status string
	args := []any{key}
	if byID {
		args = append(args, userID)
	}
	if err := tx.QueryRow(ctx, lockQuery, args...).Scan(&sessionID, &hostWorkoutID, &status); err != nil {
		return TogetherSession{}, "", err
	}
	if status != "lobby" && status != "active" {
		return TogetherSession{}, "", ErrTogetherEnded
	}

	var blocked bool
	if err := tx.QueryRow(ctx,
		`SELECT EXISTS (
		     SELECT 1 FROM together_participants p
		     JOIN together_sessions s ON s.id = p.session_id
		     JOIN user_blocks b ON (b.blocker_user_id = $2 AND b.blocked_user_id = p.user_id)
		                        OR (b.blocker_user_id = p.user_id AND b.blocked_user_id = $2)
		     WHERE p.session_id = $1 AND (p.status IN ('joined', 'finished') OR p.user_id = s.host_user_id))`,
		sessionID, userID,
	).Scan(&blocked); err != nil {
		return TogetherSession{}, "", err
	}
	if blocked {
		return TogetherSession{}, "", pgx.ErrNoRows
	}

	var current string
	var priorWorkoutID *string
	err = tx.QueryRow(ctx,
		`SELECT status, workout_id FROM together_participants WHERE session_id = $1 AND user_id = $2`,
		sessionID, userID,
	).Scan(&current, &priorWorkoutID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return TogetherSession{}, "", err
	}
	if current == "joined" && priorWorkoutID != nil {
		if err := tx.Commit(ctx); err != nil {
			return TogetherSession{}, "", err
		}
		session, err := s.load(ctx, sessionID, userID)
		return session, *priorWorkoutID, err
	}

	var people int
	if err := tx.QueryRow(ctx,
		`SELECT count(*) FROM together_participants
		 WHERE session_id = $1 AND user_id <> $2 AND status IN ('joined', 'finished')`,
		sessionID, userID,
	).Scan(&people); err != nil {
		return TogetherSession{}, "", err
	}
	if people >= TogetherMaxParticipants {
		return TogetherSession{}, "", ErrTogetherFull
	}

	workoutID, err := s.joinerWorkout(ctx, tx, userID, hostWorkoutID, priorWorkoutID)
	if err != nil {
		return TogetherSession{}, "", err
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO together_participants (session_id, user_id, status, workout_id, joined_at, last_seen_at)
		 VALUES ($1, $2, 'joined', $3, $4, $4)
		 ON CONFLICT (session_id, user_id) DO UPDATE
		   SET status = 'joined', workout_id = EXCLUDED.workout_id, joined_at = $4,
		       left_at = NULL, last_seen_at = $4`,
		sessionID, userID, workoutID, now,
	); err != nil {
		return TogetherSession{}, "", err
	}
	if _, err := tx.Exec(ctx, `UPDATE together_sessions SET version = version + 1 WHERE id = $1`, sessionID); err != nil {
		return TogetherSession{}, "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return TogetherSession{}, "", err
	}
	session, err := s.load(ctx, sessionID, userID)
	return session, workoutID, err
}

// joinerWorkout is the workout userID runs in a session on hostWorkoutID.
// Someone rejoining gets their earlier workout back, a session copy shown in
// their library again. Otherwise it is the latest version of a copy of the
// same root they already hold — their copy of the same Marketplace listing,
// or a copy one of them accepted of the other's workout — or else a new
// session copy.
func (s *TogetherStore) joinerWorkout(ctx context.Context, tx pgx.Tx, userID, hostWorkoutID string, priorWorkoutID *string) (string, error) {
	var rootID string
	if priorWorkoutID != nil {
		if _, err := tx.Exec(ctx,
			`UPDATE workouts w SET deleted_at = NULL
			 FROM workouts pw
			 WHERE pw.id = $2 AND w.root_id = pw.root_id AND w.created_by = $1
			   AND w.origin = '`+OriginTogether+`' AND w.deleted_at IS NOT NULL`,
			userID, *priorWorkoutID,
		); err != nil {
			return "", err
		}
		if err := tx.QueryRow(ctx, `SELECT root_id FROM workouts WHERE id = $1`, *priorWorkoutID).Scan(&rootID); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return "", err
		}
	}
	if rootID == "" {
		err := tx.QueryRow(ctx,
			`WITH src AS (
			     SELECT root_id, COALESCE(source_root_id, root_id) AS lineage FROM workouts WHERE id = $1
			 ), share_roots AS (
			     SELECT aw.root_id FROM workout_shares sh
			     JOIN workouts sw ON sw.id = sh.workout_id
			     JOIN workouts aw ON aw.id = sh.accepted_workout_id, src
			     WHERE sh.to_user_id = $2 AND sw.root_id = src.root_id
			     UNION
			     SELECT sw.root_id FROM workout_shares sh
			     JOIN workouts sw ON sw.id = sh.workout_id
			     JOIN workouts aw ON aw.id = sh.accepted_workout_id, src
			     WHERE sh.from_user_id = $2 AND aw.root_id = src.root_id
			 )
			 SELECT w.root_id FROM workouts w, src
			 WHERE w.created_by = $2 AND w.deleted_at IS NULL AND w.workout_type <> 'professional'
			   AND (w.root_id = src.lineage OR w.source_root_id = src.lineage
			        OR w.root_id IN (SELECT root_id FROM share_roots))
			 ORDER BY w.updated_at DESC LIMIT 1`,
			hostWorkoutID, userID,
		).Scan(&rootID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return "", err
		}
	}
	if rootID != "" {
		var id string
		err := tx.QueryRow(ctx,
			`SELECT id FROM workouts WHERE root_id = $1 AND created_by = $2 AND deleted_at IS NULL
			 ORDER BY version DESC LIMIT 1`,
			rootID, userID,
		).Scan(&id)
		if err == nil {
			return id, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return "", err
		}
	}
	w, _, err := s.workouts.cloneInTx(ctx, tx, hostWorkoutID, userID, false, true, OriginTogether)
	if err != nil {
		return "", err
	}
	return w.ID, nil
}

// Leave takes userID out of a lobby or active session they are invited to
// or joined, hiding their session copy. A host who leaves hands the session
// to whoever joined longest ago; when nobody is left in it the session ends.
// Anything else is pgx.ErrNoRows.
func (s *TogetherStore) Leave(ctx context.Context, userID, sessionID string) error {
	return s.depart(ctx, userID, sessionID, "left", nil)
}

// Finish marks userID done with a session they joined and hides their
// session copy, recording workoutLogID (nil for none) as the log they saved.
// A log that is not userID's is pgx.ErrNoRows, as is a session they are not
// in. A host who finishes finishes the session; otherwise it ends once
// nobody is left in it.
func (s *TogetherStore) Finish(ctx context.Context, userID, sessionID string, workoutLogID *string) error {
	return s.depart(ctx, userID, sessionID, "finished", workoutLogID)
}

func (s *TogetherStore) depart(ctx context.Context, userID, sessionID, status string, workoutLogID *string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	now := s.now()
	if err := abandonStale(ctx, tx, now); err != nil {
		return err
	}
	if workoutLogID != nil {
		var mine bool
		if err := tx.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM workout_logs WHERE id = $1 AND created_by = $2)`,
			*workoutLogID, userID,
		).Scan(&mine); err != nil {
			return err
		}
		if !mine {
			return pgx.ErrNoRows
		}
	}
	from := []string{"invited", "joined"}
	if status == "finished" {
		from = []string{"joined"}
	}
	var workoutID *string
	var hostID string
	if err := tx.QueryRow(ctx,
		`UPDATE together_participants p
		 SET status = $3, left_at = CASE WHEN $3 = 'left' THEN $6 ELSE p.left_at END,
		     workout_log_id = COALESCE($4::uuid, p.workout_log_id), last_seen_at = $6
		 FROM together_sessions s
		 WHERE p.session_id = $1 AND p.user_id = $2 AND p.status = ANY($5::text[])
		   AND s.id = p.session_id AND s.status IN ('lobby', 'active', 'finished')
		 RETURNING p.workout_id, s.host_user_id`,
		sessionID, userID, status, workoutLogID, from, now,
	).Scan(&workoutID, &hostID); err != nil {
		return err
	}
	if err := hideSessionCopy(ctx, tx, userID, workoutID, now); err != nil {
		return err
	}
	if err := afterDeparture(ctx, tx, sessionID, userID, hostID, status == "finished", now); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// afterDeparture settles a live session once userID has left or finished:
// a host who finishes finishes the session; a host who leaves hands it to
// whoever joined longest ago; and a session nobody is left in ends, finished
// if anyone finished. It always moves the version.
func afterDeparture(ctx context.Context, tx pgx.Tx, sessionID, userID, hostID string, finished bool, now time.Time) error {
	if hostID == userID && !finished {
		if _, err := tx.Exec(ctx,
			`UPDATE together_sessions s SET host_user_id = next.user_id
			 FROM (SELECT user_id FROM together_participants
			       WHERE session_id = $1 AND status = 'joined'
			       ORDER BY joined_at, user_id LIMIT 1) next
			 WHERE s.id = $1`,
			sessionID,
		); err != nil {
			return err
		}
	}
	_, err := tx.Exec(ctx,
		`UPDATE together_sessions s
		 SET version = s.version + 1,
		     status = CASE
		         WHEN s.status NOT IN ('lobby', 'active') THEN s.status
		         WHEN $3 THEN 'finished'
		         WHEN EXISTS (SELECT 1 FROM together_participants p WHERE p.session_id = s.id AND p.status = 'joined') THEN s.status
		         WHEN EXISTS (SELECT 1 FROM together_participants p WHERE p.session_id = s.id AND p.status = 'finished') THEN 'finished'
		         ELSE 'abandoned' END,
		     ended_at = CASE
		         WHEN s.status NOT IN ('lobby', 'active') THEN s.ended_at
		         WHEN $3 THEN $2
		         WHEN EXISTS (SELECT 1 FROM together_participants p WHERE p.session_id = s.id AND p.status = 'joined') THEN s.ended_at
		         ELSE $2 END
		 WHERE s.id = $1`,
		sessionID, now, finished && hostID == userID,
	)
	return err
}

// lockTogetherParticipant locks userID's place in session id for a workout
// log that names the session: anyone who never joined it is
// ErrTogetherNotParticipant.
func lockTogetherParticipant(ctx context.Context, tx pgx.Tx, sessionID, userID string) error {
	var status string
	err := tx.QueryRow(ctx,
		`SELECT status FROM together_participants WHERE session_id = $1 AND user_id = $2 FOR UPDATE`,
		sessionID, userID,
	).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && status == "invited") {
		return ErrTogetherNotParticipant
	}
	return err
}

// finishTogetherWithLog marks userID finished in session id with logID as
// the log they saved, as Finish does, once lockTogetherParticipant has
// passed. Someone who left first finishes too; someone already finished
// keeps the first log they saved.
func finishTogetherWithLog(ctx context.Context, tx pgx.Tx, sessionID, userID, logID string, now time.Time) error {
	var prior string
	var workoutID *string
	var hostID string
	if err := tx.QueryRow(ctx,
		`WITH prior AS (SELECT status FROM together_participants WHERE session_id = $1 AND user_id = $2)
		 UPDATE together_participants p
		 SET status = 'finished', workout_log_id = COALESCE(p.workout_log_id, $3), last_seen_at = $4
		 FROM together_sessions s, prior
		 WHERE p.session_id = $1 AND p.user_id = $2 AND s.id = p.session_id
		 RETURNING prior.status, p.workout_id, s.host_user_id`,
		sessionID, userID, logID, now,
	).Scan(&prior, &workoutID, &hostID); err != nil {
		return err
	}
	if prior == "finished" {
		return nil
	}
	if err := hideSessionCopy(ctx, tx, userID, workoutID, now); err != nil {
		return err
	}
	return afterDeparture(ctx, tx, sessionID, userID, hostID, true, now)
}

// load reads session id's state document as viewerID sees it, or the
// shared one for no viewer. A viewer with no place in the session is
// pgx.ErrNoRows.
func (s *TogetherStore) load(ctx context.Context, sessionID, viewerID string) (TogetherSession, error) {
	var viewer any
	if viewerID != "" {
		viewer = viewerID
	}
	t := TogetherSession{ServerNow: s.now()}
	var steps []byte
	var me *string
	if err := s.pool.QueryRow(ctx,
		`SELECT s.id, s.host_user_id, s.code, s.workout_id, w.name, s.steps, s.status, s.step_index, s.phase,
		        s.phase_ends_at, s.phase_total_seconds, s.paused_remaining_seconds, s.paused_at, s.version,
		        s.created_at, s.started_at, s.ended_at, me.user_id::text, me.workout_id
		 FROM together_sessions s
		 LEFT JOIN together_participants me ON me.session_id = s.id AND me.user_id = $2::uuid
		 JOIN workouts w ON w.id = s.workout_id
		 WHERE s.id = $1`,
		sessionID, viewer,
	).Scan(&t.ID, &t.HostUserID, &t.Code, &t.WorkoutID, &t.WorkoutName, &steps, &t.Status, &t.StepIndex, &t.Phase,
		&t.PhaseEndsAt, &t.PhaseTotalSeconds, &t.PausedRemainingSeconds, &t.PausedAt, &t.Version,
		&t.CreatedAt, &t.StartedAt, &t.EndedAt, &me, &t.MyWorkoutID); err != nil {
		return TogetherSession{}, err
	}
	if viewerID != "" && me == nil {
		return TogetherSession{}, pgx.ErrNoRows
	}
	if err := json.Unmarshal(steps, &t.Steps); err != nil {
		return TogetherSession{}, err
	}
	if t.Steps == nil {
		t.Steps = []TogetherStep{}
	}
	rows, err := s.pool.Query(ctx,
		`SELECT p.id, p.handle, p.display_name, (SELECT a.updated_at FROM user_avatars a WHERE a.user_id = p.id),
		        tp.status, tp.joined_at, tp.left_at, tp.last_seen_at,
		        EXISTS (SELECT 1 FROM together_set_events e
		                WHERE e.session_id = tp.session_id AND e.user_id = tp.user_id AND e.step_index = $2)
		 FROM together_participants tp
		 JOIN user_profiles p ON p.id = tp.user_id
		 WHERE tp.session_id = $1
		 ORDER BY tp.joined_at NULLS LAST, tp.created_at, p.id`,
		sessionID, t.StepIndex,
	)
	if err != nil {
		return TogetherSession{}, err
	}
	defer rows.Close()
	t.Participants = []TogetherParticipant{}
	for rows.Next() {
		var p TogetherParticipant
		u := &p.User
		if err := rows.Scan(&u.ID, &u.Handle, &u.DisplayName, &u.AvatarUpdatedAt,
			&p.Status, &p.JoinedAt, &p.LeftAt, &p.LastSeenAt, &p.LoggedStep); err != nil {
			return TogetherSession{}, err
		}
		p.IsHost = u.ID == t.HostUserID
		t.Participants = append(t.Participants, p)
	}
	if err := rows.Err(); err != nil {
		return TogetherSession{}, err
	}
	rows.Close()

	setRows, err := s.pool.Query(ctx,
		`SELECT e.id, e.user_id, e.step_index, e.exercise_name, e.weight::float8, e.weight_unit, e.reps,
		        e.is_pr, e.skipped, e.created_at,
		        array(SELECT b.user_id::text FROM together_set_bumps b
		              WHERE b.set_event_id = e.id ORDER BY b.created_at, b.user_id)
		 FROM together_set_events e
		 WHERE e.session_id = $1
		 ORDER BY e.created_at DESC, e.id DESC
		 LIMIT $2`,
		sessionID, togetherRecentSets,
	)
	if err != nil {
		return TogetherSession{}, err
	}
	defer setRows.Close()
	t.RecentSets = []TogetherSetEvent{}
	for setRows.Next() {
		var e TogetherSetEvent
		if err := setRows.Scan(&e.ID, &e.UserID, &e.StepIndex, &e.ExerciseName, &e.Weight, &e.WeightUnit, &e.Reps,
			&e.IsPR, &e.Skipped, &e.CreatedAt, &e.BumpedBy); err != nil {
			return TogetherSession{}, err
		}
		t.RecentSets = append(t.RecentSets, e)
	}
	return t, setRows.Err()
}

// Invites lists the lobby and active sessions userID is invited to and has
// not answered, newest first, leaving out hosts hidden from them.
func (s *TogetherStore) Invites(ctx context.Context, userID string) ([]TogetherInvite, error) {
	if err := abandonStale(ctx, s.pool, s.now()); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx,
		`SELECT s.id, s.code, s.status, w.name, s.created_at,
		        p.id, p.handle, p.display_name, (SELECT a.updated_at FROM user_avatars a WHERE a.user_id = p.id),
		        (SELECT count(*)::int FROM together_participants c WHERE c.session_id = s.id AND c.status = 'joined')
		 FROM together_participants tp
		 JOIN together_sessions s ON s.id = tp.session_id
		 JOIN workouts w ON w.id = s.workout_id
		 JOIN user_profiles p ON p.id = s.host_user_id
		 WHERE tp.user_id = $1 AND tp.status = 'invited' AND s.status IN ('lobby', 'active') AND `+visibleToViewer+`
		 ORDER BY s.created_at DESC, s.id DESC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	invites := []TogetherInvite{}
	for rows.Next() {
		var in TogetherInvite
		h := &in.Host
		if err := rows.Scan(&in.SessionID, &in.Code, &in.Status, &in.WorkoutName, &in.CreatedAt,
			&h.ID, &h.Handle, &h.DisplayName, &h.AvatarUpdatedAt, &in.ParticipantCount); err != nil {
			return nil, err
		}
		invites = append(invites, in)
	}
	return invites, rows.Err()
}

// TogetherSummaryEntry is one person's session for the finish screen, from
// the log they saved from it; the log fields are nil or zero until they have
// saved one.
type TogetherSummaryEntry struct {
	User            PostAuthor `json:"user"`
	Status          string     `json:"status"`
	WorkoutLogID    *string    `json:"workout_log_id"`
	DurationSeconds *int       `json:"duration_seconds"`
	SetCount        int        `json:"set_count"`
	VolumeLb        float64    `json:"volume_lb"`
	VolumeKg        float64    `json:"volume_kg"`
	PRCount         int        `json:"pr_count"`
}

// TogetherSummary is the group's finish screen.
type TogetherSummary struct {
	SessionID    string                 `json:"session_id"`
	WorkoutName  string                 `json:"workout_name"`
	Status       string                 `json:"status"`
	Participants []TogetherSummaryEntry `json:"participants"`
}

// Summary returns session id's finish screen for userID, who has a place in
// it (else pgx.ErrNoRows): everyone who joined, those with a saved log
// first, leaving out anyone suspended or on either side of a block with
// userID. Volume is totalled as a post's is; the PR count is the records the
// log set.
func (s *TogetherStore) Summary(ctx context.Context, userID, sessionID string) (TogetherSummary, error) {
	sum := TogetherSummary{Participants: []TogetherSummaryEntry{}}
	if err := s.pool.QueryRow(ctx,
		`SELECT s.id, w.name, s.status FROM together_sessions s
		 JOIN workouts w ON w.id = s.workout_id
		 WHERE s.id = $1
		   AND EXISTS (SELECT 1 FROM together_participants p WHERE p.session_id = s.id AND p.user_id = $2)`,
		sessionID, userID,
	).Scan(&sum.SessionID, &sum.WorkoutName, &sum.Status); err != nil {
		return TogetherSummary{}, err
	}
	rows, err := s.pool.Query(ctx,
		`SELECT p.id, p.handle, p.display_name, (SELECT a.updated_at FROM user_avatars a WHERE a.user_id = p.id),
		        tp.status, l.id::text, l.duration_seconds,
		        COALESCE(v.set_count, 0), COALESCE(v.volume_lb, 0), COALESCE(v.volume_kg, 0)
		 FROM together_participants tp
		 JOIN user_profiles p ON p.id = tp.user_id
		 LEFT JOIN LATERAL (
		     SELECT wl.id, wl.duration_seconds FROM workout_logs wl
		     WHERE wl.together_session_id = tp.session_id AND wl.created_by = tp.user_id
		     ORDER BY wl.created_at DESC, wl.id DESC LIMIT 1
		 ) l ON true
		 LEFT JOIN LATERAL (
		     SELECT COUNT(sl.id)::int AS set_count, `+logVolumeLbSQL+` AS volume_lb, `+logVolumeKgSQL+` AS volume_kg
		     FROM set_logs sl WHERE sl.workout_log_id = l.id
		 ) v ON true
		 WHERE tp.session_id = $2 AND tp.status <> 'invited' AND `+visibleToViewer+`
		 ORDER BY l.id IS NULL, tp.joined_at NULLS LAST, p.id`,
		userID, sessionID,
	)
	if err != nil {
		return TogetherSummary{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var e TogetherSummaryEntry
		u := &e.User
		if err := rows.Scan(&u.ID, &u.Handle, &u.DisplayName, &u.AvatarUpdatedAt, &e.Status, &e.WorkoutLogID,
			&e.DurationSeconds, &e.SetCount, &e.VolumeLb, &e.VolumeKg); err != nil {
			return TogetherSummary{}, err
		}
		sum.Participants = append(sum.Participants, e)
	}
	if err := rows.Err(); err != nil {
		return TogetherSummary{}, err
	}
	rows.Close()
	for i := range sum.Participants {
		e := &sum.Participants[i]
		if e.WorkoutLogID == nil {
			continue
		}
		records, err := s.records.SetByLog(ctx, e.User.ID, *e.WorkoutLogID)
		if err != nil {
			return TogetherSummary{}, err
		}
		e.PRCount = len(records)
	}
	return sum, nil
}

// TogetherMembership is a session someone has a place in, as the partner
// bot polls them.
type TogetherMembership struct {
	SessionID string
	Status    string
	Member    string
}

// Memberships lists the sessions userID is invited to that can still be
// joined, and those they are joined to that are live or finished.
func (s *TogetherStore) Memberships(ctx context.Context, userID string) ([]TogetherMembership, error) {
	if err := abandonStale(ctx, s.pool, s.now()); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx,
		`SELECT s.id, s.status, p.status FROM together_participants p
		 JOIN together_sessions s ON s.id = p.session_id
		 WHERE p.user_id = $1
		   AND ((p.status = 'invited' AND s.status IN ('lobby', 'active'))
		     OR (p.status = 'joined' AND s.status IN ('lobby', 'active', 'finished')))
		 ORDER BY s.created_at, s.id`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (TogetherMembership, error) {
		var m TogetherMembership
		err := row.Scan(&m.SessionID, &m.Status, &m.Member)
		return m, err
	})
}

// TogetherOwnLog is the workout log userID's own set events in a session
// make: their session copy, the session's length, and one set per step they
// logged and did not skip, numbered per exercise in step order.
type TogetherOwnLog struct {
	WorkoutID       *string
	DurationSeconds int
	Sets            []SetLogInput
}

// OwnLog builds the log the partner bot saves when a session it joined
// finishes, so it is named on the others' posts as anyone who saved a log
// is. Someone with no place in the session is pgx.ErrNoRows.
func (s *TogetherStore) OwnLog(ctx context.Context, userID, sessionID string) (TogetherOwnLog, error) {
	var out TogetherOwnLog
	if err := s.pool.QueryRow(ctx,
		`SELECT p.workout_id::text,
		        COALESCE(GREATEST(EXTRACT(EPOCH FROM COALESCE(s.ended_at, $3) - s.started_at), 0)::int, 0)
		 FROM together_participants p JOIN together_sessions s ON s.id = p.session_id
		 WHERE p.session_id = $1 AND p.user_id = $2`,
		sessionID, userID, s.now(),
	).Scan(&out.WorkoutID, &out.DurationSeconds); err != nil {
		return TogetherOwnLog{}, err
	}
	rows, err := s.pool.Query(ctx,
		`SELECT COALESCE(exercise_name, ''), weight::float8, COALESCE(weight_unit, 'lb'), reps
		 FROM together_set_events
		 WHERE session_id = $1 AND user_id = $2 AND NOT skipped
		 ORDER BY step_index`,
		sessionID, userID,
	)
	if err != nil {
		return TogetherOwnLog{}, err
	}
	defer rows.Close()
	numbers := map[string]int{}
	out.Sets = []SetLogInput{}
	for rows.Next() {
		var in SetLogInput
		if err := rows.Scan(&in.MovementName, &in.Weight, &in.WeightUnit, &in.Reps); err != nil {
			return TogetherOwnLog{}, err
		}
		numbers[in.MovementName]++
		in.SetNumber = numbers[in.MovementName]
		out.Sets = append(out.Sets, in)
	}
	return out, rows.Err()
}
