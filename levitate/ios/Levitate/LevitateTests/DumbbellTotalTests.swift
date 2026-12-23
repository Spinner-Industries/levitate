import XCTest
@testable import Levitate

/// #155: a two-dumbbell lift logs one total by default, and 40 and 40 for the
/// same reps counts as 80 — on the card, in Last time, and in records.
final class DumbbellTotalTests: XCTestCase {
    // MARK: - Which sides join

    func testSameRepsJoinAtTheWeightsAdded() throws {
        let even = try XCTUnwrap(DumbbellTotal.joined(weight: 40, reps: 8, rir: 1, weightRight: 40, repsRight: 8, rirRight: 1))
        XCTAssertEqual(even.weight, 80)
        XCTAssertEqual(even.rir, 1)

        let uneven = try XCTUnwrap(DumbbellTotal.joined(weight: 40, reps: 8, rir: nil, weightRight: 45, repsRight: 8, rirRight: nil))
        XCTAssertEqual(uneven.weight, 85, "different weights at the same reps add up")
    }

    func testTheSideNearerFailureSetsTheEffort() {
        XCTAssertEqual(DumbbellTotal.joined(weight: 40, reps: 8, rir: 3, weightRight: 40, repsRight: 8, rirRight: 1)?.rir, 1)
        XCTAssertEqual(DumbbellTotal.joined(weight: 40, reps: 8, rir: nil, weightRight: 40, repsRight: 8, rirRight: 2)?.rir, 2)
    }

    func testDifferentRepsOrAMissingSideKeepTheSides() {
        XCTAssertNil(DumbbellTotal.joined(weight: 40, reps: 8, rir: 1, weightRight: 40, repsRight: 6, rirRight: 1))
        XCTAssertNil(DumbbellTotal.joined(weight: 80, reps: 8, rir: 1, weightRight: nil, repsRight: nil, rirRight: nil))
        XCTAssertNil(DumbbellTotal.joined(weight: 40, reps: 8, rir: 1, weightRight: 40, repsRight: nil, rirRight: nil))
    }

    // MARK: - Which lifts count

    func testOnlyADumbbellsPoseCountsAsTwoDumbbells() {
        XCTAssertTrue(exercise(load: .dumbbells).usesTwoDumbbells)
        XCTAssertFalse(exercise(load: .single).usesTwoDumbbells, "a one-arm lift keeps its dumbbell's weight")
        XCTAssertFalse(exercise(load: nil).usesTwoDumbbells, "a lift with no pose keeps today's behaviour")
        XCTAssertFalse(exercise(load: .barbell).usesTwoDumbbells)
    }

    func testASlotsChosenExerciseDecidesByItsOwnPose() {
        let pair = Pose(a: Pose.Frame(points: [:]), b: Pose.Frame(points: [:]), load: .dumbbells, trace: [])
        let barbell = Pose(a: Pose.Frame(points: [:]), b: Pose.Frame(points: [:]), load: .barbell, trace: [])
        var slot = exercise(load: .barbell)
        slot.options = [
            MovementSlotOption(exerciseId: "ex-dumbbell", name: "Dumbbell Press", equipmentType: "dumbbell",
                               resistanceType: "weight", weightType: "dumbbell", laterality: .bilateral,
                               isCustom: false, pose: pair),
            MovementSlotOption(exerciseId: "ex-barbell", name: "Bench Press", equipmentType: "barbell",
                               resistanceType: "weight", weightType: "barbell", laterality: .bilateral,
                               isCustom: false, pose: barbell),
            MovementSlotOption(exerciseId: "ex-no-pose", name: "Machine Press", equipmentType: "machine",
                               resistanceType: "machine", weightType: nil, laterality: .bilateral, isCustom: false)
        ]
        XCTAssertFalse(slot.usesTwoDumbbells, "nothing picked reads the slot's own pose")
        slot.chosenExerciseId = "ex-dumbbell"
        XCTAssertTrue(slot.usesTwoDumbbells, "a dumbbell pick on a barbell slot is two dumbbells")
        slot.pose = pair
        slot.chosenExerciseId = "ex-barbell"
        XCTAssertFalse(slot.usesTwoDumbbells, "a barbell pick on a dumbbell slot isn't")
        slot.chosenExerciseId = "ex-no-pose"
        XCTAssertFalse(slot.usesTwoDumbbells, "a pick with no pose keeps today's behaviour, as on the server")
    }

    func testTheCardShowsATotalOnlyWithBothSidesTogether() {
        XCTAssertTrue(exercise(load: .dumbbells).showsDumbbellTotal)
        XCTAssertFalse(exercise(load: .dumbbells, laterality: .unilateral).showsDumbbellTotal)
        XCTAssertFalse(exercise(load: .dumbbells, laterality: .left).showsDumbbellTotal)
        XCTAssertFalse(exercise(load: .single).showsDumbbellTotal)
    }

    // MARK: - Last time and the inputs

    func testAnOldPerSideSetReadsAsItsTotalOnATotalCard() {
        let shown = exercise(load: .dumbbells).shown(setLog(40, 8, weightRight: 40, repsRight: 8))
        XCTAssertEqual(shown.weight, 80)
        XCTAssertEqual(shown.reps, 8)
        XCTAssertNil(shown.weightRight)
        XCTAssertNil(shown.repsRight)
        XCTAssertFalse(shown.isUnilateral)

        XCTAssertEqual(SetQuickFill.copying(shown, into: ExerciseInput()).weightText, "80",
                       "Last time fills the one field with the total")
    }

    func testPerSideCardsAndOtherLiftsKeepTheStoredSides() {
        let old = setLog(40, 8, weightRight: 40, repsRight: 8)
        XCTAssertEqual(exercise(load: .dumbbells, laterality: .unilateral).shown(old).weightRight, 40)
        XCTAssertEqual(exercise(load: .single).shown(old).weightRight, 40)
        XCTAssertEqual(exercise(load: nil).shown(old).weightRight, 40)
        XCTAssertEqual(exercise(load: .dumbbells).shown(setLog(40, 8, weightRight: 40, repsRight: 6)).weightRight, 40,
                       "different reps keep both sides")
    }

    func testPrimingSeedsTheTotal() {
        let primed = SessionInputPriming.primed(
            ExerciseInput(), from: setLog(40, 8, weightRight: 40, repsRight: 8),
            for: exercise(load: .dumbbells), loggedCount: 0, weightUnit: "lb")
        XCTAssertEqual(primed?.weightText, "80")
        XCTAssertEqual(primed?.weightRightText, "")
    }

    func testTheTargetUsesTheTotal() {
        let target = ExerciseCard.target(for: exercise(load: .dumbbells), loggedCount: 0, isAlternative: false,
                                         lastTime: exercise(load: .dumbbells).shown(setLog(40, 8, weightRight: 40, repsRight: 8)),
                                         weightUnit: "lb")
        XCTAssertEqual(target, "8 reps @ 80 lb")
    }

    func testATotalStepsEachDumbbellByOneStep() {
        XCTAssertEqual(SetQuickFill.weightStep(unit: "lb", weightType: "dumbbell", pairTotal: true), 5)
        XCTAssertEqual(SetQuickFill.weightStep(unit: "kg", weightType: "dumbbell", pairTotal: true), 2.5)
        XCTAssertEqual(SetQuickFill.weightStep(unit: "lb", weightType: "dumbbell"), 2.5)
    }

    // MARK: - The picture

    func testATotalIsDrawnAsTwoDumbbellsAtHalfEach() {
        let hands = DumbbellLoadVisual.hands([(label: nil, weight: 80)], splitsTotal: true)
        XCTAssertEqual(hands.map(\.weight), [40, 40])
        XCTAssertEqual(DumbbellLoadVisual.caption(hands, unit: "lb"), "40 lb in each hand")
    }

    func testEachSideIsDrawnAtItsOwnField() {
        let hands = DumbbellLoadVisual.hands([(label: "L", weight: 40), (label: "R", weight: 45)], splitsTotal: true)
        XCTAssertEqual(hands.map(\.weight), [40, 45])
        XCTAssertEqual(DumbbellLoadVisual.caption(hands, unit: "lb"), "L 40 lb · R 45 lb")
    }

    func testOneDumbbellCarriesTheWholeWeight() {
        let hands = DumbbellLoadVisual.hands([(label: nil, weight: 25)], splitsTotal: false)
        XCTAssertEqual(hands.map(\.weight), [25])
        XCTAssertEqual(DumbbellLoadVisual.caption(hands, unit: "lb"), "One 25 lb dumbbell")
    }

    // MARK: - Records

    func testPerSideAndTotalGiveTheSameRecords() throws {
        let records = ExerciseRecords(
            historyKey: "name:dumbbell press", movementName: "Dumbbell Press",
            weight: PersonalRecordValue(value: 70, unit: "kg"),
            e1rm: PersonalRecordValue(value: 80, unit: "kg"),
            repLadder: [RepLadderEntry(weightKg: 80, reps: 6)]
        )
        var totalState = PersonalRecordSessionState()
        var perSideState = PersonalRecordSessionState()

        let total = PersonalRecordDetector.detect(
            loggedSet(80, 8, rir: 1), exerciseType: "set", resistanceType: "weight", isFreeForm: false,
            twoDumbbells: true, records: records, state: &totalState)
        let perSide = PersonalRecordDetector.detect(
            loggedSet(40, 8, rir: 1, weightRight: 40, repsRight: 8, rirRight: 1), exerciseType: "set",
            resistanceType: "weight", isFreeForm: false, twoDumbbells: true, records: records, state: &perSideState)

        XCTAssertEqual(perSide, total)
        XCTAssertEqual(perSide[.weight], 80)
        XCTAssertEqual(try XCTUnwrap(perSide[.e1rm]), 80 * (1 + 9.0 / 30), accuracy: 1e-9)
        XCTAssertEqual(perSide[.reps], 8)
    }

    func testOneDumbbellKeepsPerSideRecords() {
        let records = ExerciseRecords(historyKey: "name:one-arm row", movementName: "One-arm Row",
                                      weight: PersonalRecordValue(value: 70, unit: "kg"), repLadder: [])
        var state = PersonalRecordSessionState()

        let hits = PersonalRecordDetector.detect(
            loggedSet(40, 8, rir: 1, weightRight: 40, repsRight: 8, rirRight: 1), exerciseType: "set",
            resistanceType: "weight", isFreeForm: false, records: records, state: &state)

        XCTAssertNil(hits[.weight], "40 a side is not over 70")
    }

    func testTheTrackerJudgesATwoDumbbellExerciseByItsTotal() {
        let records = RecentSetsMapper.recordsMap([
            ExerciseRecords(historyKey: "name:dumbbell press", movementName: "Dumbbell Press",
                            weight: PersonalRecordValue(value: 70, unit: "kg"))
        ])
        var tracker = PersonalRecordTracker()

        let event = tracker.commit(loggedSet(40, 8, weightRight: 40, repsRight: 8), for: exercise(load: .dumbbells),
                                   loggedMovementName: "Dumbbell Press", exerciseName: "Dumbbell Press",
                                   isFreeForm: false, records: records, recentSets: [:])

        XCTAssertEqual(event?.headline, .weight)
        XCTAssertEqual(event?.valueText, "80 kg")
    }

    // MARK: - Helpers

    private func exercise(load: Pose.Load?, laterality: Laterality = .bilateral) -> WorkoutExercise {
        var exercise = WorkoutExercise(
            id: "exercise-id", workoutId: "workout-id", movementId: "movement-id",
            movementName: "Dumbbell Press", exerciseName: "Dumbbell Press", exerciseType: "set",
            section: "main", sectionId: nil, sortOrder: 0, suggestedSets: nil, suggestedReps: 8,
            resistanceType: "weight", weightType: "dumbbell", laterality: laterality,
            suggestedDuration: nil, suggestedDistance: nil, distanceUnit: nil,
            restDuration: nil, interSideRestSec: nil, notes: nil, supersetId: nil,
            movementNotes: nil, videoURL: nil, hasPhoto: false, movementInstructions: nil,
            exerciseCatalogId: nil, sets: nil, alternatives: nil, interval: nil, cardio: nil
        )
        exercise.pose = load.map { Pose(a: Pose.Frame(points: [:]), b: Pose.Frame(points: [:]), load: $0, trace: []) }
        return exercise
    }

    private func setLog(_ weight: Double?, _ reps: Int?, weightRight: Double? = nil, repsRight: Int? = nil) -> SetLog {
        SetLog(
            id: "set-1", exerciseID: "exercise-id", historyKey: "name:dumbbell press",
            movementName: "Dumbbell Press", setNumber: 1,
            weight: weight, weightUnit: "lb", reps: reps, durationSeconds: nil,
            distance: nil, distanceUnit: nil, bandBrand: nil, bandColor: nil,
            rir: nil, rirRight: nil, weightRight: weightRight, repsRight: repsRight,
            durationRight: nil, distanceRight: nil
        )
    }

    private func loggedSet(_ weight: Double?, _ reps: Int?, rir: Int? = nil,
                           weightRight: Double? = nil, repsRight: Int? = nil, rirRight: Int? = nil) -> LoggedSet {
        LoggedSet(reps: reps, weight: weight, weightUnit: "kg", durationSeconds: nil, distance: nil,
                  distanceUnit: nil, bandBrand: "", bandColor: "", rir: rir, rirRight: rirRight,
                  weightRight: weightRight, repsRight: repsRight, durationRight: nil, distanceRight: nil)
    }
}
