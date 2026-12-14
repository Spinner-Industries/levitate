import XCTest
@testable import Levitate

@MainActor
final class StarterProgramTests: XCTestCase {

    // MARK: - Focus matching

    func testMatchesFocusInNameGoalOrDescription() {
        XCTAssertTrue(StarterPrograms.matches(Self.progression(name: "Beginner Strength"), focus: .strength))
        XCTAssertTrue(StarterPrograms.matches(Self.progression(name: "Block A", goal: "Build muscle"), focus: .hypertrophy))
        XCTAssertTrue(StarterPrograms.matches(Self.progression(name: "Block B", description: "Athletic power for field sports"), focus: .sport))
        XCTAssertTrue(StarterPrograms.matches(Self.progression(name: "Everyday Fitness"), focus: .general))
    }

    func testMatchingIgnoresCase() {
        XCTAssertTrue(StarterPrograms.matches(Self.progression(name: "HYPERTROPHY 101"), focus: .hypertrophy))
    }

    func testDoesNotMatchAnotherFocus() {
        XCTAssertFalse(StarterPrograms.matches(Self.progression(name: "Beginner Strength"), focus: .hypertrophy))
        XCTAssertFalse(StarterPrograms.matches(Self.progression(name: "Mobility Flow"), focus: .sport))
    }

    // MARK: - Choices

    func testFiltersProgressionsByFocus() {
        let strength = Self.progression(id: "s", name: "Starter Strength")
        let muscle = Self.progression(id: "m", name: "Muscle Builder")

        let choices = StarterPrograms.choices(progressions: [strength, muscle], workouts: [Self.workout()], focus: .strength)

        XCTAssertEqual(choices, .progressions([strength]))
    }

    func testNoFocusShowsEveryProgression() {
        let all = [Self.progression(id: "s", name: "Starter Strength"), Self.progression(id: "m", name: "Mobility")]
        XCTAssertEqual(StarterPrograms.choices(progressions: all, workouts: [], focus: nil), .progressions(all))
    }

    func testFallsBackToWorkoutsWhenNoProgressionMatches() {
        let workout = Self.workout()
        let choices = StarterPrograms.choices(
            progressions: [Self.progression(name: "Starter Strength")], workouts: [workout], focus: .sport
        )
        XCTAssertEqual(choices, .workouts([workout]))
    }

    func testFallsBackToWorkoutsWhenThereAreNoProgressions() {
        let workout = Self.workout()
        XCTAssertEqual(StarterPrograms.choices(progressions: [], workouts: [workout], focus: nil), .workouts([workout]))
    }

    func testNothingToChooseIsEmpty() {
        XCTAssertTrue(StarterPrograms.choices(progressions: [], workouts: [], focus: .general).isEmpty)
        XCTAssertFalse(StarterPrograms.choices(progressions: [], workouts: [Self.workout()], focus: nil).isEmpty)
    }

    // MARK: - Loading

    func testLoadSkipsWorkoutsWhenAProgressionMatches() async {
        let model = StarterProgramModel()
        var fetchedWorkouts = false
        let strength = Self.progression(name: "Starter Strength")

        await model.load(focus: .strength, fetchProgressions: { [strength] }, fetchWorkouts: {
            fetchedWorkouts = true
            return []
        })

        XCTAssertEqual(model.state.value, .progressions([strength]))
        XCTAssertFalse(fetchedWorkouts)
    }

    func testLoadFetchesWorkoutsForTheFallback() async {
        let model = StarterProgramModel()
        let workout = Self.workout()

        await model.load(focus: .sport, fetchProgressions: { [Self.progression(name: "Starter Strength")] },
                         fetchWorkouts: { [workout] })

        XCTAssertEqual(model.state.value, .workouts([workout]))
    }

    func testLoadWithNothingIsEmpty() async {
        let model = StarterProgramModel()
        await model.load(focus: nil, fetchProgressions: { [] }, fetchWorkouts: { [] })
        guard case .empty = model.state else { return XCTFail("expected empty") }
    }

    func testLoadFailureIsFailed() async {
        let model = StarterProgramModel()
        await model.load(focus: nil, fetchProgressions: { throw URLError(.cannotConnectToHost) }, fetchWorkouts: { [] })
        guard case .failed = model.state else { return XCTFail("expected failed") }
    }

    // MARK: - Week one

    func testWeekOneSpacesWorkoutsTwoDaysApartFromTheStart() throws {
        let progression = Self.progression(structure: """
        {"week1":[{"workoutRootId":"a","version":1,"name":"Day A"},{"workoutRootId":"b","version":2,"name":"Day B"}],
         "week2":[{"workoutRootId":"c","version":1,"name":"Day C"}]}
        """)
        var calendar = Calendar(identifier: .gregorian)
        calendar.timeZone = TimeZone(identifier: "UTC")!
        let start = try XCTUnwrap(calendar.date(from: DateComponents(year: 2026, month: 11, day: 2, hour: 15)))

        let assignments = StarterPrograms.weekOneAssignments(for: progression, startingOn: start, calendar: calendar)

        XCTAssertEqual(assignments, [
            ScheduleAssignment(workoutRootId: "a", version: 1, dayInWeek: 1, date: "2026-11-02"),
            ScheduleAssignment(workoutRootId: "b", version: 2, dayInWeek: 2, date: "2026-11-04"),
        ])
    }

    func testWeekOneOfAnEmptyStructureIsEmpty() {
        XCTAssertEqual(StarterPrograms.weekOneAssignments(for: Self.progression(), startingOn: Date()), [])
    }

    // MARK: - Fixtures

    static func progression(
        id: String = "p1",
        name: String = "Program",
        description: String? = nil,
        goal: String? = nil,
        structure: String = "{}"
    ) -> Progression {
        Progression(
            id: id, rootId: id, version: 1, name: name, description: description, goal: goal,
            category: "full body", difficulty: "beginner", totalWeeks: 4, workoutsPerWeek: 2,
            source: "marketplace", structure: structure, icon: nil, isMarketplace: true,
            createdAt: "2026-01-01T00:00:00Z", updatedAt: "2026-01-01T00:00:00Z"
        )
    }

    static func workout(id: String = "w1", name: String = "Sprint Session") -> Workout {
        let json = """
        {"id":"\(id)","name":"\(name)","workout_type":"professional","default_session_mode":"youLead",
         "default_rest_duration":90,"setup_duration":0,"edit_permission":"full","exercise_count":4,
         "root_id":"\(id)","version":1,"created_at":"2026-01-01T00:00:00Z","updated_at":"2026-01-01T00:00:00Z"}
        """
        return try! JSONDecoder().decode(Workout.self, from: Data(json.utf8))
    }
}
