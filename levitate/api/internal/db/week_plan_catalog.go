package db

import (
	"context"
	"slices"
)

// WeekPlanCatalog is what the week's totals need to know about its
// exercises beyond the workouts themselves: each catalog exercise's family
// and movement, each family's movement, each movement's primary muscles, and
// the body regions of the muscle groups body-area slots name. Get loads it
// in a fixed number of queries however many exercises the week has.
type WeekPlanCatalog struct {
	Exercises map[string]WeekPlanCatalogExercise
	Families  map[string]WeekPlanFamily
	Movements map[string]WeekPlanMovement
	// MuscleGroupRegions are the body regions of each muscle group's muscles.
	MuscleGroupRegions map[string][]string
}

type WeekPlanCatalogExercise struct {
	FamilyID   *string
	MovementID *string
}

type WeekPlanFamily struct {
	Name       string
	MovementID *string
}

type WeekPlanMovement struct {
	Name     string
	Category string
	// Primary are the movement's primary muscles, by name.
	Primary []WeekPlanMuscle
}

type WeekPlanMuscle struct {
	Name       string
	Group      string
	BodyRegion string
}

// loadCatalog reads the catalog for every exercise in entries.
func (s *WeekPlanStore) loadCatalog(ctx context.Context, entries []WeekPlanEntry) (WeekPlanCatalog, error) {
	c := WeekPlanCatalog{
		Exercises:          map[string]WeekPlanCatalogExercise{},
		Families:           map[string]WeekPlanFamily{},
		Movements:          map[string]WeekPlanMovement{},
		MuscleGroupRegions: map[string][]string{},
	}
	var exerciseIDs, familyIDs, movementIDs, groups []string
	add := func(ids *[]string, id *string) {
		if id != nil && *id != "" && !slices.Contains(*ids, *id) {
			*ids = append(*ids, *id)
		}
	}
	for _, e := range entries {
		for _, we := range e.Workout.Exercises {
			add(&exerciseIDs, we.CatalogExerciseID)
			add(&familyIDs, we.FamilyID)
			add(&movementIDs, we.MovementID)
			for _, g := range we.MuscleGroups {
				add(&groups, &g)
			}
		}
	}

	if len(exerciseIDs) > 0 {
		rows, err := s.pool.Query(ctx,
			`SELECT id::text, family_id::text, movement_id::text FROM exercises WHERE id = ANY($1::uuid[])`, exerciseIDs)
		if err != nil {
			return c, err
		}
		for rows.Next() {
			var id string
			var x WeekPlanCatalogExercise
			if err := rows.Scan(&id, &x.FamilyID, &x.MovementID); err != nil {
				rows.Close()
				return c, err
			}
			c.Exercises[id] = x
			add(&familyIDs, x.FamilyID)
			add(&movementIDs, x.MovementID)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return c, err
		}
	}

	if len(familyIDs) > 0 {
		rows, err := s.pool.Query(ctx,
			`SELECT id::text, name, movement_id::text FROM exercise_families WHERE id = ANY($1::uuid[])`, familyIDs)
		if err != nil {
			return c, err
		}
		for rows.Next() {
			var id string
			var f WeekPlanFamily
			if err := rows.Scan(&id, &f.Name, &f.MovementID); err != nil {
				rows.Close()
				return c, err
			}
			c.Families[id] = f
			add(&movementIDs, f.MovementID)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return c, err
		}
	}

	if len(movementIDs) > 0 {
		rows, err := s.pool.Query(ctx, `
			SELECT m.id::text, m.name, m.category, mu.name, mu.muscle_group, COALESCE(mu.body_region, '')
			FROM movements m
			LEFT JOIN movement_muscles mm ON mm.movement_id = m.id AND mm.is_primary
			LEFT JOIN muscles mu ON mu.id = mm.muscle_id
			WHERE m.id = ANY($1::uuid[])
			ORDER BY m.id, mu.name`, movementIDs)
		if err != nil {
			return c, err
		}
		for rows.Next() {
			var id, name, category string
			var muscle, group, region *string
			if err := rows.Scan(&id, &name, &category, &muscle, &group, &region); err != nil {
				rows.Close()
				return c, err
			}
			m := c.Movements[id]
			m.Name, m.Category = name, category
			if muscle != nil {
				m.Primary = append(m.Primary, WeekPlanMuscle{Name: *muscle, Group: *group, BodyRegion: *region})
			}
			c.Movements[id] = m
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return c, err
		}
	}

	if len(groups) > 0 {
		rows, err := s.pool.Query(ctx, `
			SELECT muscle_group, body_region FROM muscles
			WHERE muscle_group = ANY($1::text[]) AND body_region IS NOT NULL
			ORDER BY muscle_group, name`, groups)
		if err != nil {
			return c, err
		}
		for rows.Next() {
			var group, region string
			if err := rows.Scan(&group, &region); err != nil {
				rows.Close()
				return c, err
			}
			c.MuscleGroupRegions[group] = append(c.MuscleGroupRegions[group], region)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return c, err
		}
	}
	return c, nil
}
