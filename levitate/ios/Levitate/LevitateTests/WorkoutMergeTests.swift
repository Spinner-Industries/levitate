import XCTest
@testable import Levitate

final class WorkoutMergeTests: XCTestCase {
    func testMergePreservesSourceAndSectionOrderAndReindexesExercises() {
        let first = workout(
            id: "workout-a",
            sections: sections(prefix: "a"),
            exercises: [
                exercise(id: "a-cooldown", workoutID: "workout-a", section: "cooldown", sectionID: "a-cooldown", sortOrder: 2),
                exercise(id: "a-main", workoutID: "workout-a", section: "main", sectionID: "a-main", sortOrder: 1, supersetID: "superset-a"),
                exercise(id: "a-warmup", workoutID: "workout-a", section: "warmup", sectionID: "a-warmup", sortOrder: 0),
            ]
        )
        let second = workout(
            id: "workout-b",
            sections: sections(prefix: "b"),
            exercises: [
                exercise(id: "b-main", workoutID: "workout-b", section: "main", sectionID: "b-main", sortOrder: 1),
                exercise(id: "b-warmup", workoutID: "workout-b", section: "warmup", sectionID: "b-warmup", sortOrder: 0),
                exercise(id: "b-cooldown", workoutID: "workout-b", section: "cooldown", sectionID: "b-cooldown", sortOrder: 2),
            ]
        )

        let merged = mergeWorkouts([first, second])

        XCTAssertEqual(merged.map(\.id), [
            "a-warmup", "a-main", "a-cooldown",
            "b-warmup", "b-main", "b-cooldown",
        ])
        XCTAssertEqual(merged.map(\.sortOrder), Array(0..<6))
        XCTAssertEqual(merged.first { $0.id == "a-main" }?.supersetId, "superset-a")
        XCTAssertEqual(mergedWorkoutSections([first, second]).map(\.sortOrder), Array(0..<6))
    }

    func testSameNamedCustomSectionsRemainDistinct() {
        let firstSection = WorkoutSection(id: "mobility-a", name: "Mobility", sortOrder: 0)
        let secondSection = WorkoutSection(id: "mobility-b", name: "Mobility", sortOrder: 0)
        let first = workout(
            id: "workout-a", sections: [firstSection],
            exercises: [exercise(id: "a", workoutID: "workout-a", section: "mobility", sectionID: firstSection.id, sortOrder: 0)]
        )
        let second = workout(
            id: "workout-b", sections: [secondSection],
            exercises: [exercise(id: "b", workoutID: "workout-b", section: "mobility", sectionID: secondSection.id, sortOrder: 0)]
        )

        XCTAssertEqual(mergedWorkoutSections([first, second]).map(\.id), ["mobility-a", "mobility-b"])
        XCTAssertEqual(mergeWorkouts([first, second]).compactMap(\.sectionId), ["mobility-a", "mobility-b"])
    }

    func testExerciseWithoutSectionDefaultsToItsSourceWorkoutFirstSection() {
        let detail = workout(
            id: "workout",
            sections: sections(prefix: "source"),
            exercises: [exercise(id: "unassigned", workoutID: "workout", section: "", sectionID: nil, sortOrder: 9)]
        )

        let merged = mergeWorkouts([detail])

        XCTAssertEqual(merged.first?.sectionId, "source-warmup")
        XCTAssertEqual(merged.first?.section, "warmup")
    }

    func testExerciseWithoutValidSectionDefaultsToFirstCustomSection() {
        let firstSection = WorkoutSection(id: "strength", name: "Strength", sortOrder: 0)
        let detail = workout(
            id: "workout",
            sections: [firstSection],
            exercises: [exercise(
                id: "unassigned",
                workoutID: "workout",
                section: "deleted section",
                sectionID: "missing",
                sortOrder: 0
            )]
        )

        let merged = mergeWorkouts([detail])

        XCTAssertEqual(merged.first?.sectionId, firstSection.id)
        XCTAssertEqual(merged.first?.section, "strength")
    }

    func testWorkoutWithoutSectionsUsesFreeFormMainSection() {
        let detail = workout(
            id: "workout",
            sections: [],
            exercises: [exercise(
                id: "free-form",
                workoutID: "workout",
                section: "",
                sectionID: nil,
                sortOrder: 0
            )]
        )

        let merged = mergeWorkouts([detail])

        XCTAssertEqual(merged.map(\.id), ["free-form"])
        XCTAssertEqual(merged.first?.sectionId, WorkoutSection.freeFormMain.id)
        XCTAssertEqual(merged.first?.section, WorkoutSection.freeFormMain.name.lowercased())
        XCTAssertEqual(mergedWorkoutSections([detail]).map(\.id), [WorkoutSection.freeFormMain.id])
    }

    func testCombinedLaunchCarriesEveryWorkoutsSectionsAndExercises() throws {
        let bravoBlock = WorkoutSection(id: "bravo-block", name: "QA1 Bravo Block", sortOrder: 0)
        let alphaBlock = WorkoutSection(id: "alpha-block", name: "QA1 Alpha Block", sortOrder: 0)
        let bravo = workout(
            id: "bravo", sections: [bravoBlock],
            exercises: [exercise(id: "bench", workoutID: "bravo", section: "qa1 bravo block", sectionID: bravoBlock.id, sortOrder: 0)]
        )
        let alpha = workout(
            id: "alpha", sections: [alphaBlock],
            exercises: [exercise(id: "goblet", workoutID: "alpha", section: "qa1 alpha block", sectionID: alphaBlock.id, sortOrder: 0)]
        )

        let launch = try XCTUnwrap(WorkoutSessionLaunch.combined(
            [bravo, alpha], scheduledWorkoutIDsByWorkoutID: ["bravo": "scheduled-bravo"]
        ))

        XCTAssertTrue(launch.isCombined)
        XCTAssertEqual(launch.mode, "youLead")
        XCTAssertEqual(launch.workout.id, "bravo")
        XCTAssertEqual(launch.sections.map(\.name), ["QA1 Bravo Block", "QA1 Alpha Block"])
        XCTAssertEqual(launch.exercises.map(\.id), ["bench", "goblet"])
        XCTAssertEqual(launch.exercises.map(\.workoutId), ["bravo", "alpha"])
        XCTAssertEqual(launch.scheduledWorkoutIDsByWorkoutID, ["bravo": "scheduled-bravo"])
    }

    func testCombinedLaunchNeedsAtLeastTwoWorkouts() {
        XCTAssertNil(WorkoutSessionLaunch.combined([workout(id: "solo", sections: [], exercises: [])]))
        XCTAssertNil(WorkoutSessionLaunch.combined([]))
    }

    func testSingleLaunchUsesTheWorkoutAsLoaded() {
        let detail = workout(
            id: "solo",
            sections: sections(prefix: "solo"),
            exercises: [exercise(id: "main", workoutID: "solo", section: "main", sectionID: "solo-main", sortOrder: 7)]
        )

        let launch = WorkoutSessionLaunch.single(detail, mode: "appLeads")

        XCTAssertFalse(launch.isCombined)
        XCTAssertEqual(launch.mode, "appLeads")
        XCTAssertEqual(launch.workout.id, "solo")
        XCTAssertEqual(launch.sections.map(\.id), detail.sections.map(\.id))
        XCTAssertEqual(launch.exercises.map(\.sortOrder), [7])
        XCTAssertTrue(launch.scheduledWorkoutIDsByWorkoutID.isEmpty)
    }

    func testEachLaunchHasItsOwnIdentity() {
        let detail = workout(id: "solo", sections: [], exercises: [])
        XCTAssertNotEqual(
            WorkoutSessionLaunch.single(detail, mode: "youLead").id,
            WorkoutSessionLaunch.single(detail, mode: "youLead").id
        )
    }

    private func sections(prefix: String) -> [WorkoutSection] {
        [
            WorkoutSection(id: "\(prefix)-warmup", name: "Warmup", sortOrder: 0),
            WorkoutSection(id: "\(prefix)-main", name: "Main", sortOrder: 1),
            WorkoutSection(id: "\(prefix)-cooldown", name: "Cooldown", sortOrder: 2),
        ]
    }

    private func workout(id: String, sections: [WorkoutSection], exercises: [WorkoutExercise]) -> WorkoutDetail {
        WorkoutDetail(
            id: id, name: id, workoutType: "personalized", defaultSessionMode: "youLead",
            defaultRestDuration: 60, editPermission: "full", notes: nil, sportId: nil,
            sportName: nil, setupDuration: 0, exerciseCount: exercises.count,
            rootId: id, version: 1, createdBy: nil, sections: sections, exercises: exercises, supersets: []
        )
    }

    private func exercise(
        id: String,
        workoutID: String,
        section: String,
        sectionID: String?,
        sortOrder: Int,
        supersetID: String? = nil
    ) -> WorkoutExercise {
        WorkoutExercise(
            id: id, workoutId: workoutID, movementId: nil, movementName: id,
            exerciseName: id, exerciseType: "set", section: section, sectionId: sectionID,
            sortOrder: sortOrder, suggestedSets: nil, suggestedReps: nil,
            resistanceType: nil, weightType: nil, laterality: .bilateral,
            suggestedDuration: nil, suggestedDistance: nil, distanceUnit: nil,
            restDuration: nil, interSideRestSec: nil, notes: nil, supersetId: supersetID,
            movementNotes: nil, videoURL: nil, hasPhoto: false, movementInstructions: nil,
            exerciseCatalogId: nil, sets: nil, alternatives: nil, interval: nil, cardio: nil
        )
    }
}
