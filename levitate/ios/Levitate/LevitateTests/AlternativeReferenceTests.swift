import XCTest
@testable import Levitate

/// #154: while an alternative is picked, the card shows nothing of the
/// original's — no instructions, movement notes, video or figure — searches
/// YouTube for the alternative, and shows the alternative's own notes.
@MainActor
final class AlternativeReferenceTests: XCTestCase {
    private let squat = Pose.uiTestBackSquat

    func testTheOriginalShowsItsOwnReference() throws {
        let reference = ExerciseReference(exercise: try benchPress(), selectedAlternative: nil)
        XCTAssertEqual(reference.videoURL, URL(string: "https://example.com/bench.mp4"))
        XCTAssertEqual(reference.instructions, ["Feet flat", "Lower to the chest"])
        XCTAssertEqual(reference.movementNotes, "Keep the shoulder blades pinned.")
        XCTAssertEqual(reference.pose, squat)
        XCTAssertNil(reference.alternativeNotes)
    }

    func testAnAlternativeShowsNothingOfTheOriginals() throws {
        let reference = ExerciseReference(exercise: try benchPress(), selectedAlternative: "Incline Bench Press")
        XCTAssertNil(reference.videoURL)
        XCTAssertEqual(reference.instructions, [])
        XCTAssertNil(reference.movementNotes)
        XCTAssertNil(reference.pose)
    }

    func testAnAlternativeSearchesYouTubeForItsName() throws {
        let reference = ExerciseReference(exercise: try benchPress(), selectedAlternative: "Incline Bench Press")
        XCTAssertEqual(searchQuery(reference), "Incline Bench Press")
    }

    func testAnAlternativeShowsItsOwnNotes() throws {
        let exercise = try benchPress()
        XCTAssertEqual(ExerciseReference(exercise: exercise, selectedAlternative: "Incline Bench Press").alternativeNotes,
                       "Bench at 30°")
        XCTAssertNil(ExerciseReference(exercise: exercise, selectedAlternative: "Floor Press").alternativeNotes,
                     "blank notes are no notes")
    }

    func testSwitchingBackBringsTheOriginalsReferenceBack() throws {
        let exercise = try benchPress()
        let original = ExerciseReference(exercise: exercise, selectedAlternative: nil)
        XCTAssertNotEqual(ExerciseReference(exercise: exercise, selectedAlternative: "Incline Bench Press"), original)
        XCTAssertEqual(ExerciseReference(exercise: exercise, selectedAlternative: nil), original)
        XCTAssertEqual(searchQuery(original), "Bench Press (Barbell)")
    }

    // #187: the card's play button and menu item open the video, else a
    // YouTube search; an alternative only ever searches.
    func testTheWatchLinkOpensTheCuratedVideo() throws {
        let link = ExerciseReference(exercise: try benchPress(), selectedAlternative: nil).watchLink
        XCTAssertEqual(link?.title, "Watch Video")
        XCTAssertEqual(link?.url, URL(string: "https://example.com/bench.mp4"))
        XCTAssertTrue(link?.isVideo ?? false)
    }

    func testTheWatchLinkSearchesYouTubeWithoutAVideo() throws {
        let link = ExerciseReference(exercise: try benchPress(videoURL: nil), selectedAlternative: nil).watchLink
        XCTAssertEqual(link?.title, "Search on YouTube")
        XCTAssertEqual(link.map { searchQuery($0.url) }, "Bench Press (Barbell)")
        XCTAssertFalse(link?.isVideo ?? true)
    }

    func testABlankVideoURLIsNoVideo() throws {
        let link = ExerciseReference(exercise: try benchPress(videoURL: ""), selectedAlternative: nil).watchLink
        XCTAssertEqual(link?.title, "Search on YouTube")
    }

    func testAnAlternativesWatchLinkSearchesForIt() throws {
        let link = ExerciseReference(exercise: try benchPress(), selectedAlternative: "Incline Bench Press").watchLink
        XCTAssertEqual(link?.title, "Search on YouTube")
        XCTAssertEqual(link.map { searchQuery($0.url) }, "Incline Bench Press")
    }

    // MARK: - Fixtures

    private func searchQuery(_ reference: ExerciseReference) -> String? {
        reference.youtubeSearchURL.flatMap(searchQuery)
    }

    private func searchQuery(_ url: URL) -> String? {
        URLComponents(url: url, resolvingAgainstBaseURL: false)?
            .queryItems?.first { $0.name == "search_query" }?.value
    }

    private func benchPress(videoURL: String? = "https://example.com/bench.mp4") throws -> WorkoutExercise {
        let video = videoURL.map { #""\#($0)""# } ?? "null"
        let pose = String(decoding: try JSONEncoder().encode(squat), as: UTF8.self)
        return try JSONDecoder().decode(WorkoutExercise.self, from: Data(#"""
        {"id": "we-1", "workout_id": "w-1", "movement_id": "push", "movement_name": "Bench Press",
         "exercise_name": "Bench Press", "exercise_type": "set", "section": "main", "section_id": null,
         "sort_order": 0, "is_bilateral": true, "has_photo": false,
         "resistance_type": "weight", "weight_type": "barbell",
         "movement_notes": "Keep the shoulder blades pinned.",
         "video_url": \#(video),
         "movement_instructions": ["Feet flat", "Lower to the chest"],
         "pose": \#(pose),
         "alternatives": [
           {"workout_exercise_id": "we-1", "movement_id": "incline", "movement_name": "Incline Bench Press",
            "sort_order": 0, "notes": "Bench at 30°"},
           {"workout_exercise_id": "we-1", "movement_id": "floor", "movement_name": "Floor Press",
            "sort_order": 1, "notes": "  "}
         ]}
        """#.utf8))
    }
}
