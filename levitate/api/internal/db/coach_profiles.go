package db

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type CoachProfile struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	Bio         string     `json:"bio"`
	Specialties []string   `json:"specialties"`
	PhotoURL    *string    `json:"photo_url"`
	IsListed    bool       `json:"is_listed"`
	ApprovedAt  *time.Time `json:"approved_at,omitempty"`
	ApprovedBy  *string    `json:"approved_by,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

type coachProfileDB interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

type CoachProfileStore struct {
	db coachProfileDB
}

func NewCoachProfileStore(pool *pgxpool.Pool) *CoachProfileStore {
	return &CoachProfileStore{db: pool}
}

const coachProfileColumns = `cp.id, up.name, cp.bio, cp.specialties, cp.photo_url,
	cp.is_listed, cp.approved_at, cp.approved_by, cp.created_at, cp.updated_at`

func scanCoachProfile(row interface{ Scan(...any) error }, profile *CoachProfile) error {
	return row.Scan(
		&profile.ID, &profile.Name, &profile.Bio, &profile.Specialties, &profile.PhotoURL,
		&profile.IsListed, &profile.ApprovedAt, &profile.ApprovedBy,
		&profile.CreatedAt, &profile.UpdatedAt,
	)
}

func (s *CoachProfileStore) ListApproved(ctx context.Context) ([]CoachProfile, error) {
	rows, err := s.db.Query(ctx, `
		SELECT `+coachProfileColumns+`
		FROM coach_profiles cp
		JOIN user_profiles up ON up.id = cp.id
		WHERE cp.is_listed = true AND cp.approved_at IS NOT NULL
		ORDER BY up.name, cp.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var profiles []CoachProfile
	for rows.Next() {
		var profile CoachProfile
		if err := scanCoachProfile(rows, &profile); err != nil {
			return nil, err
		}
		profiles = append(profiles, profile)
	}
	return profiles, rows.Err()
}

func (s *CoachProfileStore) ListAll(ctx context.Context) ([]CoachProfile, error) {
	rows, err := s.db.Query(ctx, `
		SELECT `+coachProfileColumns+`
		FROM coach_profiles cp
		JOIN user_profiles up ON up.id = cp.id
		ORDER BY cp.approved_at NULLS FIRST, up.name, cp.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	profiles := []CoachProfile{}
	for rows.Next() {
		var profile CoachProfile
		if err := scanCoachProfile(rows, &profile); err != nil {
			return nil, err
		}
		profiles = append(profiles, profile)
	}
	return profiles, rows.Err()
}

func (s *CoachProfileStore) GetApproved(ctx context.Context, id string) (CoachProfile, error) {
	var profile CoachProfile
	err := scanCoachProfile(s.db.QueryRow(ctx, `
		SELECT `+coachProfileColumns+`
		FROM coach_profiles cp
		JOIN user_profiles up ON up.id = cp.id
		WHERE cp.id = $1 AND cp.is_listed = true AND cp.approved_at IS NOT NULL`, id), &profile)
	return profile, err
}

func (s *CoachProfileStore) Create(ctx context.Context, id, bio string, specialties []string, photoURL *string, isListed, approved bool, adminID string) (CoachProfile, error) {
	var profile CoachProfile
	err := scanCoachProfile(s.db.QueryRow(ctx, `
		WITH inserted AS (
			INSERT INTO coach_profiles (id, bio, specialties, photo_url, is_listed, approved_at, approved_by)
			VALUES ($1, $2, $3, $4, $5,
				CASE WHEN $6 THEN now() ELSE NULL END,
				CASE WHEN $6 THEN $7::uuid ELSE NULL END)
			RETURNING *
		)
		SELECT i.id, up.name, i.bio, i.specialties, i.photo_url, i.is_listed,
			i.approved_at, i.approved_by, i.created_at, i.updated_at
		FROM inserted i JOIN user_profiles up ON up.id = i.id`,
		id, bio, specialties, photoURL, isListed, approved, adminID), &profile)
	return profile, err
}

func (s *CoachProfileStore) Update(ctx context.Context, id, bio string, specialties []string, photoURL *string, isListed, approved bool, adminID string) (CoachProfile, error) {
	var profile CoachProfile
	err := scanCoachProfile(s.db.QueryRow(ctx, `
		WITH updated AS (
			UPDATE coach_profiles
			SET bio = $2, specialties = $3, photo_url = $4, is_listed = $5,
				approved_at = CASE WHEN $6 AND approved_at IS NULL THEN now() WHEN $6 THEN approved_at ELSE NULL END,
				approved_by = CASE WHEN $6 AND approved_at IS NULL THEN $7::uuid WHEN $6 THEN approved_by ELSE NULL END,
				updated_at = now()
			WHERE id = $1
			RETURNING *
		)
		SELECT u.id, up.name, u.bio, u.specialties, u.photo_url, u.is_listed,
			u.approved_at, u.approved_by, u.created_at, u.updated_at
		FROM updated u JOIN user_profiles up ON up.id = u.id`,
		id, bio, specialties, photoURL, isListed, approved, adminID), &profile)
	return profile, err
}
