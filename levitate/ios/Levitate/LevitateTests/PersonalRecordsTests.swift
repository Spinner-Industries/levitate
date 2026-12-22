import XCTest
@testable import Levitate

final class PersonalRecordsTests: XCTestCase {
    // MARK: - e1RM mirror of db/e1rm.go

    func testE1RMMatchesServerFixtures() {
        XCTAssertEqual(try XCTUnwrap(EstimatedOneRepMax.qualifying(weight: 100, reps: 5, rir: 2)), 123.33, accuracy: 0.005)
        XCTAssertNil(EstimatedOneRepMax.qualifying(weight: 100, reps: 5, rir: nil), "no RIR never qualifies")
        XCTAssertNil(EstimatedOneRepMax.qualifying(weight: 100, reps: 10, rir: 3), "13 effective reps is over 12")
    }

    func testE1RMQualificationBoundaries() {
        XCTAssertEqual(EstimatedOneRepMax.maxRIR, 4)
        XCTAssertEqual(EstimatedOneRepMax.maxEffectiveReps, 12)
        XCTAssertNotNil(EstimatedOneRepMax.qualifying(weight: 100, reps: 8, rir: 4))
        XCTAssertNil(EstimatedOneRepMax.qualifying(weight: 100, reps: 5, rir: 5))
        XCTAssertNil(EstimatedOneRepMax.qualifying(weight: 100, reps: 5, rir: -1))
        XCTAssertNil(EstimatedOneRepMax.qualifying(weight: 100, reps: 0, rir: 2))
        XCTAssertNil(EstimatedOneRepMax.qualifying(weight: 0, reps: 5, rir: 2))
    }

    func testE1RMTakesBestSideAndSkipsNonWorkingSets() {
        let unilateral = set(20, 8, rir: 2, weightRight: 30, repsRight: 6, rirRight: 2)
        XCTAssertEqual(try XCTUnwrap(EstimatedOneRepMax.best(of: unilateral)), 38, accuracy: 1e-9)

        var warmup = set(100, 5, rir: 2)
        warmup.setType = "warmup"
        XCTAssertNil(EstimatedOneRepMax.best(of: warmup))
    }

    // MARK: - Detector

    func testWeightAndE1RMTogetherMakeOneCardHeadlinedWeight() {
        let records = snapshot(weight: 100, e1rm: 110, ladder: [(100, 5)])
        var state = PersonalRecordSessionState()

        let hits = detect(set(105, 5, rir: 2), records, &state)

        XCTAssertEqual(Set(hits.keys), [.weight, .e1rm])
        let event = card(hits)
        XCTAssertEqual(event?.headline, .weight)
        XCTAssertEqual(event?.otherKinds, [.e1rm])
        XCTAssertEqual(event?.valueText, "105 kg")
        XCTAssertEqual(event?.moreText, "+1 more record")
    }

    func testRepRecordAtLighterWeightThanMax() {
        let records = snapshot(weight: 120, ladder: [(80, 8), (100, 5), (120, 1)])
        var state = PersonalRecordSessionState()

        let hits = detect(set(100, 7), records, &state)

        XCTAssertEqual(Set(hits.keys), [.reps])
        XCTAssertEqual(card(hits)?.valueText, "7 reps")
        XCTAssertNil(card(hits)?.moreText)
    }

    func testRepRecordToleratesUnitRounding() {
        // 220 lb is 99.79 kg: the same rung as a 100 kg entry, not above it.
        let records = snapshot(weight: 120, ladder: [(100, 5)])
        var state = PersonalRecordSessionState()

        XCTAssertEqual(Set(detect(set(220, 6, unit: "lb"), records, &state).keys), [.reps])
    }

    func testRepsAboveEveryLadderEntryIsAWeightRecordOnly() {
        let records = snapshot(weight: 100, ladder: [(80, 8), (100, 5)])
        var state = PersonalRecordSessionState()

        XCTAssertEqual(Set(detect(set(110, 3), records, &state).keys), [.weight])
    }

    func testVolumeCrossingFiresOnceAcrossThreeSets() {
        let records = snapshot(weight: 200, volume: 1000, ladder: [(100, 10)])
        var state = PersonalRecordSessionState()

        let first = detect(set(100, 6), records, &state)
        let second = detect(set(100, 6), records, &state)
        let third = detect(set(100, 6), records, &state)

        XCTAssertTrue(first.isEmpty)
        XCTAssertEqual(Set(second.keys), [.volume])
        XCTAssertEqual(second[.volume], 1200)
        XCTAssertTrue(third.isEmpty, "volume is awarded once per exercise per session")
    }

    func testVolumeSumsBothSides() {
        let records = snapshot(weight: 200, volume: 300, ladder: [(50, 20)])
        var state = PersonalRecordSessionState()

        let hits = detect(set(20, 8, weightRight: 30, repsRight: 6), records, &state)

        XCTAssertEqual(hits[.volume], 340)
    }

    func testTimerSetAgainstDurationHistory() {
        let records = ExerciseRecords(historyKey: "name:plank", movementName: "Plank",
                                      duration: PersonalRecordValue(value: 60, unit: "s"))
        var state = PersonalRecordSessionState()
        var plank = set(nil, nil)
        plank.durationSeconds = 50
        plank.durationRight = 75

        let hits = detect(plank, records, &state, exerciseType: "timer")

        XCTAssertEqual(Set(hits.keys), [.duration])
        XCTAssertEqual(card(hits)?.valueText, "1:15")
        XCTAssertFalse(card(hits)?.accessibilityLabel.contains("1:15") ?? true, "VoiceOver hears units, not a clock")
        plank.durationRight = 70
        XCTAssertTrue(detect(plank, records, &state, exerciseType: "timer").isEmpty, "70 s doesn't beat the session's 75 s")
    }

    func testDistanceComparesAcrossUnitsAndShowsTheSetsUnit() {
        let records = ExerciseRecords(historyKey: "name:run", movementName: "Run",
                                      distance: PersonalRecordValue(value: 5000, unit: "m"))
        var state = PersonalRecordSessionState()
        var run = set(nil, nil)
        run.distance = 3.2
        run.distanceUnit = "mi"

        let hits = detect(run, records, &state, exerciseType: "distance")

        XCTAssertEqual(Set(hits.keys), [.distance])
        let event = PersonalRecordEvent(hits: hits, identity: "name:run", exerciseName: "Run",
                                        weightUnit: "kg", distanceUnit: "mi")
        XCTAssertEqual(event?.valueText, "3.2 mi")
    }

    func testNoEventWithoutHistoryForThatKind() {
        // Weight history only: a timer set has nothing to beat.
        let records = snapshot(weight: 100, ladder: [])
        var state = PersonalRecordSessionState()
        var plank = set(nil, nil)
        plank.durationSeconds = 600

        let timerHits = detect(plank, records, &state, exerciseType: "timer")
        XCTAssertTrue(timerHits.isEmpty)
        XCTAssertNil(card(timerHits))

        // No ladder and no e1RM history: a heavier set is a weight record alone.
        XCTAssertEqual(Set(detect(set(120, 5, rir: 1), records, &state).keys), [.weight])
    }

    func testBeatsHistoryAcrossUnitsAndOnTheBetterSide() {
        var state = PersonalRecordSessionState()
        XCTAssertEqual(Set(detect(set(225, 1, unit: "lb"), snapshot(weight: 100, ladder: []), &state).keys), [.weight])

        state = PersonalRecordSessionState()
        let hits = detect(set(20, 8, weightRight: 30, repsRight: 8), snapshot(weight: 25, ladder: []), &state)
        XCTAssertEqual(hits[.weight], 30)
    }

    func testSessionImprovementsBeatTheRunningMaximum() {
        let records = snapshot(weight: 40, ladder: [])
        var state = PersonalRecordSessionState()

        XCTAssertFalse(detect(set(45, 1), records, &state).isEmpty)
        XCTAssertFalse(detect(set(50, 1), records, &state).isEmpty)
        XCTAssertTrue(detect(set(48, 1), records, &state).isEmpty)
    }

    func testBandsAndOtherTypesAreNotWeightEligible() {
        for type in ["timer", "distance", "interval", "cardio"] {
            XCTAssertFalse(PersonalRecordDetector.isEligible(exerciseType: type, resistanceType: "weight", isFreeForm: false))
        }
        XCTAssertFalse(PersonalRecordDetector.isEligible(exerciseType: "set", resistanceType: "band", isFreeForm: false))
        XCTAssertTrue(PersonalRecordDetector.isEligible(exerciseType: "set", resistanceType: "weight", isFreeForm: false))
        XCTAssertTrue(PersonalRecordDetector.isEligible(exerciseType: "timer", resistanceType: nil, isFreeForm: true))
    }

    // MARK: - Cards and the limiter

    func testLimiterStopsAtThreeCardsWhileRecordsKeepAdvancing() {
        let records = snapshot(weight: 40, e1rm: 40, ladder: [])
        var state = PersonalRecordSessionState()
        var limiter = PersonalBestAwardLimiter()

        for weight in [45.0, 50.0, 55.0] {
            // Weight and e1RM fire together: one card, counted once.
            let hits = detect(set(weight, 1, rir: 0), records, &state)
            XCTAssertEqual(hits.count, 2)
            XCTAssertTrue(limiter.shouldSurface(isPersonalBest: card(hits) != nil))
        }
        XCTAssertEqual(limiter.surfacedCount, PersonalBestAwardLimiter.maximumAwardsPerSession)

        let suppressed = detect(set(60, 1), records, &state)
        XCTAssertNotNil(card(suppressed))
        XCTAssertFalse(limiter.shouldSurface(isPersonalBest: card(suppressed) != nil))
        XCTAssertTrue(detect(set(58, 1), records, &state).isEmpty, "a suppressed record still raises the bar")
    }

    func testVolumeHeadlineIsInTheDisplayUnit() {
        let event = PersonalRecordEvent(hits: [.volume: 2000], identity: "k", exerciseName: "Squat",
                                        weightUnit: "lb", distanceUnit: nil)
        XCTAssertEqual(event?.unit, "lb")
        XCTAssertEqual(try XCTUnwrap(event?.value), 4409.25, accuracy: 0.01)
        XCTAssertEqual(event?.accessibilityLabel, "New session volume for Squat, \(event?.valueText ?? "")")
    }

    func testAccessibilityLabelNamesTheOtherRecords() {
        let event = PersonalRecordEvent(hits: [.e1rm: 120, .weight: 100, .volume: 900], identity: "k",
                                        exerciseName: "Bench", weightUnit: "kg", distanceUnit: nil)
        XCTAssertEqual(event?.moreText, "+2 more records")
        XCTAssertEqual(event?.accessibilityLabel,
                       "New max weight for Bench, 100 kg. Also: estimated one-rep max, session volume")
    }

    func testCardTextForAHeavierSetWithRIR() throws {
        var state = PersonalRecordSessionState()
        let hits = detect(set(185, 1, rir: 0, unit: "lb"), snapshot(weight: 80, e1rm: 80, ladder: []), &state)
        let event = try XCTUnwrap(PersonalRecordEvent(hits: hits, identity: "name:bench", exerciseName: "Bench",
                                                      weightUnit: "lb", distanceUnit: nil))

        XCTAssertEqual(event.title, "New max weight · 185 lb")
        XCTAssertEqual(event.moreText, "+1 more record")
    }

    func testCardTextForARepRecord() throws {
        let event = try XCTUnwrap(card([.reps: 12]))

        XCTAssertEqual(event.title, "New rep record · 12 reps")
        XCTAssertNil(event.moreText)
    }

    func testBannerHoldsOnlyInAQASession() {
        XCTAssertEqual(PersonalBestBanner.autoDismissDelay(voiceOver: false, qaSession: false), .seconds(3))
        XCTAssertEqual(PersonalBestBanner.autoDismissDelay(voiceOver: true, qaSession: false), .seconds(8))
        XCTAssertNil(PersonalBestBanner.autoDismissDelay(voiceOver: false, qaSession: true))
        XCTAssertNil(PersonalBestBanner.autoDismissDelay(voiceOver: true, qaSession: true))
    }

    // MARK: - Payload and lookup

    func testDecodesRecordsPayload() throws {
        let json = """
        [{"history_key":"name:bench","movement_name":"Bench",
          "weight":{"value":100,"unit":"kg","set_id":"s1","achieved_at":"2026-10-01T10:00:00Z"},
          "volume":{"value":1500,"unit":"kg","workout_log_id":"w1","achieved_at":"2026-10-02T10:00:00Z"},
          "rep_ladder":[{"weight_kg":99.79,"reps":3},{"weight_kg":100,"reps":10}]},
         {"history_key":"name:run","movement_name":"Run","distance":{"value":5000,"unit":"m","set_id":"s2","achieved_at":"2026-10-01T10:00:00Z"},"rep_ladder":[]}]
        """
        let records = try JSONDecoder().decode([ExerciseRecords].self, from: Data(json.utf8))

        XCTAssertEqual(records.count, 2)
        XCTAssertEqual(records[0].weight?.setId, "s1")
        XCTAssertEqual(records[0].volume?.workoutLogId, "w1")
        XCTAssertNil(records[0].e1rm)
        XCTAssertEqual(records[0].repLadder, [RepLadderEntry(weightKg: 99.79, reps: 3), RepLadderEntry(weightKg: 100, reps: 10)])
        XCTAssertEqual(records[1].distance?.value, 5000)
    }

    func testRecordsLookupUsesTheExercisesHistoryKeys() {
        let exercise = WorkoutExercise(
            id: "exercise-id", workoutId: "workout-id", movementId: "movement-id",
            movementName: "", exerciseName: "", exerciseType: "set",
            section: "main", sectionId: nil, sortOrder: 0, suggestedSets: nil, suggestedReps: nil,
            resistanceType: "weight", weightType: nil, laterality: .bilateral,
            suggestedDuration: nil, suggestedDistance: nil, distanceUnit: nil,
            restDuration: nil, interSideRestSec: nil, notes: nil, supersetId: nil,
            movementNotes: nil, videoURL: nil, hasPhoto: false, movementInstructions: nil,
            exerciseCatalogId: nil, sets: nil, alternatives: nil, interval: nil, cardio: nil
        )
        let map = RecentSetsMapper.recordsMap([
            ExerciseRecords(historyKey: "name:back squat", movementName: "Back Squat"),
            ExerciseRecords(historyKey: "movement:movement-id", movementName: "Squat")
        ])

        XCTAssertEqual(RecentSetsMapper.bestMatch(for: exercise, loggedMovementName: "Back Squat", in: map)?.identity,
                       "name:back squat")
        XCTAssertEqual(RecentSetsMapper.bestMatch(for: exercise, loggedMovementName: "", in: map)?.identity,
                       "movement:movement-id")
    }

    func testAlternativeWithoutRecordsIsNotJudgedAgainstTheOriginal() {
        let records = RecentSetsMapper.recordsMap([
            ExerciseRecords(historyKey: "name:bench press", movementName: "Bench Press",
                            weight: PersonalRecordValue(value: 100, unit: "kg"))
        ])
        var tracker = PersonalRecordTracker()

        let event = tracker.commit(set(80, 5), for: benchPress, loggedMovementName: "Incline Bench Press",
                                   exerciseName: "Incline Bench Press", isFreeForm: false, isAlternative: true,
                                   records: records, recentSets: [:])

        XCTAssertNil(event)
        XCTAssertEqual(tracker.recordExerciseNames, [])
    }

    func testAlternativeWithRecordsIsJudgedAgainstItsOwn() {
        let records = RecentSetsMapper.recordsMap([
            ExerciseRecords(historyKey: "name:bench press", movementName: "Bench Press",
                            weight: PersonalRecordValue(value: 100, unit: "kg")),
            ExerciseRecords(historyKey: "name:incline bench press", movementName: "Incline Bench Press",
                            weight: PersonalRecordValue(value: 70, unit: "kg"))
        ])
        var tracker = PersonalRecordTracker()

        let event = tracker.commit(set(80, 5), for: benchPress, loggedMovementName: "Incline Bench Press",
                                   exerciseName: "Incline Bench Press", isFreeForm: false, isAlternative: true,
                                   records: records, recentSets: [:])

        XCTAssertEqual(event?.identity, "name:incline bench press")
        XCTAssertEqual(event?.headline, .weight)
        XCTAssertEqual(event?.valueText, "80 kg")
    }

    func testExerciseAsWrittenKeepsItsFallbackKeys() {
        let records = RecentSetsMapper.recordsMap([
            ExerciseRecords(historyKey: "movement:movement-id", movementName: "Bench Press",
                            weight: PersonalRecordValue(value: 70, unit: "kg"))
        ])
        var tracker = PersonalRecordTracker()

        let event = tracker.commit(set(80, 5), for: benchPress, loggedMovementName: "Bench Press",
                                   exerciseName: "Bench Press", isFreeForm: false,
                                   records: records, recentSets: [:])

        XCTAssertEqual(event?.identity, "movement:movement-id")
    }

    // MARK: - Helpers

    private let benchPress = WorkoutExercise(
        id: "exercise-id", workoutId: "workout-id", movementId: "movement-id",
        movementName: "Bench Press", exerciseName: "Bench Press", exerciseType: "set",
        section: "main", sectionId: nil, sortOrder: 0, suggestedSets: nil, suggestedReps: nil,
        resistanceType: "weight", weightType: nil, laterality: .bilateral,
        suggestedDuration: nil, suggestedDistance: nil, distanceUnit: nil,
        restDuration: nil, interSideRestSec: nil, notes: nil, supersetId: nil,
        movementNotes: nil, videoURL: nil, hasPhoto: false, movementInstructions: nil,
        exerciseCatalogId: nil, sets: nil, alternatives: nil, interval: nil, cardio: nil
    )

    private func snapshot(weight: Double? = nil, e1rm: Double? = nil, volume: Double? = nil,
                          ladder: [(Double, Int)]) -> ExerciseRecords {
        ExerciseRecords(
            historyKey: "name:bench", movementName: "Bench",
            weight: weight.map { PersonalRecordValue(value: $0, unit: "kg") },
            e1rm: e1rm.map { PersonalRecordValue(value: $0, unit: "kg") },
            volume: volume.map { PersonalRecordValue(value: $0, unit: "kg") },
            repLadder: ladder.map { RepLadderEntry(weightKg: $0.0, reps: $0.1) }
        )
    }

    private func set(_ weight: Double?, _ reps: Int?, rir: Int? = nil, unit: String = "kg",
                     weightRight: Double? = nil, repsRight: Int? = nil, rirRight: Int? = nil) -> LoggedSet {
        LoggedSet(reps: reps, weight: weight, weightUnit: unit, durationSeconds: nil, distance: nil,
                  distanceUnit: nil, bandBrand: "", bandColor: "", rir: rir, rirRight: rirRight,
                  weightRight: weightRight, repsRight: repsRight, durationRight: nil, distanceRight: nil)
    }

    private func detect(_ set: LoggedSet, _ records: ExerciseRecords, _ state: inout PersonalRecordSessionState,
                        exerciseType: String = "set") -> [PersonalRecordKind: Double] {
        PersonalRecordDetector.detect(set, exerciseType: exerciseType, resistanceType: "weight",
                                      isFreeForm: false, records: records, state: &state)
    }

    private func card(_ hits: [PersonalRecordKind: Double]) -> PersonalRecordEvent? {
        PersonalRecordEvent(hits: hits, identity: "name:bench", exerciseName: "Bench",
                            weightUnit: "kg", distanceUnit: nil)
    }
}
