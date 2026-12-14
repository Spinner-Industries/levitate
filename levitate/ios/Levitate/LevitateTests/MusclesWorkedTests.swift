import XCTest
@testable import Levitate

@MainActor
final class MusclesWorkedTests: XCTestCase {
    private func movement(id: String, links: [(name: String, primary: Bool, region: String)]) throws -> Movement {
        let linkJSON = links.map {
            #"{"name": "\#($0.name)", "is_primary": \#($0.primary), "body_region": "\#($0.region)"}"#
        }.joined(separator: ",")
        return try JSONDecoder().decode(Movement.self, from: Data(#"""
        {"id": "\#(id)", "name": "\#(id)", "category": "Legs", "muscle_targeted": [], "muscle_links": [\#(linkJSON)],
         "icon": "figure.strengthtraining.traditional", "is_custom": false, "catalog_status": "approved",
         "created_at": "2026-10-16T00:00:00Z", "has_photo": false}
        """#.utf8))
    }

    private func movements() throws -> [Movement] {
        [try movement(id: "squat", links: [("Rectus Femoris", true, "quadriceps"), ("Vastus Lateralis", true, "outerQuad"),
                                            ("Gluteus Maximus", false, "gluteal")]),
         try movement(id: "row", links: [("Latissimus Dorsi", true, "upperBack"), ("Rhomboid Major", true, "rhomboids"),
                                          ("Biceps Brachii", false, "biceps")]),
         try movement(id: "hinge", links: [("Biceps Femoris", true, "hamstring"), ("Semitendinosus", true, "hamstring"),
                                            ("Gluteus Maximus", true, "gluteal")])]
    }

    func testPrimaryScoresOnePerSetAndSecondaryHalf() throws {
        let scores = MusclesWorked.scores([.init(movementId: "squat", sets: 3)], movements: try movements())
        XCTAssertEqual(scores, ["quadriceps": 3, "outerQuad": 3, "gluteal": 1.5])
    }

    func testARegionSharedByMusclesScoresOncePerSet() throws {
        // Two hamstrings on one movement are one region, not double the work.
        let scores = MusclesWorked.scores([.init(movementId: "hinge", sets: 2)], movements: try movements())
        XCTAssertEqual(scores, ["hamstring": 2, "gluteal": 2])
    }

    func testScoresSumAcrossExercises() throws {
        let scores = MusclesWorked.scores([.init(movementId: "squat", sets: 3), .init(movementId: "hinge", sets: 2),
                                           .init(movementId: "row", sets: 4)], movements: try movements())
        XCTAssertEqual(scores["gluteal"], 3.5)   // 1.5 secondary from the squat + 2 primary from the hinge
        XCTAssertEqual(scores["upperBack"], 4)
        XCTAssertEqual(scores["biceps"], 2)
    }

    func testExercisesWithoutAMovementAreIgnored() throws {
        let scores = MusclesWorked.scores([.init(movementId: nil, sets: 5), .init(movementId: "deleted", sets: 5),
                                           .init(movementId: "row", sets: 1)], movements: try movements())
        XCTAssertEqual(scores, ["upperBack": 1, "rhomboids": 1, "biceps": 0.5])
        XCTAssertEqual(MusclesWorked.intensities([.init(movementId: nil, sets: 5)], movements: try movements()), [:])
    }

    func testNormalizesToTheHighestScore() {
        let normalized = MusclesWorked.normalized(["quadriceps": 4, "gluteal": 2, "biceps": 1])
        XCTAssertEqual(normalized, ["quadriceps": 1, "gluteal": 0.5, "biceps": 0.25])
        XCTAssertEqual(MusclesWorked.normalized([:]), [:])
        XCTAssertEqual(MusclesWorked.normalized(["quadriceps": 0]), [:])
    }

    func testWorkCountsEachLoggedSetForItsMovement() throws {
        let slot = try JSONDecoder().decode(WorkoutExercise.self, from: Data(#"""
        {"id": "slot-1", "workout_id": "w", "movement_id": null, "movement_name": "Any Legs", "exercise_name": "Any Legs",
         "exercise_type": "set", "section": "main", "section_id": null, "sort_order": 0, "is_bilateral": true,
         "has_photo": false, "slot_kind": "body_area",
         "options": [{"exercise_id": "back-squat", "name": "Back Squat", "equipment_type": "barbell", "is_bilateral": true,
                      "is_custom": false, "movement_id": "squat"},
                     {"exercise_id": "rdl", "name": "Romanian Deadlift", "equipment_type": "barbell", "is_bilateral": true,
                      "is_custom": false, "movement_id": "hinge"}]}
        """#.utf8))
        let sets = [loggedSet(chosen: "back-squat"), loggedSet(chosen: "rdl"), loggedSet(chosen: "back-squat"), loggedSet(chosen: nil)]
        XCTAssertEqual(MusclesWorked.work(for: slot, sets: sets), [
            .init(movementId: "squat", sets: 2), .init(movementId: "hinge", sets: 1), .init(movementId: nil, sets: 1),
        ])
        XCTAssertEqual(MusclesWorked.work(for: slot, sets: []), [])
    }

    func testIntensityViewSkipsUnknownAndZeroRegions() {
        XCTAssertTrue(MuscleMapView(intensities: [:]).isHidden)
        XCTAssertTrue(MuscleMapView(intensities: ["wings": 1, "biceps": 0]).isHidden)
        XCTAssertFalse(MuscleMapView(intensities: ["biceps": 0.1]).isHidden)
    }

    func testIntensityShadesStartAboveTheBodyAndTopOutAtTheAccent() {
        let shares = MuscleMapView.intensityShares(["quadriceps": 1, "biceps": 0.01])
        XCTAssertEqual(shares.values.max(), 1)
        XCTAssertEqual(try XCTUnwrap(shares.values.min()), 0.2, accuracy: 0.01)
    }

    private func loggedSet(chosen: String?) -> LoggedSet {
        LoggedSet(reps: 5, weight: 100, weightUnit: "lb", durationSeconds: nil, distance: nil, distanceUnit: nil,
                  bandBrand: "", bandColor: "", rir: nil, weightRight: nil, repsRight: nil, durationRight: nil,
                  distanceRight: nil, chosenExerciseID: chosen)
    }
}
