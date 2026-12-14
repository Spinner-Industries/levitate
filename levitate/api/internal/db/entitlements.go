package db

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// adminAxes are the entitlement axes an admin is implicitly maxed out on, listed
// in a stable order so ListEntitlements output is deterministic.
var adminAxes = []string{"features", "ai", "coaching"}

// adminTierForAxis returns the tier an admin implicitly holds on axis, or "" if
// the axis has no admin grant. Admins get the highest tier on every axis so an
// admin account always has full access regardless of purchases (issue #641).
func adminTierForAxis(axis string) string {
	switch axis {
	case "features":
		return "plus"
	case "ai":
		return "full"
	case "coaching":
		return "25" // top coaching tier
	}
	return ""
}

// overlayAdminEntitlements replaces any real entitlement on an admin axis with
// the admin's implicit max-tier grant, while preserving real entitlements on any
// other axis.
func overlayAdminEntitlements(userID string, real []Entitlement) []Entitlement {
	result := make([]Entitlement, 0, len(real)+len(adminAxes))
	for _, axis := range adminAxes {
		result = append(result, Entitlement{UserID: userID, Axis: axis, Tier: adminTierForAxis(axis), Source: "admin"})
	}
	for _, e := range real {
		if adminTierForAxis(e.Axis) == "" {
			result = append(result, e)
		}
	}
	return result
}

type Entitlement struct {
	ID        string     `json:"id"`
	UserID    string     `json:"user_id"`
	Axis      string     `json:"axis"`
	Tier      string     `json:"tier"`
	ExpiresAt *time.Time `json:"expires_at"`
	Source    string     `json:"source"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}

type EntitlementStore struct {
	pool *pgxpool.Pool
}

func NewEntitlementStore(pool *pgxpool.Pool) *EntitlementStore {
	return &EntitlementStore{pool: pool}
}

// TierRank returns a numeric rank for (axis, tier) so that higher = more permissive.
// Unknown combinations return 0.
func TierRank(axis, tier string) int {
	switch axis {
	case "features":
		// pro is retired (ADR 064); a stray row still reads as plus.
		switch tier {
		case "plus", "pro":
			return 1
		}
	case "ai":
		switch tier {
		case "limited":
			return 1
		case "full":
			return 2
		}
	case "coaching":
		if n, err := strconv.Atoi(tier); err == nil {
			return n
		}
	}
	return 0
}

// isAdmin reports whether the user's profile role is admin. A missing profile
// row is treated as non-admin (not an error).
func (s *EntitlementStore) isAdmin(ctx context.Context, userID string) (bool, error) {
	var role string
	err := s.pool.QueryRow(ctx,
		`SELECT role FROM user_profiles WHERE id = $1`, userID,
	).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return role == UserRoleAdmin, nil
}

func (s *EntitlementStore) GetEntitlement(ctx context.Context, userID, axis string) (*Entitlement, error) {
	// Admins are implicitly entitled to the maximum tier on every axis, so an
	// admin account always passes entitlement checks regardless of purchases.
	admin, err := s.isAdmin(ctx, userID)
	if err != nil {
		return nil, err
	}
	if admin {
		if tier := adminTierForAxis(axis); tier != "" {
			return &Entitlement{UserID: userID, Axis: axis, Tier: tier, Source: "admin"}, nil
		}
	}

	rows, err := s.pool.Query(ctx,
		`SELECT id, user_id, axis, tier, expires_at, source, created_at, updated_at
		 FROM user_entitlements
		 WHERE user_id = $1 AND axis = $2
		   AND (expires_at IS NULL OR expires_at > NOW())`,
		userID, axis,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var best *Entitlement
	bestRank := -1
	for rows.Next() {
		var e Entitlement
		if err := rows.Scan(&e.ID, &e.UserID, &e.Axis, &e.Tier, &e.ExpiresAt, &e.Source, &e.CreatedAt, &e.UpdatedAt); err != nil {
			return nil, err
		}
		r := TierRank(axis, e.Tier)
		if best == nil || r > bestRank {
			best = &e
			bestRank = r
		}
	}
	return best, rows.Err()
}

func (s *EntitlementStore) ListEntitlements(ctx context.Context, userID string) ([]Entitlement, error) {
	// Resolve admin status before opening the entitlements cursor so the two
	// queries never contend for the same pooled connection.
	admin, err := s.isAdmin(ctx, userID)
	if err != nil {
		return nil, err
	}

	rows, err := s.pool.Query(ctx,
		`SELECT id, user_id, axis, tier, expires_at, source, created_at, updated_at
		 FROM user_entitlements
		 WHERE user_id = $1
		   AND (expires_at IS NULL OR expires_at > NOW())
		 ORDER BY axis, source`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []Entitlement{}
	for rows.Next() {
		var e Entitlement
		if err := rows.Scan(&e.ID, &e.UserID, &e.Axis, &e.Tier, &e.ExpiresAt, &e.Source, &e.CreatedAt, &e.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Admins report the implicit max tier on every admin axis so the client sees
	// full access, consistent with the server-side checks in GetEntitlement.
	if admin {
		return overlayAdminEntitlements(userID, out), nil
	}
	return out, nil
}

func (s *EntitlementStore) UpsertEntitlement(ctx context.Context, e Entitlement) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO user_entitlements (user_id, axis, tier, expires_at, source)
		 VALUES ($1, $2, $3, $4, $5)
		 ON CONFLICT (user_id, axis, source) DO UPDATE
		   SET tier       = $3,
		       expires_at = $4,
		       updated_at = now()`,
		e.UserID, e.Axis, e.Tier, e.ExpiresAt, e.Source,
	)
	return err
}

func (s *EntitlementStore) DeleteEntitlement(ctx context.Context, userID, axis, source string) error {
	_, err := s.pool.Exec(ctx,
		`DELETE FROM user_entitlements WHERE user_id = $1 AND axis = $2 AND source = $3`,
		userID, axis, source,
	)
	return err
}
