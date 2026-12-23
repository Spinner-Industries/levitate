import XCTest
@testable import Levitate

/// The finish screen's totals and its comparison with the last run (#2356).
final class SessionSummaryTests: XCTestCase {
    private func exercise(_ id: String, name: String? = nil, workoutId: String = "w", suggestedSets: Int? = 3,
                          supersetId: String? = nil, isOptional: Bool = false) -> WorkoutExercise {
        var e = WorkoutExercise(
            id: id, workoutId: workoutId, movementId: nil,
            movementName: name ?? id, exerciseName: name ?? id, exerciseType: "set",
            section: "main", sectionId: nil, sortOrder: 0, suggestedSets: suggestedSets, suggestedReps: 8,
            resistanceType: "weight", weightType: nil, laterality: .bilateral,
            suggestedDuration: nil, suggestedDistance: nil, distanceUnit: nil,
            restDuration: nil, interSideRestSec: nil, notes: nil, supersetId: supersetId,
            movementNotes: nil, videoURL: nil, hasPhoto: false, movementInstructions: nil,
            exerciseCatalogId: nil, sets: nil, alternatives: nil, interval: nil, cardio: nil
        )
        e.isOptional = isOptional
        return e
    }

    private func set(_ weight: Double?, _ unit: String = "lb", reps: Int?,
                     weightRight: Double? = nil, repsRight: Int? = nil, duration: Int? = nil) -> LoggedSet {
        LoggedSet(reps: reps, weight: weight, weightUnit: unit, durationSeconds: duration, distance: nil,
                  distanceUnit: nil, bandBrand: "", bandColor: "", rir: nil, weightRight: weightRight,
                  repsRight: repsRight, durationRight: nil, distanceRight: nil)
    }

    private func choiceGroup(_ id: String) -> Superset {
        Superset(id: id, workoutId: "w", name: "Pick", section: "main", sectionId: nil, sortOrder: 0,
                 rounds: 1, groupKind: .choice, isOptional: false, restBetweenExercisesSec: 0, restAfterRoundSec: 0)
    }

    private func previous(id: String = "prev", duration: Int = 1800, sets: Int = 10,
                          lb: Double? = 1000, kg: Double? = 453.6) -> WorkoutLogSummary {
        WorkoutLogSummary(id: id, workoutID: "w", workoutName: "Push Day", date: "2026-10-01T12:00:00Z",
                          durationSeconds: duration, sessionMode: "youLead", notes: nil, setCount: sets,
                          totalVolumeLb: lb, totalVolumeKg: kg, createdAt: "2026-10-01T12:00:00Z")
    }

    // MARK: - Volume

    func testVolumeConvertsEachSetToTheUsersUnit() {
        let bench = exercise("bench", name: "Bench Press")
        let logs = ["bench": [set(100, reps: 5), set(20, "kg", reps: 10)]]

        let lb = SessionSummary.make(exercises: [bench], planned: [bench], supersets: [], logs: logs, weightUnit: "lb")
        XCTAssertEqual(lb.volume, 500 + 200 / 0.45359237, accuracy: 0.001)
        let kg = SessionSummary.make(exercises: [bench], planned: [bench], supersets: [], logs: logs, weightUnit: "kg")
        XCTAssertEqual(kg.volume, 500 * 0.45359237 + 200, accuracy: 0.001)
    }

    func testVolumeCountsBothSidesAndSkipsBodyweightAndTimedSets() {
        let row = exercise("row")
        let logs = ["row": [
            set(10, "kg", reps: 8, weightRight: 12, repsRight: 6),
            set(nil, reps: 20),
            set(25, reps: nil, duration: 60),
        ]]
        let summary = SessionSummary.make(exercises: [row], planned: [row], supersets: [], logs: logs, weightUnit: "kg")
        XCTAssertEqual(summary.volume, 152, accuracy: 0.001)
    }

    func testPerExerciseVolumeListsOnlyLoadedExercisesInSessionOrder() {
        let squat = exercise("squat", name: "Squat")
        let plank = exercise("plank", name: "Plank")
        let bench = exercise("bench", name: "Bench Press")
        let logs = ["squat": [set(200, reps: 5)], "plank": [set(nil, reps: nil, duration: 45)], "bench": [set(100, reps: 5)]]

        let summary = SessionSummary.make(exercises: [squat, plank, bench], planned: [], supersets: [], logs: logs, weightUnit: "lb")
        XCTAssertEqual(summary.exercises.map(\.name), ["Squat", "Bench Press"])
        XCTAssertEqual(summary.exercises.map(\.volume), [1000, 500])
    }

    // Sets logged after switching to an alternative are listed under it, not
    // the exercise as written (#141).
    func testPerExerciseVolumeListsAnAlternativesSetsUnderItsOwnName() {
        let bench = exercise("bench", name: "Bench Press")
        var incline = set(135, reps: 8)
        incline.chosenName = "Incline Bench Press"
        let logs = ["bench": [set(135, reps: 8), incline, set(100, reps: 5)]]

        let summary = SessionSummary.make(exercises: [bench], planned: [bench], supersets: [], logs: logs, weightUnit: "lb")
        XCTAssertEqual(summary.exercises.map(\.name), ["Bench Press", "Incline Bench Press"])
        XCTAssertEqual(summary.exercises.map(\.volume), [1580, 1080])
        XCTAssertEqual(Set(summary.exercises.map(\.id)).count, 2)
        XCTAssertEqual(summary.volume, 2660, accuracy: 0.001)
    }

    // A movement slot stamps its pick on every set; those stay one row under
    // the slot's title.
    func testPerExerciseVolumeKeepsASlotsPickedSetsTogether() {
        var slot = exercise("slot", name: "Goblet Squat")
        slot.chosenExerciseId = "goblet"
        var first = set(50, reps: 10)
        first.chosenName = slot.slotLoggedName
        var second = set(50, reps: 10)
        second.chosenName = slot.slotLoggedName

        let summary = SessionSummary.make(exercises: [slot], planned: [slot], supersets: [], logs: ["slot": [first, second]],
                                          weightUnit: "lb")
        XCTAssertEqual(summary.exercises.map(\.name), [slot.displayName])
        XCTAssertEqual(summary.exercises.map(\.volume), [1000])
    }

    func testVolumeLabelRoundsAndGroups() {
        XCTAssertEqual(SessionSummary.volumeLabel(12_345.6, unit: "lb", locale: Locale(identifier: "en_US")), "12,346 lb")
        XCTAssertEqual(SessionSummary.volumeLabel(0, unit: "kg", locale: Locale(identifier: "en_US")), "0 kg")
    }

    // MARK: - Sets versus plan

    func testPlannedSetsSumThePrescription() {
        var perSet = exercise("a", suggestedSets: nil)
        perSet = perSet.withSets(4)
        let planned = [exercise("b", suggestedSets: 3), perSet]
        let summary = SessionSummary.make(exercises: planned, planned: planned, supersets: [],
                                          logs: ["b": [set(10, reps: 5)]], weightUnit: "lb")
        XCTAssertEqual(summary.setsLogged, 1)
        XCTAssertEqual(summary.setsPlanned, 7)
    }

    func testChoiceGroupPlansOnlyThePickedOption() {
        let group = choiceGroup("g")
        let a = exercise("a", suggestedSets: 3, supersetId: "g")
        let b = exercise("b", suggestedSets: 5, supersetId: "g")
        let picked = SessionSummary.make(exercises: [a, b], planned: [a, b], supersets: [group],
                                         logs: ["b": [set(10, reps: 5)]], weightUnit: "lb")
        XCTAssertEqual(picked.setsPlanned, 5, "the option that was done")
        let none = SessionSummary.make(exercises: [a, b], planned: [a, b], supersets: [group], logs: [:], weightUnit: "lb")
        XCTAssertEqual(none.setsPlanned, 3, "the first option when none was done")
    }

    func testOptionalExercisesCountOnlyWhenDone() {
        let required = exercise("r", suggestedSets: 3)
        let optional = exercise("o", suggestedSets: 2, isOptional: true)
        let skipped = SessionSummary.make(exercises: [required, optional], planned: [required, optional],
                                          supersets: [], logs: [:], weightUnit: "lb")
        XCTAssertEqual(skipped.setsPlanned, 3)
        let done = SessionSummary.make(exercises: [required, optional], planned: [required, optional],
                                       supersets: [], logs: ["o": [set(10, reps: 5)]], weightUnit: "lb")
        XCTAssertEqual(done.setsPlanned, 5)
    }

    func testFreeFormHasNoPlan() {
        let added = exercise("x", workoutId: "")
        let summary = SessionSummary.make(exercises: [added], planned: [], supersets: [],
                                          logs: ["x": [set(10, reps: 5)]], weightUnit: "lb")
        XCTAssertNil(summary.setsPlanned)
        XCTAssertEqual(summary.setsLabel, "1")
    }

    func testSetsLabelReadsAgainstThePlan() {
        let planned = [exercise("a", suggestedSets: 4)]
        let summary = SessionSummary.make(exercises: planned, planned: planned, supersets: [],
                                          logs: ["a": [set(10, reps: 5), set(10, reps: 5), set(10, reps: 5)]], weightUnit: "lb")
        XCTAssertEqual(summary.setsLabel, "3 of 4")
    }

    // MARK: - Comparison

    func testPreviousRunSkipsTheLogJustSaved() {
        let logs = [previous(id: "now"), previous(id: "before"), previous(id: "older")]
        XCTAssertEqual(SessionComparison.previousRun(in: logs, excluding: ["now"])?.id, "before")
        XCTAssertNil(SessionComparison.previousRun(in: [previous(id: "now")], excluding: ["now"]),
                     "a first run has nothing to compare with")
    }

    func testDeltasAgainstThePreviousRun() throws {
        let comparison = try XCTUnwrap(SessionComparison(
            volume: 1250, durationSeconds: 1500, sets: 12, previous: previous(duration: 1800, sets: 10, lb: 1000), weightUnit: "lb"))
        XCTAssertEqual(comparison.volume?.difference, 250)
        XCTAssertEqual(comparison.volume?.direction, .up)
        XCTAssertEqual(comparison.duration.difference, -300)
        XCTAssertEqual(comparison.duration.direction, .down)
        XCTAssertEqual(comparison.sets.difference, 2)
        XCTAssertEqual(comparison.sets.direction, .up)
    }

    func testVolumeDeltaUsesTheUsersUnit() throws {
        let comparison = try XCTUnwrap(SessionComparison(
            volume: 500, durationSeconds: 1800, sets: 10, previous: previous(lb: 1000, kg: 453.6), weightUnit: "kg"))
        XCTAssertEqual(try XCTUnwrap(comparison.volume?.difference), 46.4, accuracy: 0.001)
    }

    func testTinyVolumeDifferenceReadsAsTheSame() throws {
        let comparison = try XCTUnwrap(SessionComparison(
            volume: 1000.3, durationSeconds: 1800, sets: 10, previous: previous(lb: 1000), weightUnit: "lb"))
        XCTAssertEqual(comparison.volume?.direction, .same, "the server rounds to a tenth; this is no change")
        XCTAssertEqual(comparison.duration.direction, .same)
        XCTAssertEqual(comparison.sets.direction, .same)
    }

    func testVolumeDeltaHiddenWhenTheServerSentNone() throws {
        let comparison = try XCTUnwrap(SessionComparison(
            volume: 1000, durationSeconds: 1800, sets: 10, previous: previous(lb: nil, kg: nil), weightUnit: "lb"))
        XCTAssertNil(comparison.volume)
    }

    func testNoPreviousRunMeansNoComparison() {
        XCTAssertNil(SessionComparison(volume: 1000, durationSeconds: 1800, sets: 10, previous: nil, weightUnit: "lb"))
    }

    func testDeltaLabels() {
        let locale = Locale(identifier: "en_US")
        XCTAssertEqual(SessionComparison.Delta(difference: 1250.4).volumeLabel(unit: "lb", locale: locale), "+1,250 lb")
        XCTAssertEqual(SessionComparison.Delta(difference: -40).volumeLabel(unit: "kg", locale: locale), "−40 kg")
        XCTAssertEqual(SessionComparison.Delta(difference: -300).durationLabel, "−5:00")
        XCTAssertEqual(SessionComparison.Delta(difference: 3725).durationLabel, "+1:02:05")
        XCTAssertEqual(SessionComparison.Delta(difference: 2).setsLabel, "+2")
        XCTAssertEqual(SessionComparison.Delta(difference: 0).setsLabel, "Same")
    }
}

private extension WorkoutExercise {
    /// A copy with an `n`-row per-set prescription.
    func withSets(_ n: Int) -> WorkoutExercise {
        let rows = (0..<n).map { i in
            WorkoutExerciseSet(id: "\(id)-\(i)", workoutExerciseId: id, setIndex: i, setType: "working",
                               repsLo: 8, repsHi: 8, durationSec: nil, tempo: nil, targetRirLo: nil, targetRirHi: nil,
                               targetWeight: nil, targetWeightUnit: nil, weightHint: nil, restAfterSec: nil, notes: nil)
        }
        return WorkoutExercise(
            id: id, workoutId: workoutId, movementId: movementId, movementName: movementName,
            exerciseName: exerciseName, exerciseType: exerciseType, section: section, sectionId: sectionId,
            sortOrder: sortOrder, suggestedSets: suggestedSets, suggestedReps: suggestedReps,
            resistanceType: resistanceType, weightType: weightType, laterality: laterality,
            suggestedDuration: suggestedDuration, suggestedDistance: suggestedDistance, distanceUnit: distanceUnit,
            restDuration: restDuration, interSideRestSec: interSideRestSec, notes: notes, supersetId: supersetId,
            movementNotes: movementNotes, videoURL: videoURL, hasPhoto: hasPhoto,
            movementInstructions: movementInstructions, exerciseCatalogId: exerciseCatalogId,
            sets: rows, alternatives: nil, interval: nil, cardio: nil
        )
    }
}
