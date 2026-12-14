import XCTest
@testable import Levitate

final class AppLeadsSessionDurationTests: XCTestCase {
    func testFullyTimedStandaloneWorkoutIncludesSetupWorkAndRest() {
        let slots: [WorkoutSlot] = [
            .single(exercise(type: "timer", sets: 3, duration: 20, rest: 10)),
            .single(exercise(id: "cardio", type: "cardio", sets: 2, duration: 45, rest: nil)),
        ]

        XCTAssertEqual(
            AppLeadsSessionDuration.totalSeconds(setupDuration: 15, defaultRestDuration: 30, slots: slots),
            255
        )
    }

    func testFullyTimedGroupUsesRoundsAndConfiguredGroupRests() {
        let group = superset(rounds: 3, restBetween: 5, restAfterRound: 20)
        let slots: [WorkoutSlot] = [
            .superset(group, [
                exercise(id: "one", type: "timer", sets: nil, duration: 10),
                exercise(id: "two", type: "cardio", sets: nil, duration: 15),
            ]),
        ]

        XCTAssertEqual(
            AppLeadsSessionDuration.totalSeconds(setupDuration: 10, defaultRestDuration: 60, slots: slots),
            140
        )
    }

    func testAGroupsSetupTimeCountsOnce() {
        let group = superset(rounds: 3, restBetween: 5, restAfterRound: 20, setup: 30)
        let slots: [WorkoutSlot] = [
            .superset(group, [
                exercise(id: "one", type: "timer", sets: nil, duration: 10),
                exercise(id: "two", type: "cardio", sets: nil, duration: 15),
            ]),
        ]

        XCTAssertEqual(
            AppLeadsSessionDuration.totalSeconds(setupDuration: 10, defaultRestDuration: 60, slots: slots),
            170,
            "the 140 seconds of the group without it, plus 30 once — not once a round"
        )
    }

    func testUnilateralWorkIncludesBothSidesAndInterSideRest() {
        let standalone = exercise(
            type: "timer", sets: 2, duration: 20, isBilateral: false,
            rest: 12, interSideRest: 7
        )
        let grouped = exercise(
            id: "grouped", type: "timer", sets: nil, duration: 15,
            isBilateral: false, rest: 99, interSideRest: nil
        )
        let group = superset(rounds: 2, restBetween: 4, restAfterRound: 9)

        XCTAssertEqual(
            AppLeadsSessionDuration.totalSeconds(
                setupDuration: 0,
                defaultRestDuration: 30,
                slots: [.single(standalone), .superset(group, [grouped])]
            ),
            195
        )
    }

    func testMixedOrUnsupportedWorkoutIsIndeterminate() {
        for type in ["set", "distance", "interval", "unknown"] {
            XCTAssertNil(
                AppLeadsSessionDuration.totalSeconds(
                    setupDuration: 0,
                    defaultRestDuration: 30,
                    slots: [.single(exercise(type: type, sets: 2, duration: 30))]
                ),
                type
            )
        }
    }

    func testMissingOrNonPositiveDurationAndCountAreIndeterminate() {
        let cases = [
            exercise(type: "timer", sets: 2, duration: nil),
            exercise(type: "timer", sets: 2, duration: 0),
            exercise(type: "timer", sets: nil, duration: 30),
            exercise(type: "timer", sets: 0, duration: 30),
        ]

        for exercise in cases {
            XCTAssertNil(
                AppLeadsSessionDuration.totalSeconds(
                    setupDuration: 0, defaultRestDuration: 30, slots: [.single(exercise)]
                )
            )
        }

        XCTAssertNil(
            AppLeadsSessionDuration.totalSeconds(
                setupDuration: 0,
                defaultRestDuration: 30,
                slots: [.superset(superset(rounds: 0), [exercise(type: "timer", sets: nil, duration: 30)])]
            )
        )
    }

    func testRecalculatesFromChangedActiveSlotPlan() {
        let required = WorkoutSlot.single(exercise(type: "timer", sets: 1, duration: 30, rest: 10))
        let optional = WorkoutSlot.superset(
            superset(id: "optional", rounds: 2, restBetween: 5, restAfterRound: 10),
            [exercise(id: "optional-exercise", type: "timer", sets: nil, duration: 20)]
        )

        XCTAssertEqual(
            AppLeadsSessionDuration.totalSeconds(
                setupDuration: 5, defaultRestDuration: 30, slots: [required, optional]
            ),
            95
        )
        XCTAssertEqual(
            AppLeadsSessionDuration.totalSeconds(
                setupDuration: 5, defaultRestDuration: 30, slots: [required]
            ),
            45
        )
    }

    private func exercise(
        id: String = "exercise",
        type: String,
        sets: Int?,
        duration: Int?,
        isBilateral: Bool = true,
        rest: Int? = nil,
        interSideRest: Int? = nil
    ) -> WorkoutExercise {
        WorkoutExercise(
            id: id, workoutId: "workout", movementId: nil, movementName: id,
            exerciseName: id, exerciseType: type, section: "main", sectionId: nil,
            sortOrder: 0, suggestedSets: sets, suggestedReps: nil,
            resistanceType: nil, weightType: nil, laterality: Laterality(isBilateral: isBilateral),
            suggestedDuration: duration, suggestedDistance: nil, distanceUnit: nil,
            restDuration: rest, interSideRestSec: interSideRest, notes: nil,
            supersetId: nil, movementNotes: nil, videoURL: nil, hasPhoto: false,
            movementInstructions: nil, exerciseCatalogId: nil, sets: nil,
            alternatives: nil, interval: nil, cardio: nil
        )
    }

    private func superset(
        id: String = "group",
        rounds: Int,
        restBetween: Int = 0,
        restAfterRound: Int = 0,
        setup: Int = 0
    ) -> Superset {
        Superset(
            id: id, workoutId: "workout", name: id, section: "main", sectionId: nil,
            sortOrder: 0, rounds: rounds, isOptional: false,
            restBetweenExercisesSec: restBetween, restAfterRoundSec: restAfterRound, setupSec: setup
        )
    }
}
