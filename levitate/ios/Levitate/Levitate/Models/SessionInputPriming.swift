import Foundation

/// Seeds a session's set inputs from history. You-lead mode has always opened
/// an exercise on the reps and weight it was last logged at; App-leads mode
/// loaded the same history but never used it for the inputs, so every set
/// started blank. App-leads mode uses this; You-lead's `primeInput(for:)`
/// does the same seeding inline.
enum SessionInputPriming {
    /// `input` seeded from `lastLogged`, or nil to leave it alone: the exercise
    /// has already had a set logged, the user has typed into it, or there is
    /// no history. The weight follows the prescription's target when it has
    /// one, else the last set's, in the trainee's unit; reps fall back to the
    /// first prescribed set's. A two-dumbbell pair's sides seed its total when
    /// the card shows one.
    static func primed(_ input: ExerciseInput, from last: SetLog?, for exercise: WorkoutExercise,
                       loggedCount: Int, weightUnit: String) -> ExerciseInput? {
        guard loggedCount == 0, let lastLogged = last.map(exercise.shown), isUntouched(input, for: exercise) else { return nil }
        var seeded = ExerciseInput(from: lastLogged)
        seeded.weightText = MovementSlotPrefill.weightText(
            for: exercise, setIndex: 0, weightUnit: weightUnit, lastLogged: lastLogged)
        seeded.weightUnit = weightUnit
        if seeded.repsText.isEmpty, let reps = exercise.sets?.first?.repsLo {
            seeded.repsText = String(reps)
        }
        return seeded.normalized(
            for: exercise.exerciseType, laterality: exercise.laterality,
            suggestedDuration: exercise.suggestedDuration)
    }

    /// The input after switching `exercise` to one of its alternatives, whose
    /// last sets are `history`. Reps follow the plan. Weight comes only from
    /// the alternative's own history, else it is blank: the planned exercise's
    /// load is for a different lift.
    static func switched(to history: [SetLog], for exercise: WorkoutExercise,
                         loggedCount: Int, weightUnit: String) -> ExerciseInput {
        let last = history.indices.contains(loggedCount) ? history[loggedCount] : history.last
        var input = last.map(ExerciseInput.init(from:)) ?? ExerciseInput()
        input.weightText = weightText(last?.weight, from: last?.weightUnit, to: weightUnit)
        input.weightRightText = weightText(last?.weightRight, from: last?.weightUnit, to: weightUnit)
        input.weightUnit = weightUnit
        var reps = exercise.suggestedReps.map(String.init)
        if let rows = exercise.sets, rows.indices.contains(loggedCount) {
            reps = isOpenEnded(rows[loggedCount]) ? "" : rows[loggedCount].repsLo.map(String.init)
        }
        if let reps {
            input.repsText = reps
            input.repsRightText = exercise.laterality.logsEachSide ? reps : ""
        }
        return input.normalized(
            for: exercise.exerciseType, laterality: exercise.laterality,
            suggestedDuration: exercise.suggestedDuration)
    }

    private static func weightText(_ weight: Double?, from: String?, to: String) -> String {
        weight.map { MovementSlotDraft.format(PrescribedTarget.convert($0, from: from ?? "lb", to: to)) } ?? ""
    }

    /// The input for the set after the one just logged (`loggedCount` sets are
    /// logged now, so the next one is at that index). What the user entered
    /// carries forward — weight, reps, duration, distance, band, both sides —
    /// with effort cleared, since exertion changes set to set (#767). Reps
    /// follow the per-set prescription only where it changes between the two
    /// sets: a pyramid's 12 / 10 / 8 steps down, while 3 × 8–10 keeps the reps
    /// the user actually did. Before this, You-lead let the prescription win
    /// on every set, so set 2 opened on 8 after the user had just logged 10,
    /// and a prescription row without reps blanked the field. An AMRAP or
    /// max-unbroken set opens with reps blank.
    static func carriedForward(_ input: ExerciseInput, for exercise: WorkoutExercise,
                               loggedCount: Int, weightUnit: String) -> ExerciseInput {
        var next = input
        next.rir = nil
        next.rirRight = nil
        next.weightUnit = weightUnit
        if let reps = prescribedReps(for: exercise, nextIndex: loggedCount) {
            next.repsText = reps
            next.repsRightText = exercise.laterality.logsEachSide ? reps : ""
        }
        return next.normalized(
            for: exercise.exerciseType, laterality: exercise.laterality,
            suggestedDuration: exercise.suggestedDuration)
    }

    /// The reps the set at `nextIndex` should open on when its prescription
    /// differs from the set before it, or nil to keep what was just logged.
    /// Rows are indexed by position, as `PrescribedTarget.resolve` does.
    static func prescribedReps(for exercise: WorkoutExercise, nextIndex: Int) -> String? {
        guard let rows = exercise.sets, rows.indices.contains(nextIndex) else { return nil }
        let upcoming = rows[nextIndex]
        if isOpenEnded(upcoming) { return "" }
        if nextIndex > 0 {
            let logged = rows[nextIndex - 1]
            if !isOpenEnded(logged), logged.repsLo == upcoming.repsLo, logged.repsHi == upcoming.repsHi {
                return nil
            }
        }
        return upcoming.repsLo.map(String.init)
    }

    private static func isOpenEnded(_ row: WorkoutExerciseSet) -> Bool {
        row.setType == "amrap" || row.setType == "max_unbroken"
    }

    /// Whether `input` is still what the session seeded before history came
    /// back — blank, normalized for the exercise (so a timed exercise's
    /// prescribed duration doesn't count as typed).
    static func isUntouched(_ input: ExerciseInput, for exercise: WorkoutExercise) -> Bool {
        input == ExerciseInput().normalized(
            for: exercise.exerciseType, laterality: exercise.laterality,
            suggestedDuration: exercise.suggestedDuration)
    }
}
