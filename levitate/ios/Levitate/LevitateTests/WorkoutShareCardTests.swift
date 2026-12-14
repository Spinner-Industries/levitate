import XCTest
import SwiftUI
@testable import Levitate

/// The finish screen's shareable card (#2357).
@MainActor
final class WorkoutShareCardTests: XCTestCase {
    private func card(records: [String] = ["Bench Press"], intensities: [String: Double] = ["Chest": 1]) -> WorkoutShareCard {
        WorkoutShareCard(
            firstName: "Sam",
            workoutName: "Push Day",
            date: Date(timeIntervalSince1970: 1_790_000_000),
            durationSeconds: 3125,
            volumeLabel: "12,340 lb",
            records: records,
            intensities: intensities,
            gender: .male
        )
    }

    func testRendersAtTheCardSizeInLightAndDark() throws {
        for scheme in [ColorScheme.light, .dark] {
            let image = try XCTUnwrap(WorkoutShareCard.render(card(), colorScheme: scheme))
            XCTAssertEqual(image.size, CGSize(width: 1080, height: 1350), "\(scheme)")
            XCTAssertEqual(image.scale, 1)
        }
    }

    func testRendersAtTheCardSizeWithNothingOptional() throws {
        let bare = WorkoutShareCard(firstName: nil, workoutName: "Free Form", date: Date(), durationSeconds: 60,
                                    volumeLabel: nil, records: [], intensities: [:], gender: .female)
        let image = try XCTUnwrap(WorkoutShareCard.render(bare, colorScheme: .light))
        XCTAssertEqual(image.size, WorkoutShareCard.size)
    }

    func testOwnerLineUsesOnlyTheFirstName() {
        XCTAssertEqual(WorkoutShareCard.firstName(from: "Sam Rivera-Lopez"), "Sam")
        XCTAssertEqual(WorkoutShareCard.firstName(from: "  Sam  "), "Sam")
        XCTAssertNil(WorkoutShareCard.firstName(from: ""))
        XCTAssertNil(WorkoutShareCard.firstName(from: nil))
    }

    func testRecordsLineNamesUpToThreeExercises() {
        XCTAssertNil(WorkoutShareCard.recordsText([]))
        XCTAssertEqual(WorkoutShareCard.recordsText(["Bench Press"]), "Bench Press")
        XCTAssertEqual(WorkoutShareCard.recordsText(["Squat", "Bench Press", "Row", "Curl", "Dip"]),
                       "Squat, Bench Press, Row +2 more")
    }

    func testRecordsTitleCounts() {
        XCTAssertEqual(WorkoutShareCard.recordsTitle(1), "1 personal record")
        XCTAssertEqual(WorkoutShareCard.recordsTitle(4), "4 personal records")
    }
}
