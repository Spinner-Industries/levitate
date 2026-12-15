package db

import (
	"context"
	"errors"
	"math"
	"slices"

	"github.com/jackc/pgx/v5"
)

// Move and copy of an exercise, or a whole group, between workouts.

var (
	// ErrMoveSectionNotFound is a move's target section that the target
	// workout does not have; sections are created on their own endpoint.
	ErrMoveSectionNotFound = errors.New("the target workout has no such section")
	// ErrMoveGroupNotFound is a move's target group that is not in the
	// target workout.
	ErrMoveGroupNotFound = errors.New("the target workout has no such group")
)

// MoveTarget is where a moved or copied exercise or group goes.
type MoveTarget struct {
	WorkoutID string
	// Section or SectionID names the target section. An exercise joining a
	// group takes the group's section instead.
	Section   string
	SectionID *string
	// SupersetID is the group an exercise joins; nil leaves it standalone.
	// Ignored for a group.
	SupersetID *string
	// Position is 1-based among the target section's top-level items, or
	// among the group's members; 0 or past the end puts it last.
	Position int
	// Copy leaves the source alone and inserts a copy at the target.
	Copy bool
}

// MoveResult is both workouts after a move or copy, and the moved row's ID
// (the copy's, for a copy).
type MoveResult struct {
	ID     string        `json:"id"`
	Source WorkoutDetail `json:"source"`
	Target WorkoutDetail `json:"target"`
}

// lockMoveWorkouts locks the source and target in ID order. The target, and
// the source of a move, must be the latest version of a workout owned by
// userID (requireLatestOwnedVersion); the source of a copy only has to be
// visible to userID.
func lockMoveWorkouts(ctx context.Context, tx pgx.Tx, sourceID, targetID, userID string, copy bool) error {
	ids := []string{sourceID}
	if targetID != sourceID {
		ids = append(ids, targetID)
	}
	slices.Sort(ids)
	for _, id := range ids {
		if id == sourceID && id != targetID && copy {
			var ok bool
			if err := tx.QueryRow(ctx,
				`SELECT true FROM workouts w
				 WHERE w.id = $1 AND w.deleted_at IS NULL
				   AND NOT EXISTS (SELECT 1 FROM content_access_restrictions car
				                   WHERE car.content_type='workout' AND car.root_id=w.root_id AND car.owner_user_id <> $2::uuid)
				   AND `+workoutVisibleTo("$2")+`
				 FOR SHARE OF w`, id, userID,
			).Scan(&ok); err != nil {
				return err
			}
			continue
		}
		if err := requireLatestOwnedVersion(ctx, tx, id, userID); err != nil {
			return err
		}
	}
	return nil
}

// resolveMoveSection resolves the target section, a missing one being
// ErrMoveSectionNotFound.
func resolveMoveSection(ctx context.Context, tx pgx.Tx, workoutID, section string, sectionID *string) (string, string, error) {
	id, name, err := resolveWorkoutSection(ctx, tx, workoutID, section, sectionID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", ErrMoveSectionNotFound
	}
	return id, name, err
}

// MoveExercise moves exerciseID out of workoutID to to, keeping its row and
// so everything hanging off it, or copies it there when to.Copy is set. It is
// an in-place edit of both workouts, in one transaction.
func (s *WorkoutStore) MoveExercise(ctx context.Context, exerciseID, workoutID, userID string, to MoveTarget) (MoveResult, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return MoveResult{}, err
	}
	defer tx.Rollback(ctx)
	if err := lockMoveWorkouts(ctx, tx, workoutID, to.WorkoutID, userID, to.Copy); err != nil {
		return MoveResult{}, err
	}

	var oldGroup *string
	var oldSectionID string
	var isOptional bool
	if err := tx.QueryRow(ctx,
		`SELECT superset_id, section_id, is_optional FROM workout_exercises WHERE id=$1 AND workout_id=$2 FOR UPDATE`,
		exerciseID, workoutID,
	).Scan(&oldGroup, &oldSectionID, &isOptional); err != nil {
		return MoveResult{}, err
	}

	section, sectionID := to.Section, to.SectionID
	if to.SupersetID != nil {
		if err := tx.QueryRow(ctx,
			`SELECT section, section_id FROM workout_supersets WHERE id=$1 AND workout_id=$2`, *to.SupersetID, to.WorkoutID,
		).Scan(&section, &sectionID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return MoveResult{}, ErrMoveGroupNotFound
			}
			return MoveResult{}, err
		}
	}
	newSectionID, canonicalSection, err := resolveMoveSection(ctx, tx, to.WorkoutID, section, sectionID)
	if err != nil {
		return MoveResult{}, err
	}
	sameGroup := (oldGroup == nil && to.SupersetID == nil) || (oldGroup != nil && to.SupersetID != nil && *oldGroup == *to.SupersetID)
	if !to.Copy && !sameGroup {
		if err := ensureChoiceCanLoseMember(ctx, tx, oldGroup); err != nil {
			return MoveResult{}, err
		}
	}
	if err := validateChoiceAssignment(ctx, tx, to.SupersetID, isOptional); err != nil {
		return MoveResult{}, err
	}

	id := exerciseID
	if to.Copy {
		if id, err = copyWorkoutExercise(ctx, tx, exerciseID, to.WorkoutID, canonicalSection, &newSectionID, to.SupersetID, math.MaxInt32); err != nil {
			return MoveResult{}, err
		}
	} else if _, err := tx.Exec(ctx,
		`UPDATE workout_exercises
		 SET workout_id=$2, section=$3, section_id=$4, superset_id=$5, updated_at=now()
		 WHERE id=$1`,
		exerciseID, to.WorkoutID, canonicalSection, newSectionID, to.SupersetID,
	); err != nil {
		return MoveResult{}, err
	}

	p := placement{exerciseID: id, position: to.Position}
	if to.SupersetID != nil {
		p.groupID = *to.SupersetID
	}
	return s.finishMove(ctx, tx, id, workoutID, oldSectionID, to.WorkoutID, newSectionID, userID, p, to.Copy)
}

// MoveSuperset moves group supersetID and its members, in order, out of
// workoutID to to, keeping their rows, or copies them there when to.Copy is
// set.
func (s *WorkoutStore) MoveSuperset(ctx context.Context, supersetID, workoutID, userID string, to MoveTarget) (MoveResult, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return MoveResult{}, err
	}
	defer tx.Rollback(ctx)
	if err := lockMoveWorkouts(ctx, tx, workoutID, to.WorkoutID, userID, to.Copy); err != nil {
		return MoveResult{}, err
	}

	var oldSectionID string
	if err := tx.QueryRow(ctx,
		`SELECT section_id FROM workout_supersets WHERE id=$1 AND workout_id=$2 FOR UPDATE`, supersetID, workoutID,
	).Scan(&oldSectionID); err != nil {
		return MoveResult{}, err
	}
	newSectionID, canonicalSection, err := resolveMoveSection(ctx, tx, to.WorkoutID, to.Section, to.SectionID)
	if err != nil {
		return MoveResult{}, err
	}

	id := supersetID
	if to.Copy {
		if id, err = copyWorkoutSuperset(ctx, tx, supersetID, to.WorkoutID, canonicalSection, &newSectionID, math.MaxInt32); err != nil {
			return MoveResult{}, err
		}
		var members []string
		if err := scanStrings(ctx, tx, &members,
			`SELECT id::text FROM workout_exercises WHERE superset_id=$1 ORDER BY sort_order, created_at, id`, supersetID); err != nil {
			return MoveResult{}, err
		}
		for i, m := range members {
			if _, err := copyWorkoutExercise(ctx, tx, m, to.WorkoutID, canonicalSection, &newSectionID, &id, math.MaxInt32-len(members)+i); err != nil {
				return MoveResult{}, err
			}
		}
	} else {
		if _, err := tx.Exec(ctx,
			`UPDATE workout_supersets SET workout_id=$2, section=$3, section_id=$4, updated_at=now() WHERE id=$1`,
			supersetID, to.WorkoutID, canonicalSection, newSectionID,
		); err != nil {
			return MoveResult{}, err
		}
		if _, err := tx.Exec(ctx,
			`UPDATE workout_exercises SET workout_id=$2, section=$3, section_id=$4, updated_at=now() WHERE superset_id=$1`,
			supersetID, to.WorkoutID, canonicalSection, newSectionID,
		); err != nil {
			return MoveResult{}, err
		}
	}

	return s.finishMove(ctx, tx, id, workoutID, oldSectionID, to.WorkoutID, newSectionID, userID,
		placement{groupID: id, position: to.Position}, to.Copy)
}

// finishMove renumbers the section the item left and the one it joined,
// supersedes open suggestions on the workouts that changed, commits, and
// reads both workouts back.
func (s *WorkoutStore) finishMove(ctx context.Context, tx pgx.Tx, id, sourceID, sourceSectionID, targetID, targetSectionID, userID string, p placement, copy bool) (MoveResult, error) {
	if !copy && (sourceID != targetID || sourceSectionID != targetSectionID) {
		if err := layoutSection(ctx, tx, sourceID, sourceSectionID, placement{}); err != nil {
			return MoveResult{}, err
		}
	}
	if err := layoutSection(ctx, tx, targetID, targetSectionID, p); err != nil {
		return MoveResult{}, err
	}
	changed := []string{targetID}
	if !copy && sourceID != targetID {
		changed = append(changed, sourceID)
	}
	for _, w := range changed {
		if err := supersedeSuggestions(ctx, tx, w); err != nil {
			return MoveResult{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return MoveResult{}, err
	}

	res := MoveResult{ID: id}
	var err error
	if res.Source, err = s.GetWithExercises(ctx, sourceID, userID); err != nil {
		return MoveResult{}, err
	}
	if res.Target, err = s.GetWithExercises(ctx, targetID, userID); err != nil {
		return MoveResult{}, err
	}
	return res, nil
}

// placement puts one item of a section at a 1-based position: a top-level
// exercise (exerciseID), a group (groupID), or a member of a group (both).
// The zero placement only renumbers.
type placement struct {
	exerciseID, groupID string
	position            int
}

// layoutSection renumbers the exercises of one section of a workout densely
// from 0 after applying p. Exercises and groups share one order: a group
// sits at its lowest-ordered member, its members contiguous (as the apps
// lay a section out), so each group's sort_order becomes its index among the
// top-level items.
func layoutSection(ctx context.Context, tx pgx.Tx, workoutID, sectionID string, p placement) error {
	var groups []string
	if err := scanStrings(ctx, tx, &groups,
		`SELECT id::text FROM workout_supersets WHERE workout_id=$1 AND section_id=$2 ORDER BY sort_order, created_at, id`,
		workoutID, sectionID); err != nil {
		return err
	}
	rows, err := tx.Query(ctx,
		`SELECT id::text, superset_id::text FROM workout_exercises
		 WHERE workout_id=$1 AND section_id=$2 ORDER BY sort_order, created_at, id`, workoutID, sectionID)
	if err != nil {
		return err
	}
	type item struct {
		groupID string
		ids     []string
	}
	var items []*item
	byGroup := map[string]*item{}
	for _, g := range groups {
		byGroup[g] = &item{groupID: g}
	}
	for rows.Next() {
		var id string
		var group *string
		if err := rows.Scan(&id, &group); err != nil {
			rows.Close()
			return err
		}
		// A member being placed must not move its group by where it was.
		if p.groupID != "" && id == p.exerciseID {
			continue
		}
		if group != nil {
			if it, ok := byGroup[*group]; ok {
				if len(it.ids) == 0 {
					items = append(items, it)
				}
				it.ids = append(it.ids, id)
				continue
			}
		}
		items = append(items, &item{ids: []string{id}})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	// A group with no members has no position of its own: it goes last.
	for _, g := range groups {
		if len(byGroup[g].ids) == 0 {
			items = append(items, byGroup[g])
		}
	}

	at := func(n int) int {
		if p.position <= 0 || p.position > n {
			return n
		}
		return p.position - 1
	}
	switch {
	case p.exerciseID != "" && p.groupID != "":
		if it := byGroup[p.groupID]; it != nil {
			it.ids = slices.Insert(it.ids, at(len(it.ids)), p.exerciseID)
		}
	case p.exerciseID != "" || p.groupID != "":
		i := slices.IndexFunc(items, func(it *item) bool {
			if p.groupID != "" {
				return it.groupID == p.groupID
			}
			return it.groupID == "" && it.ids[0] == p.exerciseID
		})
		if i >= 0 {
			it := items[i]
			items = slices.Delete(items, i, i+1)
			items = slices.Insert(items, at(len(items)), it)
		}
	}

	order := 0
	for i, it := range items {
		for _, id := range it.ids {
			if _, err := tx.Exec(ctx, `UPDATE workout_exercises SET sort_order=$1 WHERE id=$2`, order, id); err != nil {
				return err
			}
			order++
		}
		if it.groupID != "" {
			if _, err := tx.Exec(ctx, `UPDATE workout_supersets SET sort_order=$1 WHERE id=$2`, i, it.groupID); err != nil {
				return err
			}
		}
	}
	return nil
}
