import XCTest
@testable import Levitate

final class GroupSetupTests: XCTestCase {
    private let members = ["a", "b"].map { id in
        WorkoutExercise(
            id: id, workoutId: "w", movementId: nil, movementName: id, exerciseName: id,
            exerciseType: "set", section: "main", sectionId: nil, sortOrder: 0,
            suggestedSets: 3, suggestedReps: 8, resistanceType: nil, weightType: nil,
            laterality: Laterality(isBilateral: true), suggestedDuration: nil, suggestedDistance: nil,
            distanceUnit: nil, restDuration: nil, interSideRestSec: nil, notes: nil, supersetId: "ss",
            movementNotes: nil, videoURL: nil, hasPhoto: false, movementInstructions: nil,
            exerciseCatalogId: nil, sets: nil, alternatives: nil, interval: nil, cardio: nil
        )
    }

    private func group(setup: Int, kind: SupersetGroupKind = .superset) -> Superset {
        Superset(id: "ss", workoutId: "w", name: "", section: "main", sectionId: nil, sortOrder: 0,
                 rounds: 3, groupKind: kind, isOptional: false, restBetweenExercisesSec: 15,
                 restAfterRoundSec: 90, setupSec: setup)
    }

    private func owed(_ group: Superset, logged: [String: Int] = [:], started: Set<String> = [],
                      isSkipped: Bool = false, adjustments: SessionRestAdjustments = SessionRestAdjustments()) -> Int? {
        GroupSetup.owedSeconds(for: group, members: members, loggedCounts: logged, started: started,
                               isSkipped: isSkipped, adjustments: adjustments)
    }

    func testSetupIsOwedOnFirstEntry() {
        XCTAssertEqual(owed(group(setup: 20)), 20)
    }

    func testSetupIsNotOwedOnceItHasRun() {
        XCTAssertNil(owed(group(setup: 20), started: [GroupSetup.restID(for: "ss")]),
                     "leaving the group and coming back, or a later round, runs no second countdown")
    }

    func testSetupIsNotOwedAtZero() {
        XCTAssertNil(owed(group(setup: 0)))
    }

    func testSetupIsNotOwedForASkippedGroup() {
        XCTAssertNil(owed(group(setup: 20), isSkipped: true))
    }

    func testSetupIsNotOwedOnceASetInTheGroupIsLogged() {
        XCTAssertNil(owed(group(setup: 20), logged: ["b": 1]))
        XCTAssertEqual(owed(group(setup: 20), logged: ["other": 2]), 20, "sets outside the group don't count")
    }

    func testAChooseOneGroupOwesItsSetupToo() {
        XCTAssertEqual(owed(group(setup: 30, kind: .choice)), 30)
    }

    func testTheSessionRestEditorChangesTheSetup() {
        var adjustments = SessionRestAdjustments()
        adjustments.set(GroupSetup.restID(for: "ss"), to: 45)
        XCTAssertEqual(owed(group(setup: 20), adjustments: adjustments), 45)
        adjustments.set(GroupSetup.restID(for: "ss"), to: 0)
        XCTAssertNil(owed(group(setup: 20), adjustments: adjustments), "edited to 0, there is nothing to count down")
    }

    func testTheSetupRestIsItsOwnPane() {
        XCTAssertEqual(GroupSetup.restID(for: "ss"), "setup-ss")
        XCTAssertTrue(GroupSetup.isSetupRest("setup-ss"))
        XCTAssertFalse(GroupSetup.isSetupRest("afterround-ss"))
        XCTAssertFalse(GroupSetup.isSetupRest(nil))
        XCTAssertEqual(SessionRest.groupRestIDs(editing: "setup-ss", exercises: members), ["setup-ss"],
                       "editing the setup changes only the setup")
    }

    func testTheSetupWaitsOnStartWhenTheGroupIsFirstAtSessionOpen() {
        XCTAssertFalse(GroupSetup.startsOnItsOwn(previousRowID: nil),
                       "the list session's first row appears from nothing at open, behind the check-in")
        XCTAssertTrue(GroupSetup.startsOnItsOwn(previousRowID: "card-plank"),
                      "finishing the row before the group counts its setup down")
    }

    // MARK: - Decoding

    func testSupersetDecodesItsSetupTime() throws {
        let superset = try JSONDecoder().decode(Superset.self, from: Data(Self.json(extra: #","setup_sec":60"#).utf8))
        XCTAssertEqual(superset.setupSec, 60)
    }

    func testSupersetWithoutSetupTimeDecodesAsZero() throws {
        let superset = try JSONDecoder().decode(Superset.self, from: Data(Self.json(extra: "").utf8))
        XCTAssertEqual(superset.setupSec, 0)
    }

    func testSupersetSetupTimeSurvivesADraftRoundTrip() throws {
        let data = try JSONEncoder().encode(group(setup: 25))
        XCTAssertEqual(try JSONDecoder().decode(Superset.self, from: data).setupSec, 25)
    }

    func testSetupTimeLimitsMatchTheAPI() {
        XCTAssertTrue(Superset.isValidSetupSec(0))
        XCTAssertTrue(Superset.isValidSetupSec(600))
        XCTAssertFalse(Superset.isValidSetupSec(-1))
        XCTAssertFalse(Superset.isValidSetupSec(601))
        XCTAssertFalse(Superset.isValidSetupSec(nil))
    }

    private static func json(extra: String) -> String {
        #"{"id":"ss","workout_id":"w","name":"","section":"main","section_id":null,"sort_order":0,"rounds":3,"group_kind":"superset","is_optional":false,"rest_between_exercises_sec":15,"rest_after_round_sec":90"#
            + extra + "}"
    }
}
