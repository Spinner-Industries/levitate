import XCTest
@testable import Levitate

final class ExerciseLoggingTests: XCTestCase {
    func testWorkoutInfoDefaultsToHistoryWhenHistoryExists() {
        XCTAssertEqual(workoutInfoDefaultPage(hasHistory: true), 1)
    }

    func testWorkoutInfoDefaultsToSuggestionWithoutHistory() {
        XCTAssertEqual(workoutInfoDefaultPage(hasHistory: false), 0)
    }

    func testRecentSetsMapSeparatesConfiguredExerciseIdentities() {
        let timer = setLog(
            id: "timer-set", exerciseID: "timer-exercise",
            historyKey: "name:treadmill warm-up", movementName: "Treadmill Warm-up"
        )
        let strength = setLog(
            id: "strength-set", exerciseID: "strength-exercise",
            historyKey: "name:back squat", movementName: "Back Squat"
        )

        let map = RecentSetsMapper.map([timer, strength])

        XCTAssertEqual(map["timer-exercise"]?.map(\.id), ["timer-set"])
        XCTAssertEqual(map["strength-exercise"]?.map(\.id), ["strength-set"])
        XCTAssertEqual(map["name:treadmill warm-up"]?.map(\.id), ["timer-set"])
        XCTAssertEqual(map["name:back squat"]?.map(\.id), ["strength-set"])
        XCTAssertEqual(map["Treadmill Warm-up"]?.map(\.id), ["timer-set"])
        XCTAssertEqual(map["Back Squat"]?.map(\.id), ["strength-set"])
    }

    func testRecentSetsMapIncludesFreeFormNamedHistory() {
        let freeForm = setLog(id: "free-form-set", exerciseID: nil, movementName: "Custom Carry")

        let map = RecentSetsMapper.map([freeForm])

        XCTAssertEqual(map["Custom Carry"]?.map(\.id), ["free-form-set"])
    }

    // The server keys name history as `name:<trimmed, lowercased>`, so an
    // exercise titled "Back Squat" must still find sets logged as "back squat".
    func testNameKeyMatchesTheServersHistoryKeyForm() {
        XCTAssertEqual(RecentSetsMapper.nameKey("  Back Squat "), "name:back squat")
        XCTAssertEqual(RecentSetsMapper.nameKey("back squat"), "name:back squat")
    }

    func testNameKeyIsNilForABlankName() {
        XCTAssertNil(RecentSetsMapper.nameKey(""))
        XCTAssertNil(RecentSetsMapper.nameKey("   "))
    }

    func testBestSetsMapUsesHistoryAndCompatibilityKeys() {
        let best = setLog(
            id: "best", exerciseID: "exercise-id",
            historyKey: "name:back squat", movementName: "Back Squat", weight: 100
        )

        let map = RecentSetsMapper.bestMap([best])

        XCTAssertEqual(map["name:back squat"]?.id, "best")
        XCTAssertEqual(map["exercise-id"]?.id, "best")
        XCTAssertEqual(map["Back Squat"]?.id, "best")
    }

    func testExerciseLookupKeysPreferLoggedNameIdentity() {
        let exercise = workoutExercise(
            id: "exercise-id", movementId: "movement-id",
            movementName: "Squat", exerciseName: "Back Squat"
        )

        XCTAssertEqual(
            RecentSetsMapper.lookupKeys(for: exercise, loggedMovementName: " Goblet Squat "),
            [
                "name:goblet squat", "movement:movement-id", "name:back squat", "name:squat",
                "exercise:exercise-id", "exercise-id", " Goblet Squat ", "Back Squat", "Squat"
            ]
        )
    }

    func testExerciseLookupUsesMovementKeyWhenNamesAreBlank() {
        let exercise = workoutExercise(
            id: "exercise-id", movementId: "movement-id", movementName: "", exerciseName: ""
        )
        let best = setLog(
            id: "best", exerciseID: nil, historyKey: "movement:movement-id", movementName: "", weight: 50
        )

        let match = RecentSetsMapper.bestMatch(
            for: exercise, loggedMovementName: "", in: RecentSetsMapper.bestMap([best])
        )

        XCTAssertEqual(match?.set.id, "best")
        XCTAssertEqual(match?.identity, "movement:movement-id")
    }

    func testExerciseLookupUsesExerciseFallbackWhenNamesAndMovementAreBlank() {
        let exercise = workoutExercise(
            id: "exercise-id", movementId: nil, movementName: "", exerciseName: ""
        )
        let best = setLog(
            id: "best", exerciseID: nil, historyKey: "exercise:exercise-id", movementName: "", weight: 50
        )

        let match = RecentSetsMapper.bestMatch(
            for: exercise, loggedMovementName: "", in: RecentSetsMapper.bestMap([best])
        )

        XCTAssertEqual(match?.identity, "exercise:exercise-id")
    }

    func testExerciseLookupUsesMatchedAliasWhenHistoryKeyIsAbsent() {
        let exercise = workoutExercise(
            id: "exercise-id", movementId: nil, movementName: "Squat", exerciseName: ""
        )
        let best = setLog(id: "best", exerciseID: "exercise-id", movementName: "")

        let match = RecentSetsMapper.bestMatch(
            for: exercise, loggedMovementName: "Squat", in: RecentSetsMapper.bestMap([best])
        )

        XCTAssertEqual(match?.identity, "exercise-id")
    }

    func testFreeFormTitleMatchesNormalizedNameKey() {
        let exercise = workoutExercise(
            id: "local-id", movementId: nil, movementName: "", exerciseName: "Custom Carry"
        )
        let loggedName = loggedMovementName(
            selected: nil, movementName: exercise.movementName,
            exerciseName: exercise.exerciseName, isPersisted: false
        )
        let best = setLog(
            id: "best", exerciseID: nil, historyKey: "name:custom carry",
            movementName: "Custom Carry", weight: 32
        )

        let match = RecentSetsMapper.bestMatch(
            for: exercise, loggedMovementName: loggedName, in: RecentSetsMapper.bestMap([best])
        )

        XCTAssertEqual(match?.identity, "name:custom carry")
    }

    func testPersonalBestAwardLimiterSurfacesAtMostThreeRecords() {
        var limiter = PersonalBestAwardLimiter()

        XCTAssertTrue(limiter.shouldSurface(isPersonalBest: true))
        XCTAssertTrue(limiter.shouldSurface(isPersonalBest: true))
        XCTAssertTrue(limiter.shouldSurface(isPersonalBest: true))
        XCTAssertFalse(limiter.shouldSurface(isPersonalBest: true))
        XCTAssertEqual(limiter.surfacedCount, PersonalBestAwardLimiter.maximumAwardsPerSession)
    }

    // An exercise added mid-session logs no exercise_id, so a blank movement
    // name would leave its sets with no identity and no future history.
    func testLoggedMovementNameFallsBackToTitleForAddedCustomExercise() {
        XCTAssertEqual(
            loggedMovementName(
                selected: nil, movementName: "", exerciseName: "Sandbag Carry", isPersisted: false
            ),
            "Sandbag Carry"
        )
    }

    // #3360: History titles an added exercise's section by the name its sets
    // carry, so Plank must not log as its movement, Anti-Extension.
    func testLoggedMovementNameIsTheTitleForAnAddedExercise() {
        XCTAssertEqual(
            loggedMovementName(
                selected: nil, movementName: "Anti-Extension", exerciseName: "Plank", isPersisted: false
            ),
            "Plank"
        )
    }

    func testLoggedMovementNameFallsBackToTheMovementForAnUntitledAddedExercise() {
        XCTAssertEqual(
            loggedMovementName(
                selected: nil, movementName: "Squat", exerciseName: " ", isPersisted: false
            ),
            "Squat"
        )
    }

    func testLoggedMovementNameKeepsThePersistedExercisesMovement() {
        XCTAssertEqual(
            loggedMovementName(
                selected: nil, movementName: "Squat", exerciseName: "Back Squat", isPersisted: true
            ),
            "Squat"
        )
    }

    // A persisted exercise resolves its name server-side from
    // workout_exercises; substituting the title would fork its history.
    func testLoggedMovementNameLeavesPersistedExercisesUntouched() {
        XCTAssertEqual(
            loggedMovementName(
                selected: nil, movementName: "", exerciseName: "Back Squat", isPersisted: true
            ),
            ""
        )
    }

    func testLoggedMovementNameHonorsAnAlternativeChosenMidSession() {
        XCTAssertEqual(
            loggedMovementName(
                selected: "Goblet Squat", movementName: "Squat", exerciseName: "Back Squat",
                isPersisted: true
            ),
            "Goblet Squat"
        )
    }

    // #3359: an exercise added mid-session and not kept has no workout
    // exercise row, so its sets carry its name for History to title them.
    func testLoggedExerciseNameNamesAnAddedExercise() {
        XCTAssertEqual(
            loggedExerciseName(chosen: nil, exerciseName: "Bulgarian Split Squat", isPersisted: false),
            "Bulgarian Split Squat"
        )
    }

    func testLoggedExerciseNameLeavesPersistedExercisesToTheServer() {
        XCTAssertNil(loggedExerciseName(chosen: nil, exerciseName: "Back Squat", isPersisted: true))
    }

    // A set logged as an alternative carries its name, so History titles it
    // "Incline Bench Press" rather than the exercise as written (#144).
    func testLoggedExerciseNameNamesAPersistedSetByTheAlternativePicked() {
        XCTAssertEqual(
            loggedExerciseName(chosen: "Incline Bench Press", exerciseName: "Bench Press", isPersisted: true),
            "Incline Bench Press"
        )
    }

    // An added exercise's slot pick already names the set.
    func testLoggedExerciseNameDefersToAChoice() {
        XCTAssertNil(loggedExerciseName(chosen: "Goblet Squat", exerciseName: "Squat", isPersisted: false))
    }

    func testLoggedExerciseNameOmitsABlankTitle() {
        XCTAssertNil(loggedExerciseName(chosen: nil, exerciseName: "  ", isPersisted: false))
    }

    func testStampedChosenNameIsTheAlternativePicked() {
        XCTAssertEqual(
            stampedChosenName(selectedAlternative: "Incline Bench Press", slotLoggedName: nil),
            "Incline Bench Press"
        )
    }

    func testStampedChosenNameFallsBackToTheSlotsPick() {
        XCTAssertEqual(stampedChosenName(selectedAlternative: nil, slotLoggedName: "Goblet Squat"), "Goblet Squat")
    }

    func testStampedChosenNameIsNilForTheExerciseAsWritten() {
        XCTAssertNil(stampedChosenName(selectedAlternative: nil, slotLoggedName: nil))
    }

    // A set of Bench Press logged before a switch to Incline Bench Press keeps
    // its name; only the set logged after the switch is saved as the
    // alternative, whatever is selected when the workout finishes (#138).
    func testSwitchingToAnAlternativeDoesNotRelabelSetsAlreadyLogged() {
        var selected: String? = nil
        let before = stampedChosenName(selectedAlternative: selected, slotLoggedName: nil)
        selected = "Incline Bench Press"
        let after = stampedChosenName(selectedAlternative: selected, slotLoggedName: nil)

        let names = [before, after].map {
            loggedMovementName(selected: $0, movementName: "Bench Press", exerciseName: "Bench Press", isPersisted: true)
        }

        XCTAssertEqual(names, ["Bench Press", "Incline Bench Press"])
    }

    func testSwitchingBackToTheOriginalDoesNotRelabelTheAlternativesSets() {
        var selected: String? = "Incline Bench Press"
        let during = stampedChosenName(selectedAlternative: selected, slotLoggedName: nil)
        selected = nil
        let after = stampedChosenName(selectedAlternative: selected, slotLoggedName: nil)

        let names = [during, after].map {
            loggedMovementName(selected: $0, movementName: "Bench Press", exerciseName: "Bench Press", isPersisted: true)
        }

        XCTAssertEqual(names, ["Incline Bench Press", "Bench Press"])
    }

    func testSetLogInputEncodesTheExerciseNameOnlyWhenSet() throws {
        var input = SetLogInput(
            exerciseID: "", movementName: "Lunge", setNumber: 1,
            weight: 25, weightUnit: "lb", reps: 8, durationSeconds: nil,
            distance: nil, distanceUnit: nil, bandBrand: nil, bandColor: nil,
            rir: nil, rirRight: nil, weightRight: 30, repsRight: 6,
            durationRight: nil, distanceRight: nil
        )
        var object = try XCTUnwrap(
            JSONSerialization.jsonObject(with: JSONEncoder().encode(input)) as? [String: Any]
        )
        XCTAssertNil(object["exercise_name"])

        input.exerciseName = "Bulgarian Split Squat"
        object = try XCTUnwrap(
            JSONSerialization.jsonObject(with: JSONEncoder().encode(input)) as? [String: Any]
        )
        XCTAssertEqual(object["exercise_name"] as? String, "Bulgarian Split Squat")
        XCTAssertEqual(object["movement_name"] as? String, "Lunge")
    }

    func testWeightedHistoryNormalizedForTimer() {
        var history = ExerciseInput(
            weightText: "210",
            repsText: "8",
            durationText: "",
            distanceText: "100"
        )
        history.weightRightText = "205"
        history.repsRightText = "7"
        history.distanceRightText = "90"

        let input = history.normalized(
            for: "timer",
            isBilateral: true,
            suggestedDuration: 30
        )

        XCTAssertEqual(input.durationText, "30")
        XCTAssertEqual(input.weightText, "")
        XCTAssertEqual(input.repsText, "")
        XCTAssertEqual(input.distanceText, "")
        XCTAssertEqual(input.weightRightText, "")
        XCTAssertEqual(input.repsRightText, "")
        XCTAssertEqual(input.distanceRightText, "")
        XCTAssertEqual(input.durationRightText, "")
    }

    func testTimerSerializationContainsOnlyDurationAndMetadata() {
        var input = populatedInput
        input.durationText = "30"
        input.durationRightText = "25"

        let logged = input.loggedSet(
            for: "timer",
            isBilateral: false,
            weightUnit: "lb",
            distanceUnit: "m"
        )

        XCTAssertEqual(logged.durationSeconds, 30)
        XCTAssertEqual(logged.durationRight, 25)
        XCTAssertNil(logged.weight)
        XCTAssertNil(logged.reps)
        XCTAssertNil(logged.distance)
        XCTAssertEqual(logged.weightRight, 0)
        XCTAssertEqual(logged.repsRight, 0)
        XCTAssertEqual(logged.distanceRight, 0)
        XCTAssertEqual(logged.rir, 2)
    }

    func testSetSerializationDropsTimerAndDistanceValues() {
        let logged = populatedInput.loggedSet(
            for: "set",
            isBilateral: false,
            weightUnit: "kg",
            distanceUnit: "m"
        )

        XCTAssertEqual(logged.weight, 210)
        XCTAssertEqual(logged.reps, 8)
        XCTAssertEqual(logged.weightRight, 205)
        XCTAssertEqual(logged.repsRight, 7)
        XCTAssertNil(logged.durationSeconds)
        XCTAssertNil(logged.distance)
        XCTAssertEqual(logged.durationRight, 0)
        XCTAssertEqual(logged.distanceRight, 0)
    }

    func testDistanceSerializationContainsOnlyDistance() {
        let logged = populatedInput.loggedSet(
            for: "distance",
            isBilateral: false,
            weightUnit: "lb",
            distanceUnit: "m"
        )

        XCTAssertEqual(logged.distance, 100)
        XCTAssertEqual(logged.distanceRight, 90)
        XCTAssertNil(logged.weight)
        XCTAssertNil(logged.reps)
        XCTAssertNil(logged.durationSeconds)
        XCTAssertEqual(logged.weightRight, 0)
        XCTAssertEqual(logged.repsRight, 0)
        XCTAssertEqual(logged.durationRight, 0)
    }

    func testCardioSerializationContainsOnlyDuration() {
        let logged = populatedInput.loggedSet(
            for: "cardio",
            isBilateral: false,
            weightUnit: "lb",
            distanceUnit: "m"
        )

        XCTAssertEqual(logged.durationSeconds, 45)
        XCTAssertEqual(logged.durationRight, 40)
        XCTAssertNil(logged.weight)
        XCTAssertNil(logged.reps)
        XCTAssertNil(logged.distance)
        XCTAssertEqual(logged.weightRight, 0)
        XCTAssertEqual(logged.repsRight, 0)
        XCTAssertEqual(logged.distanceRight, 0)
    }

    func testIntervalSerializationUsesSetFallback() {
        let logged = populatedInput.loggedSet(
            for: "interval",
            isBilateral: false,
            weightUnit: "lb",
            distanceUnit: "m"
        )

        XCTAssertEqual(logged.weight, 210)
        XCTAssertEqual(logged.reps, 8)
        XCTAssertEqual(logged.weightRight, 205)
        XCTAssertEqual(logged.repsRight, 7)
        XCTAssertNil(logged.durationSeconds)
        XCTAssertNil(logged.distance)
        XCTAssertEqual(logged.durationRight, 0)
        XCTAssertEqual(logged.distanceRight, 0)
    }

    func testBilateralSerializationDropsAllRightSideValues() {
        let logged = populatedInput.loggedSet(
            for: "set",
            isBilateral: true,
            weightUnit: "lb",
            distanceUnit: nil
        )

        XCTAssertFalse(logged.isUnilateral)
        XCTAssertNil(logged.weightRight)
        XCTAssertNil(logged.repsRight)
        XCTAssertNil(logged.durationRight)
        XCTAssertNil(logged.distanceRight)
        XCTAssertNil(logged.rirRight)
    }

    func testSingleSideUnilateralSerializationStoresZeroForEveryRightSideValue() {
        var input = ExerciseInput(weightText: "50", repsText: "8", rir: 2)
        input.rirRight = nil

        let logged = input.loggedSet(
            for: "set",
            isBilateral: false,
            weightUnit: "lb",
            distanceUnit: nil
        )

        XCTAssertEqual(logged.weightRight, 0)
        XCTAssertEqual(logged.repsRight, 0)
        XCTAssertEqual(logged.durationRight, 0)
        XCTAssertEqual(logged.distanceRight, 0)
        // Effort is the exception: RIR 0 means "to failure", so an unrecorded side stays nil.
        XCTAssertNil(logged.rirRight)
        XCTAssertFalse(logged.isUnilateral)
    }

    func testUnilateralEmptyRepsLogSuggestedRepsOnBothSides() {
        var input = ExerciseInput(weightText: "10")
        input.weightRightText = "10"

        let logged = input.loggedSet(
            for: "set",
            laterality: .unilateral,
            weightUnit: "lb",
            distanceUnit: nil,
            suggestedReps: 15
        )

        XCTAssertEqual(logged.reps, 15)
        XCTAssertEqual(logged.repsRight, 15)
        XCTAssertEqual(logged.weight, 10)
        XCTAssertEqual(logged.weightRight, 10)
    }

    func testUnilateralTypedRightRepsOverrideSuggestion() {
        var input = ExerciseInput(weightText: "10", repsText: "12")
        input.weightRightText = "10"
        input.repsRightText = "9"

        let logged = input.loggedSet(
            for: "set",
            laterality: .unilateral,
            weightUnit: "lb",
            distanceUnit: nil,
            suggestedReps: 15
        )

        XCTAssertEqual(logged.reps, 12)
        XCTAssertEqual(logged.repsRight, 9)
    }

    func testUnilateralEmptyDistanceLogsSuggestedDistanceOnBothSides() {
        let logged = ExerciseInput().loggedSet(
            for: "distance",
            laterality: .unilateral,
            weightUnit: "lb",
            distanceUnit: "m",
            suggestedDistance: 40
        )

        XCTAssertEqual(logged.distance, 40)
        XCTAssertEqual(logged.distanceRight, 40)
    }

    func testUnilateralEmptyDurationLogsSuggestedDurationOnBothSides() {
        let logged = ExerciseInput().loggedSet(
            for: "timer",
            laterality: .unilateral,
            weightUnit: "lb",
            distanceUnit: nil,
            suggestedDuration: 45
        )

        XCTAssertEqual(logged.durationSeconds, 45)
        XCTAssertEqual(logged.durationRight, 45)
    }

    func testUnilateralTypedRightDurationOverridesSuggestion() {
        var input = ExerciseInput()
        input.durationText = "40"
        input.durationRightText = "35"

        let logged = input.loggedSet(
            for: "timer",
            laterality: .unilateral,
            weightUnit: "lb",
            distanceUnit: nil,
            suggestedDuration: 45
        )

        XCTAssertEqual(logged.durationSeconds, 40)
        XCTAssertEqual(logged.durationRight, 35)
    }

    func testSetLogWithNullRightSideIsNotUnilateral() {
        let logged = setLog(
            id: "historical-bilateral", exerciseID: "exercise-id", movementName: "Back Squat"
        )

        XCTAssertFalse(logged.isUnilateral)
        XCTAssertFalse(logged.hasRecordedRightSide)
    }

    func testSetLogWithZeroRightSideIsNotUnilateral() {
        let logged = SetLog(
            id: "zero-right", exerciseID: "exercise-id", historyKey: nil,
            movementName: "Single-arm Row", setNumber: 1,
            weight: 50, weightUnit: "lb", reps: 8, durationSeconds: nil,
            distance: nil, distanceUnit: nil, bandBrand: nil, bandColor: nil,
            rir: 2, rirRight: nil, weightRight: 0, repsRight: 0,
            durationRight: 0, distanceRight: 0
        )

        XCTAssertFalse(logged.isUnilateral)
        XCTAssertTrue(logged.hasRecordedRightSide)
    }

    func testWorkoutLogDetailShowsZeroRightSideForLeftOnlySet() {
        let logged = SetLog(
            id: "zero-right", exerciseID: "exercise-id", historyKey: nil,
            movementName: "Single-arm Row", setNumber: 1,
            weight: 50, weightUnit: "lb", reps: 8, durationSeconds: nil,
            distance: nil, distanceUnit: nil, bandBrand: nil, bandColor: nil,
            rir: 2, rirRight: nil, weightRight: 0, repsRight: 0,
            durationRight: 0, distanceRight: 0
        )

        XCTAssertEqual(
            WorkoutLogDetailView.unilateralDescription(logged),
            "L 8 @ 50 lb · R 0 reps"
        )
    }

    func testWorkoutLogDetailShowsZeroRightRepsForLeftOnlyBodyweightSet() {
        let logged = SetLog(
            id: "zero-right-bodyweight", exerciseID: "exercise-id", historyKey: nil,
            movementName: "Air Squat", setNumber: 1,
            weight: nil, weightUnit: "lb", reps: 12, durationSeconds: nil,
            distance: nil, distanceUnit: nil, bandBrand: nil, bandColor: nil,
            rir: nil, rirRight: nil, weightRight: 0, repsRight: 0,
            durationRight: 0, distanceRight: 0
        )

        XCTAssertEqual(
            WorkoutLogDetailView.unilateralDescription(logged),
            "L 12 reps · R 0 reps"
        )
    }

    func testWorkoutLogDetailShowsZeroRightDurationForLeftOnlyTimedSet() {
        let logged = SetLog(
            id: "zero-right-timed", exerciseID: "exercise-id", historyKey: nil,
            movementName: "Side Plank", setNumber: 1,
            weight: nil, weightUnit: "lb", reps: nil, durationSeconds: 30,
            distance: nil, distanceUnit: nil, bandBrand: nil, bandColor: nil,
            rir: nil, rirRight: nil, weightRight: 0, repsRight: 0,
            durationRight: 0, distanceRight: 0
        )

        XCTAssertEqual(
            WorkoutLogDetailView.unilateralDescription(logged),
            "L 30s · R 0s"
        )
    }

    func testWorkoutLogDetailDescribesHistoricalNullRightSideAsBilateral() {
        let logged = SetLog(
            id: "null-right", exerciseID: "exercise-id", historyKey: nil,
            movementName: "Back Squat", setNumber: 1,
            weight: 225, weightUnit: "lb", reps: 5, durationSeconds: nil,
            distance: nil, distanceUnit: nil, bandBrand: nil, bandColor: nil,
            rir: 2, rirRight: nil, weightRight: nil, repsRight: nil,
            durationRight: nil, distanceRight: nil
        )

        XCTAssertEqual(
            WorkoutLogDetailView.unilateralDescription(logged),
            "5 reps @ 225 lb"
        )
    }

    func testSetLogWithPerformedRightSideIsUnilateral() {
        let logged = SetLog(
            id: "performed-right", exerciseID: "exercise-id", historyKey: nil,
            movementName: "Single-arm Row", setNumber: 1,
            weight: 50, weightUnit: "lb", reps: 8, durationSeconds: nil,
            distance: nil, distanceUnit: nil, bandBrand: nil, bandColor: nil,
            rir: 2, rirRight: 1, weightRight: 45, repsRight: 8,
            durationRight: nil, distanceRight: nil
        )

        XCTAssertTrue(logged.isUnilateral)
        XCTAssertTrue(logged.hasRecordedRightSide)
    }

    func testLoggedSetUsesTheSameZeroRightSideSemantics() {
        let logged = LoggedSet(
            reps: 8, weight: 50, weightUnit: "lb", durationSeconds: nil,
            distance: nil, distanceUnit: nil, bandBrand: "", bandColor: "",
            rir: 2, rirRight: nil, weightRight: 0, repsRight: 0,
            durationRight: 0, distanceRight: 0
        )

        XCTAssertFalse(logged.isUnilateral)
    }

    private var populatedInput: ExerciseInput {
        var input = ExerciseInput(
            weightText: "210",
            repsText: "8",
            durationText: "45",
            distanceText: "100",
            rir: 2
        )
        input.rirRight = 1
        input.weightRightText = "205"
        input.repsRightText = "7"
        input.durationRightText = "40"
        input.distanceRightText = "90"
        return input
    }

    private func setLog(
        id: String,
        exerciseID: String?,
        historyKey: String? = nil,
        movementName: String,
        weight: Double? = nil,
        weightUnit: String = "lb"
    ) -> SetLog {
        SetLog(
            id: id, exerciseID: exerciseID, historyKey: historyKey, movementName: movementName, setNumber: 1,
            weight: weight, weightUnit: weightUnit, reps: nil, durationSeconds: nil,
            distance: nil, distanceUnit: nil, bandBrand: nil, bandColor: nil,
            rir: nil, rirRight: nil, weightRight: nil, repsRight: nil,
            durationRight: nil, distanceRight: nil
        )
    }

    private func workoutExercise(
        id: String,
        movementId: String?,
        movementName: String,
        exerciseName: String
    ) -> WorkoutExercise {
        WorkoutExercise(
            id: id, workoutId: "workout-id", movementId: movementId,
            movementName: movementName, exerciseName: exerciseName, exerciseType: "set",
            section: "main", sectionId: nil, sortOrder: 0, suggestedSets: nil, suggestedReps: nil,
            resistanceType: "weight", weightType: nil, laterality: .bilateral,
            suggestedDuration: nil, suggestedDistance: nil, distanceUnit: nil,
            restDuration: nil, interSideRestSec: nil, notes: nil, supersetId: nil,
            movementNotes: nil, videoURL: nil, hasPhoto: false, movementInstructions: nil,
            exerciseCatalogId: nil, sets: nil, alternatives: nil, interval: nil, cardio: nil
        )
    }
}
