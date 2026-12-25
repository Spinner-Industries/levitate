import XCTest
import AuthKit
@testable import Levitate

/// An exercise whose sides were changed in one session starts that way in the
/// next, in any workout.
@MainActor
final class ExerciseSidesStoreTests: XCTestCase {
    private let fileURL = FileManager.default.temporaryDirectory
        .appendingPathComponent("exercise-sides-\(UUID().uuidString)")
        .appendingPathComponent("exercise-sides.json")
    private lazy var api = FakeAPI()

    /// The account's saved choices, and whether it can be reached.
    @MainActor
    private final class FakeAPI {
        var list: [ExerciseSides] = []
        var sent: [ExerciseSides] = []
        var failure: Error?
        /// Runs while a fetch is on its way back.
        var duringFetch: (() -> Void)?

        func fetch() throws -> [ExerciseSides] {
            if let failure { throw failure }
            let answer = list
            duringFetch?()
            return answer
        }

        func send(_ sides: ExerciseSides) throws {
            if let failure { throw failure }
            sent.append(sides)
            list.removeAll { $0.key == sides.key }
            list.append(sides)
        }
    }

    override func tearDown() {
        try? FileManager.default.removeItem(at: fileURL.deletingLastPathComponent())
        super.tearDown()
    }

    private func makeStore() -> ExerciseSidesStore {
        let api = api
        return ExerciseSidesStore(fileURL: fileURL,
                                  fetch: { try await api.fetch() },
                                  send: { try await api.send($0) })
    }

    private func exercise(_ name: String = "Bicep Curl", workout: String = "w-1", weightType: String = "dumbbell",
                          laterality: Laterality = .bilateral) throws -> WorkoutExercise {
        try JSONDecoder().decode(WorkoutExercise.self, from: Data("""
        {"id": "we-\(workout)", "workout_id": "\(workout)", "movement_name": "Curl", "exercise_name": "\(name)",
         "exercise_type": "set", "section": "main", "sort_order": 0, "is_bilateral": \(laterality.isBilateral),
         "laterality": "\(laterality.rawValue)", "has_photo": false,
         "resistance_type": "weight", "weight_type": "\(weightType)"}
        """.utf8))
    }

    func testAnExerciseWithNoChoiceKeepsTheWorkoutsSides() throws {
        XCTAssertEqual(makeStore().applied(to: try exercise(laterality: .unilateral)).laterality, .unilateral)
    }

    func testAChoiceIsUsedInTheNextSessionOfAnyWorkout() throws {
        makeStore().choose(.unilateral, for: try exercise())

        let nextLaunch = makeStore()
        XCTAssertEqual(nextLaunch.applied(to: try exercise()).laterality, .unilateral)
        XCTAssertEqual(nextLaunch.applied(to: try exercise("bicep curl", workout: "w-2")).laterality, .unilateral)
    }

    func testChangingItAgainReplacesTheChoice() throws {
        let store = makeStore()
        store.choose(.unilateral, for: try exercise())
        store.choose(.bilateral, for: try exercise(laterality: .unilateral))
        XCTAssertEqual(store.applied(to: try exercise(laterality: .unilateral)).laterality, .bilateral)
    }

    func testAnotherImplementOrExerciseIsUnchanged() throws {
        let store = makeStore()
        store.choose(.unilateral, for: try exercise())
        XCTAssertEqual(store.applied(to: try exercise(weightType: "barbell")).laterality, .bilateral)
        XCTAssertEqual(store.applied(to: try exercise("Hammer Curl")).laterality, .bilateral)
    }

    func testASideTheWorkoutPinsIsKept() throws {
        let store = makeStore()
        store.choose(.unilateral, for: try exercise())
        XCTAssertEqual(store.applied(to: try exercise(laterality: .left)).laterality, .left)
        XCTAssertEqual(store.applied(to: try exercise(laterality: .right)).laterality, .right)
    }

    func testAPlanEditReplacesAChoiceButMakesNone() throws {
        let store = makeStore()
        store.planEdited(to: .unilateral, for: try exercise())
        XCTAssertEqual(store.applied(to: try exercise()).laterality, .bilateral, "no choice to replace")

        store.choose(.unilateral, for: try exercise())
        store.planEdited(to: .left, for: try exercise())
        XCTAssertEqual(store.applied(to: try exercise()).laterality, .unilateral, "a pinned side is one workout's")
        store.planEdited(to: .bilateral, for: try exercise())
        XCTAssertEqual(store.applied(to: try exercise(laterality: .unilateral)).laterality, .bilateral)
    }

    func testAChoiceMadeOfflineIsSentLaterAndSurvivesARefresh() async throws {
        api.failure = URLError(.notConnectedToInternet)
        let store = makeStore()
        store.choose(.unilateral, for: try exercise())
        await store.sendUnsent()
        XCTAssertTrue(api.sent.isEmpty)

        api.failure = nil
        let nextLaunch = makeStore()
        await nextLaunch.refresh()
        XCTAssertEqual(api.list.map(\.laterality), [.unilateral])
        XCTAssertEqual(nextLaunch.applied(to: try exercise()).laterality, .unilateral)
    }

    func testAChoiceTheAPIRefusesIsNotSentAgain() async throws {
        api.failure = APIError.httpError(400, "")
        let store = makeStore()
        store.choose(.unilateral, for: try exercise())
        await store.sendUnsent()

        api.failure = nil
        await makeStore().sendUnsent()
        XCTAssertTrue(api.sent.isEmpty)
    }

    func testRefreshTakesTheAccountsChoices() async throws {
        api.list = [ExerciseSides(exerciseName: "Bicep Curl", resistanceType: "weight", weightType: "dumbbell",
                                  laterality: .right)]
        let store = makeStore()
        await store.refresh()
        XCTAssertEqual(store.applied(to: try exercise()).laterality, .right)
    }

    func testAChoiceMadeDuringARefreshWins() async throws {
        let curl = try exercise()
        api.list = [ExerciseSides(exercise: curl, laterality: .bilateral)]
        let store = makeStore()
        api.duringFetch = { store.choose(.unilateral, for: curl) }
        await store.refresh()
        XCTAssertEqual(store.applied(to: curl).laterality, .unilateral)
    }

    func testRemoveAllForgetsTheAccount() throws {
        let store = makeStore()
        store.choose(.unilateral, for: try exercise())
        store.removeAll()
        XCTAssertEqual(store.applied(to: try exercise()).laterality, .bilateral)
        XCTAssertEqual(makeStore().applied(to: try exercise()).laterality, .bilateral, "nothing left on disk")
    }

    func testTheAPIsJSON() throws {
        let decoded = try JSONDecoder().decode(ExerciseSides.self, from: Data(#"""
        {"exercise_name": "plank", "resistance_type": "", "weight_type": "", "laterality": "left",
         "updated_at": "2026-12-24T00:00:00Z"}
        """#.utf8))
        XCTAssertEqual(decoded, ExerciseSides(exerciseName: " Plank ", resistanceType: nil, weightType: nil, laterality: .left))
    }
}
