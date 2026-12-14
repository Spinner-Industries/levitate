package db

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

var (
	// ErrInviteGrantsAdminOnly rejects grants on an invite from a non-admin.
	ErrInviteGrantsAdminOnly = errors.New("only admins can attach grants to an invite")
	ErrInviteOwn             = errors.New("cannot redeem your own invite")
	ErrInviteAlreadyRedeemed = errors.New("invite already redeemed")
	ErrInviteExpired         = errors.New("invite has expired")
	ErrInviteUsedUp          = errors.New("invite has no uses left")
)

// inviteCodeAlphabet leaves out 0, O, 1 and I so a code read aloud or typed
// from a screenshot is unambiguous.
const inviteCodeAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

var inviteCodePattern = regexp.MustCompile(`^[A-HJ-NP-Z2-9]{8}$`)

// ValidInviteCode reports whether code has the shape of an invite code.
func ValidInviteCode(code string) bool {
	return inviteCodePattern.MatchString(code)
}

func newInviteCode() (string, error) {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	for i := range b {
		b[i] = inviteCodeAlphabet[int(b[i])%len(inviteCodeAlphabet)]
	}
	return string(b), nil
}

// InviteGrant is a tier an admin's invite gives whoever redeems it.
type InviteGrant struct {
	Axis string `json:"axis"`
	Tier string `json:"tier"`
}

type Invite struct {
	Code      string        `json:"code"`
	InviterID string        `json:"inviter_id"`
	Grants    []InviteGrant `json:"grants"`
	MaxUses   int           `json:"max_uses"`
	// Uses counts every redemption, including redeemers Redemptions leaves out.
	Uses        int                `json:"uses"`
	ExpiresAt   time.Time          `json:"expires_at"`
	CreatedAt   time.Time          `json:"created_at"`
	Redemptions []InviteRedemption `json:"redemptions"`
}

type InviteRedemption struct {
	RedeemedAt time.Time     `json:"redeemed_at"`
	User       PublicProfile `json:"user"`
}

// RedeemedInvite is what redeeming gave the caller: the inviter, now followed
// both ways, and the grants applied.
type RedeemedInvite struct {
	Code    string        `json:"code"`
	Inviter PublicProfile `json:"inviter"`
	Grants  []InviteGrant `json:"grants"`
}

const inviteCols = `i.code, i.inviter_id, i.grants, i.max_uses,
	(SELECT count(*) FROM invite_redemptions r WHERE r.invite_code = i.code),
	i.expires_at, i.created_at`

func scanInvite(row pgx.Row, inv *Invite) error {
	return row.Scan(&inv.Code, &inv.InviterID, &inv.Grants, &inv.MaxUses, &inv.Uses, &inv.ExpiresAt, &inv.CreatedAt)
}

type InviteStore struct {
	pool querier
}

func NewInviteStore(pool querier) *InviteStore {
	return &InviteStore{pool: pool}
}

// Create makes an invite from inviterID with a fresh code. Grants are only
// allowed when the inviter is an admin (else ErrInviteGrantsAdminOnly).
func (s *InviteStore) Create(ctx context.Context, inviterID string, grants []InviteGrant, maxUses int, expiresAt time.Time) (Invite, error) {
	if grants == nil {
		grants = []InviteGrant{}
	}
	if len(grants) > 0 {
		var role string
		if err := s.pool.QueryRow(ctx, `SELECT role FROM user_profiles WHERE id = $1`, inviterID).Scan(&role); err != nil {
			return Invite{}, err
		}
		if role != UserRoleAdmin {
			return Invite{}, ErrInviteGrantsAdminOnly
		}
	}
	encoded, err := json.Marshal(grants)
	if err != nil {
		return Invite{}, err
	}
	// 32^8 codes make a collision vanishingly rare; retry the few times one
	// happens rather than fail the request.
	for attempt := 0; ; attempt++ {
		code, err := newInviteCode()
		if err != nil {
			return Invite{}, err
		}
		inv := Invite{Redemptions: []InviteRedemption{}}
		err = scanInvite(s.pool.QueryRow(ctx,
			`INSERT INTO invites AS i (code, inviter_id, grants, max_uses, expires_at)
			 VALUES ($1, $2, $3, $4, $5)
			 RETURNING `+inviteCols,
			code, inviterID, encoded, maxUses, expiresAt,
		), &inv)
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && attempt < 4 {
			continue
		}
		return inv, err
	}
}

// List returns inviterID's invites, newest first, each with its redemptions
// newest first. Redeemers the inviter cannot see (suspended, or a block
// either way) are left out of Redemptions but still counted in Uses.
func (s *InviteStore) List(ctx context.Context, inviterID string) ([]Invite, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+inviteCols+` FROM invites i WHERE i.inviter_id = $1 ORDER BY i.created_at DESC, i.code`,
		inviterID,
	)
	if err != nil {
		return nil, err
	}
	invites := []Invite{}
	byCode := map[string]int{}
	for rows.Next() {
		inv := Invite{Redemptions: []InviteRedemption{}}
		if err := scanInvite(rows, &inv); err != nil {
			rows.Close()
			return nil, err
		}
		byCode[inv.Code] = len(invites)
		invites = append(invites, inv)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	rows, err = s.pool.Query(ctx,
		`SELECT r.invite_code, r.redeemed_at, `+publicProfileCols+`
		 FROM invite_redemptions r
		 JOIN invites i ON i.code = r.invite_code
		 JOIN user_profiles p ON p.id = r.redeemer_id
		 WHERE i.inviter_id = $1 AND `+visibleToViewer+`
		 ORDER BY r.redeemed_at DESC, r.id`,
		inviterID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var code string
		var red InviteRedemption
		p := &red.User
		if err := rows.Scan(&code, &red.RedeemedAt, &p.ID, &p.Handle, &p.DisplayName, &p.Bio, &p.FollowApproval,
			&p.AvatarUpdatedAt, &p.FollowerCount, &p.FollowingCount, &p.FollowStatus); err != nil {
			return nil, err
		}
		inv := &invites[byCode[code]]
		inv.Redemptions = append(inv.Redemptions, red)
	}
	return invites, rows.Err()
}

// Delete removes inviterID's invite and its redemption records, so the code
// stops working; grants and follows already made stay. An invite that is not
// the inviter's is pgx.ErrNoRows.
func (s *InviteStore) Delete(ctx context.Context, inviterID, code string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM invites WHERE code = $1 AND inviter_id = $2`, code, inviterID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

// Redeem applies the invite for redeemerID in one transaction: records the
// redemption, writes each grant as a source 'invite' entitlement (never
// lowering a tier an earlier invite gave), and makes the inviter and redeemer
// actively follow each other, accepting any pending request between them.
// An unknown code, or one whose inviter is suspended or on either side of a
// block with the redeemer, is pgx.ErrNoRows.
func (s *InviteStore) Redeem(ctx context.Context, redeemerID, code string) (RedeemedInvite, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return RedeemedInvite{}, err
	}
	defer tx.Rollback(ctx)

	var inv Invite
	if err := scanInvite(tx.QueryRow(ctx,
		`SELECT `+inviteCols+`
		 FROM invites i JOIN user_profiles p ON p.id = i.inviter_id
		 WHERE i.code = $2 AND `+visibleToViewer+`
		 FOR UPDATE OF i`,
		redeemerID, code,
	), &inv); err != nil {
		return RedeemedInvite{}, err
	}
	if inv.InviterID == redeemerID {
		return RedeemedInvite{}, ErrInviteOwn
	}
	// Counted after the lock, in its own statement: the locking SELECT's
	// snapshot predates a redemption committed while it waited.
	var redeemed bool
	if err := tx.QueryRow(ctx,
		`SELECT count(*), bool_or(redeemer_id = $2) IS TRUE FROM invite_redemptions WHERE invite_code = $1`,
		code, redeemerID,
	).Scan(&inv.Uses, &redeemed); err != nil {
		return RedeemedInvite{}, err
	}
	if redeemed {
		return RedeemedInvite{}, ErrInviteAlreadyRedeemed
	}
	if !inv.ExpiresAt.After(time.Now()) {
		return RedeemedInvite{}, ErrInviteExpired
	}
	if inv.Uses >= inv.MaxUses {
		return RedeemedInvite{}, ErrInviteUsedUp
	}

	if _, err := tx.Exec(ctx,
		`INSERT INTO invite_redemptions (invite_code, redeemer_id) VALUES ($1, $2)`, code, redeemerID,
	); err != nil {
		return RedeemedInvite{}, err
	}
	for _, grant := range inv.Grants {
		var current string
		err := tx.QueryRow(ctx,
			`SELECT tier FROM user_entitlements WHERE user_id = $1 AND axis = $2 AND source = 'invite'
			   AND (expires_at IS NULL OR expires_at > now())`,
			redeemerID, grant.Axis,
		).Scan(&current)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return RedeemedInvite{}, err
		}
		if err == nil && TierRank(grant.Axis, current) >= TierRank(grant.Axis, grant.Tier) {
			continue
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO user_entitlements (user_id, axis, tier, source)
			 VALUES ($1, $2, $3, 'invite')
			 ON CONFLICT (user_id, axis, source) DO UPDATE
			   SET tier = $3, expires_at = NULL, updated_at = now()`,
			redeemerID, grant.Axis, grant.Tier,
		); err != nil {
			return RedeemedInvite{}, err
		}
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO user_follows (follower_id, followee_id, status, accepted_at)
		 VALUES ($1, $2, 'active', now()), ($2, $1, 'active', now())
		 ON CONFLICT (follower_id, followee_id) DO UPDATE
		   SET status = 'active', accepted_at = COALESCE(user_follows.accepted_at, now())`,
		redeemerID, inv.InviterID,
	); err != nil {
		return RedeemedInvite{}, err
	}

	result := RedeemedInvite{Code: code, Grants: inv.Grants}
	if err := scanPublicProfile(tx.QueryRow(ctx,
		`SELECT `+publicProfileCols+` FROM user_profiles p WHERE p.id = $2`,
		redeemerID, inv.InviterID,
	), &result.Inviter); err != nil {
		return RedeemedInvite{}, err
	}
	return result, tx.Commit(ctx)
}
