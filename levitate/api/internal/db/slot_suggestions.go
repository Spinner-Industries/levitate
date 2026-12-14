package db

import (
	"context"
	"errors"
	"hash/fnv"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

// Random, stable suggestions for movement and body-area slots (ADR 041): the
// preselected exercise is a seeded random pick that respects the trainee's gym
// inventory and avoids the family they did last time in the slot. The seed
// covers user, slot and the trainee's local date, so a suggestion holds for the
// day and changes the next.

// ErrNotSuggestSlot rejects a suggestion for an exercise that is not a
// movement or body-area slot.
var ErrNotSuggestSlot = errors.New("only a movement or body-area slot has a suggestion")

type localDateKey struct{}

// WithLocalDate records the trainee's local date for suggestion seeds.
func WithLocalDate(ctx context.Context, date time.Time) context.Context {
	return context.WithValue(ctx, localDateKey{}, date)
}

// localDate is the date WithLocalDate recorded, else today in UTC.
func localDate(ctx context.Context) string {
	if date, ok := ctx.Value(localDateKey{}).(time.Time); ok {
		return date.Format(time.DateOnly)
	}
	return time.Now().UTC().Format(time.DateOnly)
}

// isSuggestedSlot reports whether kind's preselection is a random suggestion.
func isSuggestedSlot(kind string) bool {
	return kind == "movement" || kind == "body_area"
}

// slotInventory is the union of machine and band types across the trainee's
// gyms. A nil set means the trainee's gyms list none of that kind, so options
// are not filtered on it.
type slotInventory struct {
	machines, bands map[string]bool
}

func (inv slotInventory) allows(o SlotOption) bool {
	if inv.machines != nil && o.machineTypeID != nil && !inv.machines[*o.machineTypeID] {
		return false
	}
	if inv.bands != nil && o.bandTypeID != nil && !inv.bands[*o.bandTypeID] {
		return false
	}
	return true
}

// suggestionSeed hashes user, slot and local date into the pick's seed.
func suggestionSeed(userID, slotID, date string) uint64 {
	h := fnv.New64a()
	h.Write([]byte(userID + "|" + slotID + "|" + date))
	return h.Sum64()
}

// optionFamily groups an option for the pick: its family, or itself when it
// has none.
func optionFamily(o SlotOption) string {
	if o.FamilyID != nil {
		return *o.FamilyID
	}
	return o.ExerciseID
}

// suggestSlotExercise runs ADR 041's suggestion over a slot's options:
// leave out exclude (all options when that leaves none), the versions the
// inventory lacks, and lastFamily, each unless it empties the list; pick a
// family by seed; then the version of it in recent, else its first. The
// author's default wins when it is still an option and not excluded.
func suggestSlotExercise(options []SlotOption, defaultID *string, exclude []string, inv slotInventory,
	lastFamily string, recent map[string]string, seed uint64,
) *string {
	narrow := func(list []SlotOption, keep func(SlotOption) bool) []SlotOption {
		var kept []SlotOption
		for _, o := range list {
			if keep(o) {
				kept = append(kept, o)
			}
		}
		if len(kept) == 0 {
			return list
		}
		return kept
	}
	candidates := narrow(options, func(o SlotOption) bool { return !slices.Contains(exclude, o.ExerciseID) })
	if defaultID != nil && slices.ContainsFunc(candidates, func(o SlotOption) bool { return o.ExerciseID == *defaultID }) &&
		!slices.Contains(exclude, *defaultID) {
		id := *defaultID
		return &id
	}
	candidates = narrow(candidates, inv.allows)
	candidates = narrow(candidates, func(o SlotOption) bool { return optionFamily(o) != lastFamily })
	if len(candidates) == 0 {
		return nil
	}
	var families []string
	for _, o := range candidates {
		if f := optionFamily(o); !slices.Contains(families, f) {
			families = append(families, f)
		}
	}
	family := families[seed%uint64(len(families))]
	var first *string
	for _, o := range candidates {
		if optionFamily(o) != family {
			continue
		}
		if o.ExerciseID == recent[family] {
			id := o.ExerciseID
			return &id
		}
		if first == nil {
			id := o.ExerciseID
			first = &id
		}
	}
	return first
}

// suggestSlot is a slot to suggest for: its id and author default.
type suggestSlot struct {
	id        string
	defaultID *string
}

// slotSuggestions computes the suggestion of each slot for userID from its
// options, with exclude left out of every list.
func slotSuggestions(ctx context.Context, q interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}, userID string, slots []suggestSlot, options map[string][]SlotOption, exclude []string) (map[string]*string, error) {
	result := map[string]*string{}
	if len(slots) == 0 {
		return result, nil
	}
	slotIDs := make([]string, len(slots))
	var familyIDs []string
	for i, s := range slots {
		slotIDs[i] = s.id
		for _, o := range options[s.id] {
			if o.FamilyID != nil && !slices.Contains(familyIDs, *o.FamilyID) {
				familyIDs = append(familyIDs, *o.FamilyID)
			}
		}
	}
	inv, err := userSlotInventory(ctx, q, userID)
	if err != nil {
		return nil, err
	}
	last, err := lastSlotFamilies(ctx, q, userID, slotIDs)
	if err != nil {
		return nil, err
	}
	recent, err := lastLoggedFamilyVersions(ctx, q, userID, familyIDs)
	if err != nil {
		return nil, err
	}
	date := localDate(ctx)
	for _, s := range slots {
		result[s.id] = suggestSlotExercise(options[s.id], s.defaultID, exclude, inv, last[s.id], recent,
			suggestionSeed(userID, s.id, date))
	}
	return result, nil
}

// userSlotInventory is the union over userID's gyms of their approved machine
// and band types, plus pending ones userID submitted.
func userSlotInventory(ctx context.Context, q interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}, userID string) (slotInventory, error) {
	var inv slotInventory
	if userID == "" {
		return inv, nil
	}
	rows, err := q.Query(ctx, `
		SELECT gi.kind, gi.item_id::text
		FROM gym_inventory gi
		JOIN user_gyms ug ON ug.gym_id = gi.gym_id AND ug.user_id = $1
		WHERE gi.kind IN ('machine_type', 'band_type')
		  AND (gi.status = 'approved' OR (gi.status = 'pending' AND gi.submitted_by = $1))`, userID)
	if err != nil {
		return inv, err
	}
	defer rows.Close()
	for rows.Next() {
		var kind, itemID string
		if err := rows.Scan(&kind, &itemID); err != nil {
			return inv, err
		}
		set := &inv.machines
		if kind == "band_type" {
			set = &inv.bands
		}
		if *set == nil {
			*set = map[string]bool{}
		}
		(*set)[itemID] = true
	}
	return inv, rows.Err()
}

// lastSlotFamilies returns, per slot, the family userID last chose in it.
// Every workout version gives its slots new ids, so "this slot" is any slot
// with the same scope (kind and movement, or the same muscle groups) in a
// version of the same workout.
func lastSlotFamilies(ctx context.Context, q interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}, userID string, slotIDs []string) (map[string]string, error) {
	result := map[string]string{}
	if userID == "" || len(slotIDs) == 0 {
		return result, nil
	}
	rows, err := q.Query(ctx, `
		SELECT DISTINCT ON (cur.id) cur.id::text, COALESCE(x.family_id, x.id)::text
		FROM workout_exercises cur
		JOIN workouts cw ON cw.id = cur.workout_id
		JOIN workouts vw ON vw.root_id = cw.root_id
		JOIN workout_exercises past ON past.workout_id = vw.id AND past.slot_kind = cur.slot_kind
		     AND ((cur.slot_kind = 'movement' AND past.movement_id = cur.movement_id)
		          OR (cur.slot_kind = 'body_area' AND past.muscle_groups @> cur.muscle_groups
		              AND past.muscle_groups <@ cur.muscle_groups))
		JOIN set_logs sl ON sl.exercise_id = past.id AND sl.chosen_exercise_id IS NOT NULL
		JOIN workout_logs wl ON wl.id = sl.workout_log_id AND wl.created_by = $2
		JOIN exercises x ON x.id = sl.chosen_exercise_id
		WHERE cur.id = ANY($1::uuid[])
		ORDER BY cur.id, wl.date DESC, sl.created_at DESC, sl.id DESC`, slotIDs, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var slotID, family string
		if err := rows.Scan(&slotID, &family); err != nil {
			return nil, err
		}
		result[slotID] = family
	}
	return result, rows.Err()
}

// SuggestSlotExercise is Shuffle: the suggestion for a movement or body-area
// slot as userID sees it, with exclude left out of the options (all of them
// when that leaves none). It returns pgx.ErrNoRows for a slot userID cannot
// read and ErrNotSuggestSlot for any other kind of exercise.
func (s *WorkoutStore) SuggestSlotExercise(ctx context.Context, exerciseID, userID string, exclude []string) (*string, error) {
	var kind string
	var defaultID *string
	if err := s.pool.QueryRow(ctx,
		`SELECT we.slot_kind, we.default_exercise_id::text FROM workout_exercises we JOIN workouts w ON w.id = we.workout_id
		 WHERE we.id = $1 AND w.deleted_at IS NULL
		 AND NOT EXISTS (SELECT 1 FROM content_access_restrictions car
		                 WHERE car.content_type = 'workout' AND car.root_id = w.root_id AND car.owner_user_id <> $2::uuid)`,
		exerciseID, userID,
	).Scan(&kind, &defaultID); err != nil {
		return nil, err
	}
	if !isSuggestedSlot(kind) {
		return nil, ErrNotSuggestSlot
	}
	options, err := slotOptions(ctx, s.pool, userID, []string{exerciseID})
	if err != nil {
		return nil, err
	}
	picks, err := slotSuggestions(ctx, s.pool, userID, []suggestSlot{{id: exerciseID, defaultID: defaultID}}, options, exclude)
	if err != nil {
		return nil, err
	}
	return picks[exerciseID], nil
}
