import XCTest
@testable import Levitate

/// The redesigned set logging card: the current set's heading and
/// target, when the big fields fit side by side, and the load picture.
final class SetLoggingCardTests: XCTestCase {

    // MARK: - Current set

    func testSetProgressCountsAgainstThePlan() throws {
        let planned = try exercise(sets: nil)
        XCTAssertEqual(ExerciseCard.setProgress(loggedCount: 0, exercise: planned), "Set 1 of 3")
        XCTAssertEqual(ExerciseCard.setProgress(loggedCount: 2, exercise: planned), "Set 3 of 3")
        XCTAssertEqual(ExerciseCard.setProgress(loggedCount: 3, exercise: planned), "Extra set · 3 planned")
    }

    func testSetProgressPrefersPerSetRowsOverSuggestedSets() throws {
        let rows = try exercise(sets: [(8, nil, nil), (8, nil, nil)])
        XCTAssertEqual(ExerciseCard.setProgress(loggedCount: 1, exercise: rows), "Set 2 of 2")
    }

    func testSetProgressWithNothingPlanned() throws {
        let open = try exercise(sets: nil, suggestedSets: nil)
        XCTAssertEqual(ExerciseCard.setProgress(loggedCount: 4, exercise: open), "Set 5")
    }

    func testTargetIsTheCurrentRowsRepsAndWeight() throws {
        let ex = try exercise(sets: [(8, 10, 135), (6, nil, 155)])
        XCTAssertEqual(target(ex, loggedCount: 0), "8–10 reps @ 135 lb")
        XCTAssertEqual(target(ex, loggedCount: 1), "6 reps @ 155 lb")
    }

    func testAnAlternativesTargetKeepsThePlannedRepsAndItsOwnLastWeight() throws {
        let ex = try exercise(sets: [(8, nil, 135)])
        XCTAssertEqual(target(ex, isAlternative: true, lastTime: lastSet(weight: 95, reps: 9)), "8 reps @ 95 lb")
    }

    func testAnAlternativeNeverLoggedHasNoTargetWeight() throws {
        let ex = try exercise(sets: [(8, nil, 135)])
        XCTAssertEqual(target(ex, isAlternative: true, lastTime: nil), "8 reps")
    }

    func testTargetWithoutRowsTakesTheSuggestedRepsAndLastWeight() throws {
        let ex = try exercise(sets: nil)
        XCTAssertEqual(target(ex), "10 reps")
        XCTAssertEqual(target(ex, lastTime: lastSet(weight: 100, reps: 10)), "10 reps @ 100 lb")
    }

    func testTimedRowsShowTheirDuration() throws {
        let ex = try exercise(type: "timer", sets: [(nil, nil, nil)], duration: 45)
        XCTAssertEqual(target(ex), "45s")
        XCTAssertEqual(target(try exercise(type: "timer", sets: nil, duration: 30)), "30s")
    }

    func testADistanceExercisesTargetIsItsSuggestedDistance() throws {
        XCTAssertEqual(target(try exercise(type: "distance", sets: nil, distance: 400)), "400 m")
        XCTAssertEqual(target(try exercise(type: "distance", sets: nil, distance: 2.5)), "2.5 m")
    }

    /// The card leaves its Target row out when there is no target.
    func testASetWithNothingPlannedHasNoTarget() throws {
        let last = lastSet(weight: 135, reps: 5)
        XCTAssertNil(target(try exercise(sets: nil, suggestedReps: nil)))
        XCTAssertNil(target(try exercise(sets: nil, suggestedReps: nil), lastTime: last), "last time's weight is no target")
        XCTAssertNil(target(try exercise(sets: [(nil, nil, nil)]), lastTime: last))
        XCTAssertNil(target(try exercise(sets: [(nil, nil, 135)]), isAlternative: true, lastTime: last))
        XCTAssertNil(target(try exercise(type: "timer", sets: nil)))
        XCTAssertNil(target(try exercise(type: "distance", sets: nil)))
    }

    func testAPlannedWeightWithoutRepsIsStillATarget() throws {
        XCTAssertEqual(target(try exercise(sets: [(nil, nil, 135)])), "135 lb")
    }

    // MARK: - Big fields

    /// A 393 pt phone's card is 329 pt wide, a 402 pt phone's 338 and a small
    /// phone's (375 pt) 311, at the default text size.
    func testRepsAndWeightSitSideBySideOnAPhoneAtTheDefaultSize() {
        XCTAssertTrue(fits(width: 329, reps: ["10"], weights: ["135"]))
        XCTAssertTrue(fits(width: 338, reps: ["8"], weights: ["62.5"]))
    }

    func testWeightGoesUnderRepsWhenItsDigitsWouldBeCut() {
        XCTAssertFalse(fits(width: 311, reps: ["10"], weights: ["135"]))
        XCTAssertFalse(fits(width: 329, reps: ["10"], weights: ["102.5"]))
        XCTAssertFalse(fits(width: 329, reps: ["10"], weights: ["135"], digitWidth: 22), "larger text")
    }

    func testEmptyFieldsStillHoldTheirMinimumDigits() {
        XCTAssertEqual(fits(width: 329, reps: [""], weights: [""]), fits(width: 329, reps: ["10"], weights: ["135"]))
    }

    func testTheSideLabelTakesItsWidth() {
        XCTAssertTrue(fits(width: 329, reps: ["10"], weights: ["135"]))
        XCTAssertFalse(fits(width: 329, reps: ["10"], weights: ["135"], leading: 26))
    }

    // MARK: - Load picture

    func testLoadPictureKinds() {
        XCTAssertEqual(LoadVisualKind(weightType: "barbell"), .bar)
        XCTAssertEqual(LoadVisualKind(weightType: "landmine"), .bar)
        XCTAssertEqual(LoadVisualKind(weightType: "dumbbell"), .dumbbells)
        XCTAssertNil(LoadVisualKind(weightType: "cable_pulley"))
        XCTAssertNil(LoadVisualKind(weightType: nil))
    }

    func testBarCaptions() {
        let lb = PlateMath.Load(perSide: [45, 10], total: 155, isExact: true)
        XCTAssertEqual(BarLoadVisual.caption(lb, bar: 45, unit: "lb", sides: 2), "45 + 10 each side · 45 lb bar")
        let landmine = PlateMath.Load(perSide: [25], total: 70, isExact: true)
        XCTAssertEqual(BarLoadVisual.caption(landmine, bar: 45, unit: "lb", sides: 1), "25 on a 45 lb bar")
        let kg = PlateMath.Load(perSide: [20, 2.5], total: 65, isExact: false)
        XCTAssertEqual(BarLoadVisual.caption(kg, bar: 20, unit: "kg", sides: 2),
                       "Closest is 65 kg: 20 + 2.5 each side · 20 kg bar")
        let empty = PlateMath.Load(perSide: [], total: 20, isExact: true)
        XCTAssertEqual(BarLoadVisual.caption(empty, bar: 20, unit: "kg", sides: 2), "Just the 20 kg bar")
    }

    /// Each end of the bar stays within 120 pt, so a full bar fits a small phone.
    func testPlatesNarrowAsMoreAreLoaded() {
        XCTAssertEqual(BarLoadVisual.plateWidth(count: 1), 26)
        XCTAssertEqual(BarLoadVisual.plateWidth(count: 4), 26)
        for count in 1...12 {
            XCTAssertLessThanOrEqual(CGFloat(count) * (BarLoadVisual.plateWidth(count: count) + 1), 120.001, "\(count) plates")
        }
    }

    func testDumbbellCaptions() {
        typealias Hand = DumbbellLoadVisual.Hand
        XCTAssertEqual(DumbbellLoadVisual.caption([Hand(id: 0, label: nil, weight: 25)], unit: "lb"),
                       "One 25 lb dumbbell")
        XCTAssertEqual(DumbbellLoadVisual.caption([Hand(id: 0, label: "L", weight: 12.5),
                                                   Hand(id: 1, label: "R", weight: 12.5)], unit: "kg"),
                       "12.5 kg in each hand")
        XCTAssertEqual(DumbbellLoadVisual.caption([Hand(id: 0, label: "L", weight: 25),
                                                   Hand(id: 1, label: "R", weight: 30)], unit: "lb"),
                       "L 25 lb · R 30 lb")
    }

    // MARK: - Fixtures

    private func target(_ ex: WorkoutExercise, loggedCount: Int = 0, isAlternative: Bool = false,
                        lastTime: SetLog? = nil) -> String? {
        ExerciseCard.target(for: ex, loggedCount: loggedCount, isAlternative: isAlternative,
                            lastTime: lastTime, weightUnit: "lb")
    }

    private func fits(width: CGFloat, reps: [String], weights: [String],
                      digitWidth: CGFloat = 17, leading: CGFloat = 0) -> Bool {
        WeightedSetInput.fitsSideBySide(width: width, reps: reps, weights: weights,
                                        digitWidth: digitWidth, leading: leading)
    }

    /// Rows are (reps low, reps high, target weight in lb).
    private func exercise(type: String = "set", sets: [(Int?, Int?, Double?)]?, suggestedSets: Int? = 3,
                          suggestedReps: Int? = 10, duration: Int? = nil,
                          distance: Double? = nil) throws -> WorkoutExercise {
        let rows = sets.map { rows in
            rows.enumerated().map { index, row -> String in
                #"""
                {"id": "s-\#(index)", "workout_exercise_id": "we-1", "set_index": \#(index), "set_type": "working",
                 "reps_lo": \#(row.0.map(String.init) ?? "null"), "reps_hi": \#(row.1.map(String.init) ?? "null"),
                 "duration_sec": \#(duration.map(String.init) ?? "null"),
                 "target_weight": \#(row.2.map { String($0) } ?? "null"), "target_weight_unit": "lb"}
                """#
            }.joined(separator: ",")
        }
        let json = #"""
        {"id": "we-1", "workout_id": "workout-1", "movement_id": null, "movement_name": "Squat",
         "exercise_name": "Back Squat", "exercise_type": "\#(type)", "section": "main", "section_id": null,
         "sort_order": 0, "suggested_sets": \#(suggestedSets.map(String.init) ?? "null"),
         "suggested_reps": \#(suggestedReps.map(String.init) ?? "null"),
         "suggested_duration": \#(duration.map(String.init) ?? "null"),
         "suggested_distance": \#(distance.map { String($0) } ?? "null"), "resistance_type": "weight",
         "rest_duration": null, "has_photo": false, "laterality": "bilateral",
         "is_bilateral": true, "sets": \#(rows.map { "[\($0)]" } ?? "null")}
        """#
        return try JSONDecoder().decode(WorkoutExercise.self, from: Data(json.utf8))
    }

    private func lastSet(weight: Double?, reps: Int?) -> SetLog {
        SetLog(
            id: "set-1", exerciseID: "we-1", historyKey: "name:back squat",
            movementName: "Back Squat", setNumber: 1,
            weight: weight, weightUnit: "lb", reps: reps, durationSeconds: nil,
            distance: nil, distanceUnit: nil, bandBrand: nil, bandColor: nil,
            rir: nil, rirRight: nil, weightRight: nil, repsRight: nil,
            durationRight: nil, distanceRight: nil
        )
    }
}
