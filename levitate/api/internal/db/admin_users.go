package db

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	authkitdb "github.com/Spinner-Industries/levitate/auth-kit/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

var (
	// ErrAdminSelfTarget rejects an admin changing their own role or suspending
	// or deleting themselves; their own account goes through /users/me.
	ErrAdminSelfTarget = errors.New("admins cannot change their own role, suspend, or delete themselves")
	// ErrLastAdmin rejects demoting or deleting the only remaining admin.
	ErrLastAdmin = errors.New("cannot demote or delete the last admin")
)

// adminGrantableTiers are the tiers an admin may grant on each axis. features
// stops at plus: pro is retired (ADR 064).
var adminGrantableTiers = map[string][]string{
	"features": {"plus"},
	"ai":       {"limited", "full"},
	"coaching": {"4", "10", "25"},
}

// ValidAdminEntitlementAxis reports whether axis is one an admin can grant on.
func ValidAdminEntitlementAxis(axis string) bool {
	_, ok := adminGrantableTiers[axis]
	return ok
}

// ValidAdminEntitlementTier reports whether an admin can grant tier on axis.
func ValidAdminEntitlementTier(axis, tier string) bool {
	for _, t := range adminGrantableTiers[axis] {
		if t == tier {
			return true
		}
	}
	return false
}

type AdminUser struct {
	ID               string     `json:"id"`
	Name             string     `json:"name"`
	Email            string     `json:"email"`
	Role             string     `json:"role"`
	SignInMethod     string     `json:"sign_in_method"`
	CreatedAt        time.Time  `json:"created_at"`
	TermsAcceptedAt  *time.Time `json:"terms_accepted_at"`
	SuspendedAt      *time.Time `json:"suspended_at"`
	SuspensionReason *string    `json:"suspension_reason"`
	// EffectiveEntitlements is what the entitlement checks see: the best
	// unexpired tier per axis, or the implicit max tier for an admin.
	EffectiveEntitlements []Entitlement `json:"effective_entitlements"`
}

type AdminUserAction struct {
	ID         string          `json:"id"`
	ActorID    *string         `json:"actor_id"`
	ActorEmail *string         `json:"actor_email"`
	Action     string          `json:"action"`
	Details    json.RawMessage `json:"details"`
	CreatedAt  time.Time       `json:"created_at"`
}

type AdminUserDetail struct {
	AdminUser
	Actions []AdminUserAction `json:"actions"`
	IsSelf  bool              `json:"is_self"`
	// EntitlementRows are every stored row, expired ones included, with the
	// source that wrote them.
	EntitlementRows []Entitlement `json:"entitlement_rows"`
}

// EntitlementGrant is one axis an admin sets; a nil ExpiresAt never expires.
type EntitlementGrant struct {
	Axis      string
	Tier      string
	ExpiresAt *time.Time
}

// AdminUserUpdate holds the fields a PATCH supplied; nil means unchanged.
type AdminUserUpdate struct {
	Name             *string
	Role             *string
	Suspended        *bool
	SuspensionReason *string
}

type AdminUserStore struct {
	pool querier
}

func NewAdminUserStore(pool querier) *AdminUserStore {
	return &AdminUserStore{pool: pool}
}

// A user with no profile row yet (it is created on first GET /user-profile)
// is listed as a plain user. The login email lives on users; the profile copy
// is only a fallback.
const adminUserSelect = `SELECT u.id, COALESCE(p.name, ''), COALESCE(NULLIF(u.email, ''), p.email, ''),
	COALESCE(p.role::text, 'user'), CASE WHEN u.apple_id IS NULL THEN 'password' ELSE 'apple' END,
	u.created_at, p.terms_accepted_at, p.suspended_at, p.suspension_reason
	FROM users u LEFT JOIN user_profiles p ON p.id = u.id`

const adminUserSearch = ` WHERE ($1::text = '' OR p.name ILIKE '%'||$1::text||'%'
	OR u.email ILIKE '%'||$1::text||'%' OR p.email ILIKE '%'||$1::text||'%')`

func scanAdminUser(row pgx.Row, user *AdminUser) error {
	return row.Scan(&user.ID, &user.Name, &user.Email, &user.Role, &user.SignInMethod,
		&user.CreatedAt, &user.TermsAcceptedAt, &user.SuspendedAt, &user.SuspensionReason)
}

// List returns users matching search on name or email, newest first, and the
// total number of matches.
func (s *AdminUserStore) List(ctx context.Context, search string, limit, offset int) ([]AdminUser, int, error) {
	var total int
	if err := s.pool.QueryRow(ctx,
		`SELECT count(*) FROM users u LEFT JOIN user_profiles p ON p.id = u.id`+adminUserSearch, escapeLike(search),
	).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.pool.Query(ctx,
		adminUserSelect+adminUserSearch+` ORDER BY u.created_at DESC, u.id LIMIT $2 OFFSET $3`,
		escapeLike(search), limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	users := []AdminUser{}
	ids := []string{}
	for rows.Next() {
		var user AdminUser
		if err := scanAdminUser(rows, &user); err != nil {
			return nil, 0, err
		}
		users = append(users, user)
		ids = append(ids, user.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	rows.Close()
	byUser, err := s.entitlementRowsFor(ctx, ids)
	if err != nil {
		return nil, 0, err
	}
	now := time.Now()
	for i := range users {
		users[i].EffectiveEntitlements = effectiveEntitlements(users[i].ID, users[i].Role, byUser[users[i].ID], now)
	}
	return users, total, nil
}

// Get returns one user and their most recent audit rows. A missing user is
// pgx.ErrNoRows.
func (s *AdminUserStore) Get(ctx context.Context, id string) (AdminUserDetail, error) {
	var detail AdminUserDetail
	if err := scanAdminUser(s.pool.QueryRow(ctx, adminUserSelect+` WHERE u.id = $1`, id), &detail.AdminUser); err != nil {
		return AdminUserDetail{}, err
	}
	actions, err := s.ListActions(ctx, id)
	if err != nil {
		return AdminUserDetail{}, err
	}
	detail.Actions = actions
	rows, err := s.entitlementRows(ctx, id)
	if err != nil {
		return AdminUserDetail{}, err
	}
	detail.EntitlementRows = rows
	detail.EffectiveEntitlements = effectiveEntitlements(id, detail.Role, rows, time.Now())
	return detail, nil
}

func (s *AdminUserStore) entitlementRows(ctx context.Context, userID string) ([]Entitlement, error) {
	byUser, err := s.entitlementRowsFor(ctx, []string{userID})
	if err != nil {
		return nil, err
	}
	if byUser[userID] == nil {
		return []Entitlement{}, nil
	}
	return byUser[userID], nil
}

// entitlementRowsFor returns every stored entitlement row for the given
// users, keyed by user and ordered by axis then source.
func (s *AdminUserStore) entitlementRowsFor(ctx context.Context, userIDs []string) (map[string][]Entitlement, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, user_id, axis, tier, expires_at, source, created_at, updated_at
		 FROM user_entitlements WHERE user_id = ANY($1::uuid[])
		 ORDER BY user_id, axis, source`, userIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]Entitlement{}
	for rows.Next() {
		var e Entitlement
		if err := rows.Scan(&e.ID, &e.UserID, &e.Axis, &e.Tier, &e.ExpiresAt, &e.Source, &e.CreatedAt, &e.UpdatedAt); err != nil {
			return nil, err
		}
		out[e.UserID] = append(out[e.UserID], e)
	}
	return out, rows.Err()
}

// effectiveEntitlements resolves rows the way EntitlementStore does: the
// highest-ranked unexpired row per axis, overlaid with an admin's implicit
// grants.
func effectiveEntitlements(userID, role string, rows []Entitlement, now time.Time) []Entitlement {
	out := []Entitlement{}
	best := map[string]int{}
	for _, e := range rows {
		if e.ExpiresAt != nil && !e.ExpiresAt.After(now) {
			continue
		}
		i, seen := best[e.Axis]
		switch {
		case !seen:
			best[e.Axis] = len(out)
			out = append(out, e)
		case TierRank(e.Axis, e.Tier) > TierRank(e.Axis, out[i].Tier):
			out[i] = e
		}
	}
	if role == UserRoleAdmin {
		return overlayAdminEntitlements(userID, out)
	}
	return out
}

// lockTargetProfile creates the target's profile row if it has none yet
// (entitlements reference it) and locks it. A missing user is pgx.ErrNoRows.
func lockTargetProfile(ctx context.Context, tx pgx.Tx, targetUserID string) (AdminUser, error) {
	if _, err := tx.Exec(ctx,
		`INSERT INTO user_profiles (id, email) SELECT id, email FROM users WHERE id = $1 ON CONFLICT (id) DO NOTHING`,
		targetUserID); err != nil {
		return AdminUser{}, err
	}
	var locked string
	if err := tx.QueryRow(ctx, `SELECT id FROM user_profiles WHERE id = $1 FOR UPDATE`, targetUserID).Scan(&locked); err != nil {
		return AdminUser{}, err
	}
	var current AdminUser
	err := scanAdminUser(tx.QueryRow(ctx, adminUserSelect+` WHERE u.id = $1`, targetUserID), &current)
	return current, err
}

type entitlementState struct {
	Tier      string     `json:"tier"`
	ExpiresAt *time.Time `json:"expires_at"`
}

// adminEntitlement returns the target's admin-sourced row on axis, or nil.
func adminEntitlement(ctx context.Context, tx pgx.Tx, targetUserID, axis string) (*entitlementState, error) {
	var state entitlementState
	err := tx.QueryRow(ctx,
		`SELECT tier, expires_at FROM user_entitlements WHERE user_id = $1 AND axis = $2 AND source = 'admin'`,
		targetUserID, axis).Scan(&state.Tier, &state.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &state, nil
}

// SetEntitlements upserts an admin-sourced row per grant and writes one
// "entitlement" audit row per axis that actually changed, all in one
// transaction. Rows from purchases or invites are never touched. A missing
// user is pgx.ErrNoRows.
func (s *AdminUserStore) SetEntitlements(ctx context.Context, actorID, targetUserID string, grants []EntitlementGrant) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	target, err := lockTargetProfile(ctx, tx, targetUserID)
	if err != nil {
		return err
	}
	for _, grant := range grants {
		before, err := adminEntitlement(ctx, tx, targetUserID, grant.Axis)
		if err != nil {
			return err
		}
		after := entitlementState{Tier: grant.Tier, ExpiresAt: grant.ExpiresAt}
		if before != nil && before.Tier == after.Tier && sameTime(before.ExpiresAt, after.ExpiresAt) {
			continue
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO user_entitlements (user_id, axis, tier, expires_at, source)
			 VALUES ($1, $2, $3, $4, 'admin')
			 ON CONFLICT (user_id, axis, source) DO UPDATE
			   SET tier = $3, expires_at = $4, updated_at = now()`,
			targetUserID, grant.Axis, grant.Tier, grant.ExpiresAt); err != nil {
			return err
		}
		if err := InsertAdminUserAction(ctx, tx, actorID, targetUserID, target.Email, "entitlement", map[string]any{
			"axis": grant.Axis, "before": before, "after": after,
		}); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// RevokeEntitlement deletes the target's admin-sourced row on axis and audits
// it; purchase and invite rows on the same axis stay. Revoking an axis with
// no admin row changes nothing and writes no audit row. A missing user is
// pgx.ErrNoRows.
func (s *AdminUserStore) RevokeEntitlement(ctx context.Context, actorID, targetUserID, axis string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	target, err := lockTargetProfile(ctx, tx, targetUserID)
	if err != nil {
		return err
	}
	before, err := adminEntitlement(ctx, tx, targetUserID, axis)
	if err != nil || before == nil {
		return err
	}
	if _, err := tx.Exec(ctx,
		`DELETE FROM user_entitlements WHERE user_id = $1 AND axis = $2 AND source = 'admin'`,
		targetUserID, axis); err != nil {
		return err
	}
	if err := InsertAdminUserAction(ctx, tx, actorID, targetUserID, target.Email, "entitlement", map[string]any{
		"axis": axis, "before": before, "after": nil,
	}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func sameTime(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Equal(*b)
}

// ListActions returns the 50 most recent audit rows for a user, newest first.
// It works for deleted users too: the rows carry no foreign key.
func (s *AdminUserStore) ListActions(ctx context.Context, targetUserID string) ([]AdminUserAction, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT a.id, a.actor_id, actor.email, a.action, a.details, a.created_at
		 FROM admin_user_actions a LEFT JOIN users actor ON actor.id = a.actor_id
		 WHERE a.target_user_id = $1
		 ORDER BY a.created_at DESC, a.id
		 LIMIT 50`, targetUserID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	actions := []AdminUserAction{}
	for rows.Next() {
		var action AdminUserAction
		if err := rows.Scan(&action.ID, &action.ActorID, &action.ActorEmail, &action.Action, &action.Details, &action.CreatedAt); err != nil {
			return nil, err
		}
		actions = append(actions, action)
	}
	return actions, rows.Err()
}

// Update applies an admin's changes to another user and writes one audit row
// per field that actually changed, all in one transaction. A missing user is
// pgx.ErrNoRows.
func (s *AdminUserStore) Update(ctx context.Context, actorID, targetUserID string, update AdminUserUpdate) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	// Admin rows are locked before the target's, the same order a delete
	// takes them in, so two concurrent demotions cannot deadlock.
	adminCount := 0
	if update.Role != nil {
		if adminCount, err = lockAdminCount(ctx, tx); err != nil {
			return err
		}
	}
	current, err := lockTargetProfile(ctx, tx, targetUserID)
	if err != nil {
		return err
	}

	name, role := current.Name, current.Role
	suspended, reason := current.SuspendedAt != nil, current.SuspensionReason
	type change struct {
		action  string
		details map[string]any
	}
	var changes []change
	if update.Name != nil && *update.Name != current.Name {
		name = *update.Name
		changes = append(changes, change{"name_change", map[string]any{"before": current.Name, "after": name}})
	}
	if update.Role != nil && *update.Role != current.Role {
		if actorID == targetUserID {
			return ErrAdminSelfTarget
		}
		if current.Role == UserRoleAdmin && adminCount <= 1 {
			return ErrLastAdmin
		}
		role = *update.Role
		changes = append(changes, change{"role_change", map[string]any{"before": current.Role, "after": role}})
	}
	if update.Suspended != nil {
		switch {
		case *update.Suspended && actorID == targetUserID:
			return ErrAdminSelfTarget
		case *update.Suspended && (!suspended || current.SuspensionReason == nil || *current.SuspensionReason != *update.SuspensionReason):
			changes = append(changes, change{"suspend", map[string]any{"before": current.SuspensionReason, "after": *update.SuspensionReason}})
			suspended, reason = true, update.SuspensionReason
		case !*update.Suspended && suspended:
			changes = append(changes, change{"unsuspend", map[string]any{"before": current.SuspensionReason, "after": nil}})
			suspended, reason = false, nil
		}
	}
	if len(changes) == 0 {
		return tx.Commit(ctx)
	}

	if _, err := tx.Exec(ctx,
		`UPDATE user_profiles
		 SET name = $2, role = $3::text::user_role,
		     suspended_at = CASE WHEN $4::bool THEN COALESCE(suspended_at, now()) END,
		     suspension_reason = $5, updated_at = now()
		 WHERE id = $1`,
		targetUserID, name, role, suspended, reason); err != nil {
		return err
	}
	for _, c := range changes {
		if err := InsertAdminUserAction(ctx, tx, actorID, targetUserID, current.Email, c.action, c.details); err != nil {
			return err
		}
		// A suspension or a role change signs the user out everywhere
		// (#3389), so no session outlives the decision.
		if c.action == "suspend" || c.action == "role_change" {
			if err := authkitdb.BumpTokenGeneration(ctx, tx, targetUserID); err != nil {
				return err
			}
		}
	}
	return tx.Commit(ctx)
}

type execer interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

// InsertAdminUserAction writes one audit row. target_email is a snapshot so a
// deleted user stays identifiable.
func InsertAdminUserAction(ctx context.Context, q execer, actorID, targetUserID, targetEmail, action string, details map[string]any) error {
	encoded, err := json.Marshal(details)
	if err != nil {
		return err
	}
	_, err = q.Exec(ctx,
		`INSERT INTO admin_user_actions (actor_id, target_user_id, target_email, action, details)
		 VALUES ($1, $2, $3, $4, $5)`,
		actorID, targetUserID, targetEmail, action, json.RawMessage(encoded))
	return err
}

// GuardLastAdmin returns ErrLastAdmin if targetUserID is the only admin. Run
// inside a transaction, it holds a lock on every admin row until commit, so a
// concurrent demotion or deletion cannot slip past the same check.
func GuardLastAdmin(ctx context.Context, tx pgx.Tx, targetUserID string) error {
	count, err := lockAdminCount(ctx, tx)
	if err != nil {
		return err
	}
	var isAdmin bool
	if err := tx.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM user_profiles WHERE id = $1 AND role = 'admin')`, targetUserID,
	).Scan(&isAdmin); err != nil {
		return err
	}
	if isAdmin && count <= 1 {
		return ErrLastAdmin
	}
	return nil
}

func lockAdminCount(ctx context.Context, tx pgx.Tx) (int, error) {
	var count int
	err := tx.QueryRow(ctx,
		`SELECT count(*) FROM (SELECT id FROM user_profiles WHERE role = 'admin' FOR UPDATE) admins`,
	).Scan(&count)
	return count, err
}
