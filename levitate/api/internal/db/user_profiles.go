package db

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	UserRoleUser  = "user"
	UserRoleAdmin = "admin"
)

type UserProfile struct {
	ID               string     `json:"id"`
	Name             string     `json:"name"`
	Email            string     `json:"email"`
	Role             string     `json:"role"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
	TermsAcceptedAt  *time.Time `json:"terms_accepted_at"`
	SuspendedAt      *time.Time `json:"suspended_at"`
	SuspensionReason *string    `json:"suspension_reason"`
	// ResistanceTrainingStartedOn is "YYYY-MM-DD", user-supplied.
	ResistanceTrainingStartedOn *string `json:"resistance_training_started_on"`
	// OnboardingCompletedAt and TrainingFocus are set by onboarding.
	OnboardingCompletedAt *time.Time `json:"onboarding_completed_at"`
	TrainingFocus         *string    `json:"training_focus"`
	// Public identity for the social layer.
	Handle             *string    `json:"handle"`
	DisplayName        *string    `json:"display_name"`
	Bio                *string    `json:"bio"`
	FollowApproval     bool       `json:"follow_approval"`
	ActivityVisibility string     `json:"activity_visibility"`
	AvatarUpdatedAt    *time.Time `json:"avatar_updated_at"`
	// ShareWorkoutsByDefault is where the finish screen's 'Share to followers'
	// toggle starts.
	ShareWorkoutsByDefault bool `json:"share_workouts_by_default"`
	// PublicCards lets anyone with a post's link see its summary on the
	// share-card page.
	PublicCards bool `json:"public_cards"`
	// BoardOptIn puts the user on their friends' weekly board.
	BoardOptIn bool `json:"board_opt_in"`
	// IncludeInGymStats counts the user in the totals of the gyms they belong
	// to.
	IncludeInGymStats bool `json:"include_in_gym_stats"`
}

// TrainingFocuses are the accepted values of UserProfile.TrainingFocus.
var TrainingFocuses = []string{"strength", "hypertrophy", "general", "sport"}

const userProfileCols = `id, name, email, role, created_at, updated_at, terms_accepted_at, suspended_at, suspension_reason,
	resistance_training_started_on::text, onboarding_completed_at, training_focus,
	handle, display_name, bio, follow_approval, activity_visibility,
	(SELECT a.updated_at FROM user_avatars a WHERE a.user_id = user_profiles.id),
	share_workouts_by_default, public_cards, board_opt_in, include_in_gym_stats`

func scanUserProfile(row interface{ Scan(...any) error }, p *UserProfile) error {
	return row.Scan(&p.ID, &p.Name, &p.Email, &p.Role, &p.CreatedAt, &p.UpdatedAt,
		&p.TermsAcceptedAt, &p.SuspendedAt, &p.SuspensionReason, &p.ResistanceTrainingStartedOn,
		&p.OnboardingCompletedAt, &p.TrainingFocus,
		&p.Handle, &p.DisplayName, &p.Bio, &p.FollowApproval, &p.ActivityVisibility, &p.AvatarUpdatedAt,
		&p.ShareWorkoutsByDefault, &p.PublicCards, &p.BoardOptIn, &p.IncludeInGymStats)
}

type UserProfileStore struct {
	pool *pgxpool.Pool
}

func NewUserProfileStore(pool *pgxpool.Pool) *UserProfileStore {
	return &UserProfileStore{pool: pool}
}

func (s *UserProfileStore) Get(ctx context.Context, userID string) (UserProfile, error) {
	var p UserProfile
	err := scanUserProfile(s.pool.QueryRow(ctx,
		`SELECT `+userProfileCols+` FROM user_profiles WHERE id = $1`,
		userID,
	), &p)
	return p, err
}

// Upsert creates or updates a user profile. Empty name or email retains the current value.
func (s *UserProfileStore) Upsert(ctx context.Context, userID, name, email string) (UserProfile, error) {
	var p UserProfile
	err := scanUserProfile(s.pool.QueryRow(ctx,
		`INSERT INTO user_profiles (id, name, email)
		 VALUES ($1, $2, $3)
		 ON CONFLICT (id) DO UPDATE
		   SET name       = COALESCE(NULLIF($2, ''), user_profiles.name),
		       email      = COALESCE(NULLIF($3, ''), user_profiles.email),
		       updated_at = now()
		 RETURNING `+userProfileCols,
		userID, name, email,
	), &p)
	return p, err
}

func (s *UserProfileStore) AcceptTerms(ctx context.Context, userID string) (UserProfile, error) {
	var p UserProfile
	err := scanUserProfile(s.pool.QueryRow(ctx,
		`UPDATE user_profiles SET terms_accepted_at = now() WHERE id = $1
		 RETURNING `+userProfileCols,
		userID,
	), &p)
	return p, err
}

// SetTrainingStart records when the user started resistance training; nil clears it.
func (s *UserProfileStore) SetTrainingStart(ctx context.Context, userID string, startedOn *time.Time) (UserProfile, error) {
	var p UserProfile
	err := scanUserProfile(s.pool.QueryRow(ctx,
		`UPDATE user_profiles SET resistance_training_started_on = $2::date, updated_at = now() WHERE id = $1
		 RETURNING `+userProfileCols,
		userID, startedOn,
	), &p)
	return p, err
}

// SetOnboarding sets the training focus (nil clears it) and, when completed is
// true, stamps onboarding_completed_at unless it is already set.
func (s *UserProfileStore) SetOnboarding(ctx context.Context, userID string, focus *string, completed bool) (UserProfile, error) {
	var p UserProfile
	err := scanUserProfile(s.pool.QueryRow(ctx,
		`UPDATE user_profiles
		 SET training_focus = $2,
		     onboarding_completed_at = CASE WHEN $3 THEN COALESCE(onboarding_completed_at, now()) ELSE onboarding_completed_at END,
		     updated_at = now()
		 WHERE id = $1
		 RETURNING `+userProfileCols,
		userID, focus, completed,
	), &p)
	return p, err
}

// GettingStarted is what the getting started checklist is worked out from:
// whether each step's rows exist, and when the card was dismissed.
type GettingStarted struct {
	// ScheduledWorkout is a row in scheduled_workouts or queued_workouts.
	ScheduledWorkout bool
	// FinishedSession is a workout log the user made.
	FinishedSession bool
	// AddedActivity is an activity from the add form, not an import.
	AddedActivity bool
	// ConnectedIntegration is a connection to one of the providers asked about.
	ConnectedIntegration bool
	DismissedAt          *time.Time
}

// GettingStarted reads the checklist's steps for userID. providers are the
// provider names a connection counts for. A user with no profile reads as not
// dismissed.
func (s *UserProfileStore) GettingStarted(ctx context.Context, userID string, providers []string) (GettingStarted, error) {
	var g GettingStarted
	err := s.pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM scheduled_workouts WHERE user_id = $1)
		        OR EXISTS (SELECT 1 FROM queued_workouts WHERE user_id = $1),
		        EXISTS (SELECT 1 FROM workout_logs WHERE created_by = $1),
		        EXISTS (SELECT 1 FROM activities WHERE user_id = $1 AND source = 'manual'),
		        EXISTS (SELECT 1 FROM integration_connections WHERE user_id = $1 AND provider = ANY($2::text[])),
		        (SELECT getting_started_dismissed_at FROM user_profiles WHERE id = $1)`,
		userID, providers,
	).Scan(&g.ScheduledWorkout, &g.FinishedSession, &g.AddedActivity, &g.ConnectedIntegration, &g.DismissedAt)
	return g, err
}

// DismissGettingStarted records that the user dismissed the getting started
// card, keeping the first time, and returns it. pgx.ErrNoRows when the user
// has no profile.
func (s *UserProfileStore) DismissGettingStarted(ctx context.Context, userID string) (time.Time, error) {
	var at time.Time
	err := s.pool.QueryRow(ctx,
		`UPDATE user_profiles SET getting_started_dismissed_at = COALESCE(getting_started_dismissed_at, now())
		 WHERE id = $1
		 RETURNING getting_started_dismissed_at`,
		userID,
	).Scan(&at)
	return at, err
}

// ErrHandleTaken is returned by UpdateIdentity when another profile already
// holds the handle (compared case-insensitively).
var ErrHandleTaken = errors.New("handle is taken")

// ActivityVisibilities are the accepted values of UserProfile.ActivityVisibility.
var ActivityVisibilities = []string{"followers", "private"}

const (
	DisplayNameMaxLen = 50
	BioMaxLen         = 160
)

var handlePattern = regexp.MustCompile(`^[a-z0-9_]{3,30}$`)

// NormalizeHandle trims, drops a leading "@" and lower-cases a handle, and
// reports whether the result is 3–30 letters, digits or underscores.
func NormalizeHandle(raw string) (string, bool) {
	h := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(raw), "@"))
	return h, handlePattern.MatchString(h)
}

// IdentityUpdate is a partial update of the public identity fields: a nil
// field is left as it is. An empty DisplayName or Bio clears it.
type IdentityUpdate struct {
	Handle                 *string
	DisplayName            *string
	Bio                    *string
	FollowApproval         *bool
	ActivityVisibility     *string
	ShareWorkoutsByDefault *bool
	PublicCards            *bool
	BoardOptIn             *bool
	IncludeInGymStats      *bool
}

// UpdateIdentity applies u to the user's profile. The handle must already be
// normalized; a handle held by another profile is ErrHandleTaken.
func (s *UserProfileStore) UpdateIdentity(ctx context.Context, userID string, u IdentityUpdate) (UserProfile, error) {
	var p UserProfile
	err := scanUserProfile(s.pool.QueryRow(ctx,
		`UPDATE user_profiles
		 SET handle              = COALESCE($2, handle),
		     display_name        = CASE WHEN $3::text IS NULL THEN display_name ELSE NULLIF($3, '') END,
		     bio                 = CASE WHEN $4::text IS NULL THEN bio ELSE NULLIF($4, '') END,
		     follow_approval     = COALESCE($5, follow_approval),
		     activity_visibility = COALESCE($6, activity_visibility),
		     share_workouts_by_default = COALESCE($7, share_workouts_by_default),
		     public_cards        = COALESCE($8, public_cards),
		     board_opt_in        = COALESCE($9, board_opt_in),
		     include_in_gym_stats = COALESCE($10, include_in_gym_stats),
		     updated_at          = now()
		 WHERE id = $1
		 RETURNING `+userProfileCols,
		userID, u.Handle, u.DisplayName, u.Bio, u.FollowApproval, u.ActivityVisibility, u.ShareWorkoutsByDefault, u.PublicCards, u.BoardOptIn, u.IncludeInGymStats,
	), &p)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "user_profiles_handle_lower_idx" {
		return p, ErrHandleTaken
	}
	return p, err
}

// PublicProfile is what any signed-in user may see of another user.
// FollowerCount and FollowingCount count active follows with profiles that are
// not suspended; FollowStatus is the viewer's follow of this profile
// ("pending", "active", or nil for none).
type PublicProfile struct {
	ID              string     `json:"id"`
	Handle          *string    `json:"handle"`
	DisplayName     *string    `json:"display_name"`
	Bio             *string    `json:"bio"`
	FollowApproval  bool       `json:"follow_approval"`
	AvatarUpdatedAt *time.Time `json:"avatar_updated_at"`
	FollowerCount   int        `json:"follower_count"`
	FollowingCount  int        `json:"following_count"`
	FollowStatus    *string    `json:"follow_status"`
}

// publicProfileCols reads the profile aliased p as the viewer ($1) sees it.
const publicProfileCols = `p.id, p.handle, p.display_name, p.bio, p.follow_approval,
	(SELECT a.updated_at FROM user_avatars a WHERE a.user_id = p.id),
	(SELECT count(*) FROM user_follows cf JOIN user_profiles cp ON cp.id = cf.follower_id
	  WHERE cf.followee_id = p.id AND cf.status = 'active' AND cp.suspended_at IS NULL),
	(SELECT count(*) FROM user_follows cf JOIN user_profiles cp ON cp.id = cf.followee_id
	  WHERE cf.follower_id = p.id AND cf.status = 'active' AND cp.suspended_at IS NULL),
	(SELECT vf.status FROM user_follows vf WHERE vf.follower_id = $1 AND vf.followee_id = p.id)`

// visibleToViewer hides suspended profiles and anyone the viewer ($1) has
// blocked or been blocked by. The target profile is aliased p.
const visibleToViewer = `p.suspended_at IS NULL
	AND NOT EXISTS (
		SELECT 1 FROM user_blocks b
		WHERE (b.blocker_user_id = $1 AND b.blocked_user_id = p.id)
		   OR (b.blocker_user_id = p.id AND b.blocked_user_id = $1))`

func scanPublicProfile(row interface{ Scan(...any) error }, p *PublicProfile) error {
	return row.Scan(&p.ID, &p.Handle, &p.DisplayName, &p.Bio, &p.FollowApproval, &p.AvatarUpdatedAt,
		&p.FollowerCount, &p.FollowingCount, &p.FollowStatus)
}

// GetPublic returns userID's public profile as viewerID sees it, or
// pgx.ErrNoRows when it does not exist, is suspended, or a block stands
// between the two.
func (s *UserProfileStore) GetPublic(ctx context.Context, viewerID, userID string) (PublicProfile, error) {
	var p PublicProfile
	err := scanPublicProfile(s.pool.QueryRow(ctx,
		`SELECT `+publicProfileCols+` FROM user_profiles p
		 WHERE p.id = $2 AND `+visibleToViewer,
		viewerID, userID,
	), &p)
	return p, err
}

// SearchPublic finds profiles with a handle by handle prefix or display-name
// substring, case-insensitively, excluding those GetPublic would hide.
// Exact handle matches sort first.
func (s *UserProfileStore) SearchPublic(ctx context.Context, viewerID, query string, limit int) ([]PublicProfile, error) {
	q := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(query), "@"))
	pattern := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(q)
	rows, err := s.pool.Query(ctx,
		`SELECT `+publicProfileCols+` FROM user_profiles p
		 WHERE p.handle IS NOT NULL
		   AND (lower(p.handle) LIKE $2::text || '%' OR lower(p.display_name) LIKE '%' || $2::text || '%')
		   AND `+visibleToViewer+`
		 ORDER BY lower(p.handle) = $3 DESC, lower(p.handle)
		 LIMIT $4`,
		viewerID, pattern, q, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	results := []PublicProfile{}
	for rows.Next() {
		var p PublicProfile
		if err := scanPublicProfile(rows, &p); err != nil {
			return nil, err
		}
		results = append(results, p)
	}
	return results, rows.Err()
}
