package db

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Exercise families (ADR 040): a family is the exercise ("Deadlift") and each
// exercises row is one equipment version of it. exercises.movement_id is kept
// equal to the family's movement_id by the writes in this file. A family's
// pose is its own if set, else its movement's (ADR 055) once the family is
// reviewed (#3259); a custom family's is only its own, and a catalog family
// without a pose of its own still at generated, or at none (#3134), has none.

// ExerciseFamilyConflictError reports an update that would give a catalog
// family the name and movement of another catalog family.
type ExerciseFamilyConflictError struct {
	FamilyID string `json:"family_id"`
}

func (e *ExerciseFamilyConflictError) Error() string {
	return "another catalog exercise family has this name and movement"
}

// ErrFamilyMovementNotFound rejects moving a family to a movement that does not
// exist or is deleted.
var ErrFamilyMovementNotFound = errors.New("movement not found")

// ErrExerciseMovementInTrash rejects linking an exercise to a movement that is
// in the trash. Catalog reads hide every exercise under a trashed movement, so
// the write would make the exercise disappear.
var ErrExerciseMovementInTrash = errors.New("movement is in the trash")

type ExerciseFamily struct {
	ID            string                  `json:"id"`
	Name          string                  `json:"name"`
	MovementID    *string                 `json:"movement_id"`
	MovementName  *string                 `json:"movement_name"`
	Notes         *string                 `json:"notes"`
	Instructions  *string                 `json:"instructions"`
	IsCustom      bool                    `json:"is_custom"`
	CatalogStatus string                  `json:"catalog_status"`
	CreatedBy     *string                 `json:"created_by"`
	CreatedAt     time.Time               `json:"created_at"`
	UpdatedAt     time.Time               `json:"updated_at"`
	Pose          *Pose                   `json:"pose"`
	PoseSource    *string                 `json:"pose_source"`
	Aliases       []string                `json:"aliases"`
	Versions      []ExerciseFamilyVersion `json:"versions"`
}

// ExerciseFamilyVersion is one equipment version (exercises row) of a family.
type ExerciseFamilyVersion struct {
	ExerciseID     string  `json:"exercise_id"`
	Name           string  `json:"name"`
	EquipmentType  string  `json:"equipment_type"`
	ResistanceType *string `json:"resistance_type"`
	WeightType     *string `json:"weight_type"`
	BandTypeID     *string `json:"band_type_id"`
	MachineTypeID  *string `json:"machine_type_id"`
	EquipmentID    *string `json:"equipment_id"`
	IsBilateral    bool    `json:"is_bilateral"`
	Laterality     string  `json:"laterality"`
	IsCustom       bool    `json:"is_custom"`
	CatalogStatus  string  `json:"catalog_status"`
}

// ExerciseFamilyUpdate is an admin edit of a family; nil fields keep the
// stored value. Aliases replaces the family's aliases and AddAliases adds the
// ones it lacks (ADR 068).
type ExerciseFamilyUpdate struct {
	Name         *string
	MovementID   *string
	Notes        *string
	Instructions *string
	Aliases      *[]string
	AddAliases   []string
}

type ExerciseFamilyStore struct {
	pool *pgxpool.Pool
}

func NewExerciseFamilyStore(pool *pgxpool.Pool) *ExerciseFamilyStore {
	return &ExerciseFamilyStore{pool: pool}
}

const exerciseFamilyCols = `f.id, f.name, f.movement_id, (SELECT name FROM movements WHERE id = f.movement_id),
	f.notes, f.instructions, f.is_custom, f.catalog_status, f.created_by, f.created_at, f.updated_at,
	COALESCE(f.pose, (SELECT pose FROM movements WHERE id = f.movement_id AND NOT f.is_custom AND f.pose_status = 'reviewed')),
	CASE WHEN f.pose IS NOT NULL THEN 'family'
	     WHEN (SELECT pose FROM movements WHERE id = f.movement_id AND NOT f.is_custom AND f.pose_status = 'reviewed') IS NOT NULL THEN 'movement' END,
	ARRAY(SELECT a.alias FROM exercise_family_aliases a WHERE a.family_id = f.id ORDER BY lower(a.alias), a.alias)`

// visibleFamily and visibleVersion are the ADR 040 visibility rules for the
// user in $1: approved catalog rows, plus that user's own private rows.
const visibleFamily = `f.deleted_at IS NULL
	AND ((f.is_custom = false AND f.catalog_status = 'approved') OR (f.is_custom = true AND f.created_by = $1))`

const visibleVersion = `e.deleted_at IS NULL
	AND (e.catalog_status = 'approved' OR (e.is_custom = true AND e.created_by = $1))
	AND (e.movement_id IS NULL OR EXISTS (SELECT 1 FROM movements m WHERE m.id = e.movement_id AND m.deleted_at IS NULL))`

func scanExerciseFamily(ctx context.Context, row pgx.Row, f *ExerciseFamily) error {
	if err := row.Scan(&f.ID, &f.Name, &f.MovementID, &f.MovementName,
		&f.Notes, &f.Instructions, &f.IsCustom, &f.CatalogStatus, &f.CreatedBy, &f.CreatedAt, &f.UpdatedAt,
		&f.Pose, &f.PoseSource, &f.Aliases); err != nil {
		return err
	}
	if f.Aliases == nil {
		f.Aliases = []string{}
	}
	servePose(ctx, f.Pose)
	return nil
}

// List returns the families visible to userID that have at least one version
// visible to them, each with those versions, optionally only one movement's.
func (s *ExerciseFamilyStore) List(ctx context.Context, userID string, movementID *string) ([]ExerciseFamily, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+exerciseFamilyCols+`
		 FROM exercise_families f
		 WHERE `+visibleFamily+`
		   AND ($2::uuid IS NULL OR f.movement_id = $2)
		   AND EXISTS (SELECT 1 FROM exercises e WHERE e.family_id = f.id AND `+visibleVersion+`)
		 ORDER BY f.name, f.id`,
		userID, movementID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	families := []ExerciseFamily{}
	for rows.Next() {
		var f ExerciseFamily
		if err := scanExerciseFamily(ctx, rows, &f); err != nil {
			return nil, err
		}
		families = append(families, f)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := populateFamilyVersions(ctx, s.pool, userID, families); err != nil {
		return nil, err
	}
	return families, nil
}

// Get returns one family visible to userID with the versions visible to them,
// or pgx.ErrNoRows.
func (s *ExerciseFamilyStore) Get(ctx context.Context, id, userID string) (ExerciseFamily, error) {
	var f ExerciseFamily
	if err := scanExerciseFamily(ctx, s.pool.QueryRow(ctx,
		`SELECT `+exerciseFamilyCols+` FROM exercise_families f WHERE `+visibleFamily+` AND f.id = $2`,
		userID, id,
	), &f); err != nil {
		return ExerciseFamily{}, err
	}
	families := []ExerciseFamily{f}
	if err := populateFamilyVersions(ctx, s.pool, userID, families); err != nil {
		return ExerciseFamily{}, err
	}
	return families[0], nil
}

func populateFamilyVersions(ctx context.Context, q interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}, userID string, families []ExerciseFamily) error {
	if len(families) == 0 {
		return nil
	}
	ids := make([]string, len(families))
	byID := make(map[string]*ExerciseFamily, len(families))
	for i := range families {
		ids[i] = families[i].ID
		families[i].Versions = []ExerciseFamilyVersion{}
		byID[families[i].ID] = &families[i]
	}
	rows, err := q.Query(ctx,
		`SELECT e.family_id, e.id, e.name, e.resistance_type, e.weight_type, e.band_type_id, e.machine_type_id,
		        e.equipment_id, e.is_bilateral, e.laterality, e.is_custom, e.catalog_status
		 FROM exercises e
		 WHERE e.family_id = ANY($2::uuid[]) AND `+visibleVersion+`
		 ORDER BY e.is_custom, e.resistance_type NULLS FIRST, e.weight_type NULLS FIRST, e.created_at, e.id`,
		userID, ids,
	)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var familyID string
		var v ExerciseFamilyVersion
		if err := rows.Scan(&familyID, &v.ExerciseID, &v.Name, &v.ResistanceType, &v.WeightType, &v.BandTypeID,
			&v.MachineTypeID, &v.EquipmentID, &v.IsBilateral, &v.Laterality, &v.IsCustom, &v.CatalogStatus); err != nil {
			return err
		}
		v.EquipmentType = EquipmentType(v.ResistanceType, v.WeightType)
		f := byID[familyID]
		f.Versions = append(f.Versions, v)
	}
	return rows.Err()
}

// AdminUpdate edits any family. A rename renames its exercises and a movement
// change moves them, its family slots and the movement slots that relied on it
// (relinkMovementSlots) in the same transaction. A catalog family moved onto a
// movement that already has a catalog family of its name merges into it, and
// the result is that family; a rename that would collide with another catalog
// family returns *ExerciseFamilyConflictError. A catalog family renamed to
// another family's alias returns *FamilyAliasConflictError; renamed to one of
// its own, that alias becomes the name and is dropped. Aliases and AddAliases
// are written last, to the survivor of a merge, by writeFamilyAliases. The
// result is the family as userID sees it.
func (s *ExerciseFamilyStore) AdminUpdate(ctx context.Context, id, userID string, upd ExerciseFamilyUpdate) (ExerciseFamily, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return ExerciseFamily{}, err
	}
	defer tx.Rollback(ctx)

	var storedName string
	var storedMovementID *string
	var isCustom bool
	if err := tx.QueryRow(ctx,
		`SELECT name, movement_id, is_custom FROM exercise_families WHERE id = $1 AND deleted_at IS NULL FOR UPDATE`, id,
	).Scan(&storedName, &storedMovementID, &isCustom); err != nil {
		return ExerciseFamily{}, err
	}
	name, movementID := storedName, storedMovementID
	if upd.Name != nil {
		name = strings.TrimSpace(*upd.Name)
	}
	if upd.MovementID != nil {
		movementID = upd.MovementID
	}
	nameChanged := name != storedName
	if isCustom && ((upd.Aliases != nil && len(*upd.Aliases) > 0) || len(upd.AddAliases) > 0) {
		return ExerciseFamily{}, ErrAliasNotCatalog
	}
	movementChanged := (movementID == nil) != (storedMovementID == nil) ||
		(movementID != nil && *movementID != *storedMovementID)

	var movementName string
	if movementChanged {
		if err := tx.QueryRow(ctx,
			`SELECT name FROM movements WHERE id = $1 AND deleted_at IS NULL`, *movementID,
		).Scan(&movementName); errors.Is(err, pgx.ErrNoRows) {
			return ExerciseFamily{}, ErrFamilyMovementNotFound
		} else if err != nil {
			return ExerciseFamily{}, err
		}
	}

	// A catalog family moved onto a movement that already has a catalog
	// family of its name merges into that one (ADR 041); a rename that
	// collides is still a conflict.
	survivorID := ""
	if !isCustom && (nameChanged || movementChanged) {
		var otherID string
		err := tx.QueryRow(ctx,
			`SELECT id FROM exercise_families
			 WHERE id <> $1 AND is_custom = false AND deleted_at IS NULL
			   AND LOWER(name) = LOWER($2) AND movement_id IS NOT DISTINCT FROM $3
			 FOR UPDATE`,
			id, name, movementID,
		).Scan(&otherID)
		switch {
		case err == nil && movementChanged && !nameChanged:
			survivorID = otherID
		case err == nil:
			return ExerciseFamily{}, &ExerciseFamilyConflictError{FamilyID: otherID}
		case !errors.Is(err, pgx.ErrNoRows):
			return ExerciseFamily{}, err
		}
	}

	if !isCustom && nameChanged {
		ownerID, err := aliasOwner(ctx, tx, AliasKey(name))
		switch {
		case err != nil:
			return ExerciseFamily{}, err
		case ownerID == id:
			if _, err := tx.Exec(ctx,
				`DELETE FROM exercise_family_aliases WHERE family_id = $1 AND alias_key = $2`, id, AliasKey(name)); err != nil {
				return ExerciseFamily{}, err
			}
		case ownerID != "":
			return ExerciseFamily{}, &FamilyAliasConflictError{FamilyID: ownerID, Name: name}
		}
	}

	if movementChanged && storedMovementID != nil {
		target := id
		if survivorID != "" {
			target = survivorID
		}
		if err := relinkMovementSlots(ctx, tx, id, target, *storedMovementID, *movementID, movementName, !isCustom); err != nil {
			return ExerciseFamily{}, err
		}
	}

	if survivorID != "" {
		if _, err := tx.Exec(ctx,
			`UPDATE exercise_families SET notes = COALESCE($2, notes), instructions = COALESCE($3, instructions) WHERE id = $1`,
			id, upd.Notes, upd.Instructions,
		); err != nil {
			return ExerciseFamily{}, err
		}
		if err := mergeExerciseFamily(ctx, tx, id, survivorID, *movementID, movementName, userID); err != nil {
			return ExerciseFamily{}, err
		}
		id = survivorID
	} else if _, err := tx.Exec(ctx,
		`UPDATE exercise_families
		 SET name = $2, movement_id = $3, notes = COALESCE($4, notes), instructions = COALESCE($5, instructions), updated_at = now()
		 WHERE id = $1`,
		id, name, movementID, upd.Notes, upd.Instructions,
	); err != nil {
		return ExerciseFamily{}, err
	}
	if survivorID == "" && !isCustom && (nameChanged || movementChanged) {
		if err := resetFamilyFigure(ctx, tx, id); err != nil {
			return ExerciseFamily{}, err
		}
	}
	if nameChanged {
		if _, err := tx.Exec(ctx,
			`UPDATE exercises SET name = $2, updated_at = now() WHERE family_id = $1`, id, name,
		); err != nil {
			if isDuplicateNameErr(err) {
				return ExerciseFamily{}, ErrDuplicateName
			}
			return ExerciseFamily{}, err
		}
	}
	if movementChanged && survivorID == "" {
		for _, q := range []string{
			`UPDATE exercises SET movement_id = $2, movement_name = $3, updated_at = now() WHERE family_id = $1`,
			`UPDATE workout_exercises SET movement_id = $2, movement_name = $3 WHERE family_id = $1 AND slot_kind = 'family'`,
		} {
			if _, err := tx.Exec(ctx, q, id, movementID, movementName); err != nil {
				return ExerciseFamily{}, err
			}
		}
	}

	if upd.Aliases != nil || len(upd.AddAliases) > 0 {
		var familyName string
		if err := tx.QueryRow(ctx, `SELECT name FROM exercise_families WHERE id = $1`, id).Scan(&familyName); err != nil {
			return ExerciseFamily{}, err
		}
		if upd.Aliases != nil {
			if err := writeFamilyAliases(ctx, tx, id, familyName, userID, *upd.Aliases, true); err != nil {
				return ExerciseFamily{}, err
			}
		}
		if err := writeFamilyAliases(ctx, tx, id, familyName, userID, upd.AddAliases, false); err != nil {
			return ExerciseFamily{}, err
		}
	}

	var f ExerciseFamily
	if err := scanExerciseFamily(ctx, tx.QueryRow(ctx,
		`SELECT `+exerciseFamilyCols+` FROM exercise_families f WHERE f.id = $1`, id,
	), &f); err != nil {
		return ExerciseFamily{}, err
	}
	families := []ExerciseFamily{f}
	if err := populateFamilyVersions(ctx, tx, userID, families); err != nil {
		return ExerciseFamily{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return ExerciseFamily{}, err
	}
	return families[0], nil
}

// relinkMovementSlots carries movement slots on the family's old movement
// through a relink (ADR 041). A slot whose catalog options — approved,
// non-deleted catalog versions of the movement, minus its exclusions; private
// versions differ per user and are ignored — are all the family's becomes a
// family slot on targetFamilyID, keeping its sets, loads, exclusions and
// default. A slot that offered some of the family's versions alongside others
// follows them to the new movement. Slots that never offered the family stay,
// unless a catalog family's move leaves the old movement without catalog
// families, in which case they all follow. Call it before the family's
// exercises move: options are read from the old movement.
func relinkMovementSlots(ctx context.Context, tx pgx.Tx, familyID, targetFamilyID, fromMovementID, toMovementID, toMovementName string, catalog bool) error {
	const slotOptions = `
		WITH slots AS (
		  SELECT we.id, count(x.id) AS options, count(x.id) FILTER (WHERE x.family_id = $1) AS in_family
		  FROM workout_exercises we
		  LEFT JOIN exercises x ON x.movement_id = we.movement_id AND x.deleted_at IS NULL
		       AND x.is_custom = false AND x.catalog_status = 'approved'
		       AND NOT EXISTS (SELECT 1 FROM workout_exercise_exclusions wee
		                       WHERE wee.workout_exercise_id = we.id AND wee.exercise_id = x.id)
		  WHERE we.slot_kind = 'movement' AND we.movement_id = $2
		  GROUP BY we.id)`
	if _, err := tx.Exec(ctx, slotOptions+`
		UPDATE workout_exercises we
		SET slot_kind = 'family', family_id = $3, movement_id = $4, movement_name = $5,
		    exercise_name = (SELECT name FROM exercise_families WHERE id = $3),
		    default_exercise_id = CASE WHEN EXISTS (SELECT 1 FROM exercises x WHERE x.id = we.default_exercise_id AND x.family_id = $1)
		                               THEN we.default_exercise_id END
		FROM slots s
		WHERE we.id = s.id AND s.options > 0 AND s.options = s.in_family`,
		familyID, fromMovementID, targetFamilyID, toMovementID, toMovementName,
	); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, slotOptions+`
		UPDATE workout_exercises we
		SET movement_id = $3, movement_name = $4, exercise_name = $4
		FROM slots s
		WHERE we.id = s.id AND s.in_family > 0`,
		familyID, fromMovementID, toMovementID, toMovementName,
	); err != nil {
		return err
	}
	if !catalog {
		return nil
	}
	_, err := tx.Exec(ctx, `
		UPDATE workout_exercises
		SET movement_id = $3, movement_name = $4, exercise_name = $4
		WHERE slot_kind = 'movement' AND movement_id = $2
		  AND NOT EXISTS (SELECT 1 FROM exercise_families
		                  WHERE movement_id = $2 AND id <> $1 AND is_custom = false AND deleted_at IS NULL)`,
		familyID, fromMovementID, toMovementID, toMovementName)
	return err
}

// mergeExerciseFamily folds catalog family fromID into survivorID on
// movementID (ADR 041 family merge): the versions and family slots move, the
// survivor takes the merged family's notes and instructions only where its own
// are empty and all its aliases (ADR 068), the merged family is soft-deleted,
// and its pending suggestions are rejected. The suggestion being approved, if one led here, is locked by its
// approval and skipped.
func mergeExerciseFamily(ctx context.Context, tx pgx.Tx, fromID, survivorID, movementID, movementName, reviewerID string) error {
	var survivorName string
	if err := tx.QueryRow(ctx, `
		UPDATE exercise_families s
		SET notes = COALESCE(NULLIF(s.notes, ''), f.notes),
		    instructions = COALESCE(NULLIF(s.instructions, ''), f.instructions),
		    updated_at = now()
		FROM exercise_families f
		WHERE s.id = $1 AND f.id = $2
		RETURNING s.name`, survivorID, fromID,
	).Scan(&survivorName); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx,
		`UPDATE exercises SET family_id = $2, movement_id = $3, movement_name = $4, updated_at = now() WHERE family_id = $1`,
		fromID, survivorID, movementID, movementName); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx,
		`UPDATE workout_exercises SET family_id = $2, movement_id = $3, movement_name = $4, exercise_name = $5
		 WHERE family_id = $1 AND slot_kind = 'family'`,
		fromID, survivorID, movementID, movementName, survivorName); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx,
		`UPDATE exercise_family_aliases SET family_id = $2 WHERE family_id = $1`, fromID, survivorID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx,
		`UPDATE exercise_families SET deleted_at = now(), updated_at = now() WHERE id = $1`, fromID); err != nil {
		return err
	}
	return rejectCatalogSuggestionsFor(ctx, tx, fromID, &reviewerID,
		fmt.Sprintf("Merged into family %s (%s)", survivorName, survivorID))
}

// resetFamilyFigure puts a catalog family renamed or moved onto another
// movement back in the figure pass's queue (#3261): a verdict on its
// movement's figure (reviewed or none, with no pose of its own) was for its
// old name or movement, so it returns to generated and shows no figure until
// judged again, and its figure reviews are cleared so the pass takes it up.
// A pose of its own is kept with its status. Any write that renames or moves
// a family calls it in the write's transaction.
func resetFamilyFigure(ctx context.Context, tx pgx.Tx, familyID string) error {
	if _, err := tx.Exec(ctx,
		`UPDATE exercise_families SET pose_status = 'generated', updated_at = now()
		 WHERE id = $1 AND pose IS NULL AND pose_status <> 'generated' AND NOT is_custom`, familyID); err != nil {
		return err
	}
	_, err := tx.Exec(ctx,
		`DELETE FROM catalog_reviews WHERE entity_type = 'family_figure' AND entity_id = $1`, familyID)
	return err
}

// assignExerciseFamily puts an exercise in the family its name and movement
// belong to, by the backfill's rule: the catalog family with that name and
// movement if there is one; otherwise, for a private exercise, its creator's
// private family, and for a catalog exercise a new catalog family. Every
// exercise insert or update calls it in the write's transaction, which is what
// keeps exercises.movement_id equal to the family's. A catalog exercise whose
// name is another family's alias returns *FamilyAliasConflictError (ADR 068).
func assignExerciseFamily(ctx context.Context, tx pgx.Tx, exerciseID string) error {
	var name, catalogStatus string
	var movementID, createdBy, currentFamilyID *string
	var isCustom bool
	if err := tx.QueryRow(ctx,
		`SELECT TRIM(name), movement_id, is_custom, created_by, catalog_status, family_id FROM exercises WHERE id = $1`, exerciseID,
	).Scan(&name, &movementID, &isCustom, &createdBy, &catalogStatus, &currentFamilyID); err != nil {
		return err
	}

	// An exercise may stay under a movement that was trashed around it, but
	// it may not be moved onto one: a stale catalog suggestion did exactly
	// that to 27 exercises on 2026-12-07, hiding them from the catalog.
	if movementID != nil {
		var movedToTrash bool
		err := tx.QueryRow(ctx, `
			SELECT m.deleted_at IS NOT NULL AND NOT EXISTS (
			         SELECT 1 FROM exercise_families f WHERE f.id = $2 AND f.movement_id = m.id)
			FROM movements m WHERE m.id = $1`, movementID, currentFamilyID,
		).Scan(&movedToTrash)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if movedToTrash {
			return ErrExerciseMovementInTrash
		}
	}

	const sameKey = `deleted_at IS NULL AND LOWER(name) = LOWER($1) AND movement_id IS NOT DISTINCT FROM $2`
	familyID, err := lookupFamily(ctx, tx,
		`SELECT id FROM exercise_families WHERE is_custom = false AND `+sameKey, name, movementID)
	if err != nil {
		return err
	}
	// Nothing at the new name and movement yet. When only the movement
	// changed and this exercise is its family's one member, the family goes
	// with it, keeping its figure, text and aliases. A shared family stays
	// where it is and the exercise gets a family of its own below.
	if familyID == "" && currentFamilyID != nil {
		if familyID, err = lookupFamily(ctx, tx, `
			UPDATE exercise_families f SET movement_id = $2, updated_at = now()
			WHERE f.id = $3 AND f.deleted_at IS NULL AND f.is_custom = $4
			  AND LOWER(f.name) = LOWER($1)
			  AND ($4 = false OR f.created_by IS NOT DISTINCT FROM $5)
			  AND NOT EXISTS (SELECT 1 FROM exercises e WHERE e.family_id = f.id AND e.id <> $6)
			RETURNING f.id`,
			name, movementID, currentFamilyID, isCustom, createdBy, exerciseID); err != nil {
			return err
		}
		if familyID != "" {
			// Family slots carry their family's movement, as in a family
			// relink (AdminUpdate). Movement slots are left alone: they
			// offer whatever is on their movement, and this exercise has
			// simply stopped being one of the options.
			if _, err := tx.Exec(ctx, `
				UPDATE workout_exercises we
				SET movement_id = $2,
				    movement_name = COALESCE((SELECT m.name FROM movements m WHERE m.id = $2), e.movement_name)
				FROM exercises e
				WHERE e.id = $3 AND we.family_id = $1 AND we.slot_kind = 'family'`,
				familyID, movementID, exerciseID); err != nil {
				return err
			}
		}
	}
	if !isCustom {
		ownerID, err := aliasOwner(ctx, tx, AliasKey(name))
		if err != nil {
			return err
		}
		if ownerID != "" && ownerID != familyID {
			return &FamilyAliasConflictError{FamilyID: ownerID, Name: name}
		}
	}
	switch {
	case familyID != "":
		if !isCustom && catalogStatus == "approved" {
			if _, err := tx.Exec(ctx,
				`UPDATE exercise_families SET catalog_status = 'approved', updated_at = now()
				 WHERE id = $1 AND catalog_status <> 'approved'`, familyID); err != nil {
				return err
			}
		}
	case isCustom:
		if familyID, err = lookupFamily(ctx, tx,
			`SELECT id FROM exercise_families WHERE is_custom = true AND created_by IS NOT DISTINCT FROM $3 AND `+sameKey,
			name, movementID, createdBy); err != nil {
			return err
		}
		if familyID == "" {
			if err := tx.QueryRow(ctx,
				`INSERT INTO exercise_families (name, movement_id, is_custom, catalog_status, created_by)
				 VALUES ($1, $2, true, 'private', $3) RETURNING id`,
				name, movementID, createdBy,
			).Scan(&familyID); err != nil {
				return err
			}
		}
	default:
		// ON CONFLICT covers a concurrent writer creating the same family;
		// the lookup after it then sees that writer's row.
		if familyID, err = lookupFamily(ctx, tx,
			`INSERT INTO exercise_families (name, movement_id, is_custom, catalog_status, created_by)
			 VALUES ($1, $2, false, $3, $4) ON CONFLICT DO NOTHING RETURNING id`,
			name, movementID, catalogStatus, createdBy); err != nil {
			return err
		}
		if familyID == "" {
			if familyID, err = lookupFamily(ctx, tx,
				`SELECT id FROM exercise_families WHERE is_custom = false AND `+sameKey, name, movementID); err != nil {
				return err
			}
		}
	}

	_, err = tx.Exec(ctx,
		`UPDATE exercises SET family_id = $2 WHERE id = $1 AND family_id IS DISTINCT FROM $2`, exerciseID, familyID)
	return err
}

// lookupFamily runs a query returning at most one family id; "" means none.
func lookupFamily(ctx context.Context, tx pgx.Tx, sql string, args ...any) (string, error) {
	var id string
	err := tx.QueryRow(ctx, sql, args...).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return id, err
}
