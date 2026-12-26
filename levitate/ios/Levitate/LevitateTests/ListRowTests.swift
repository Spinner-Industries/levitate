import XCTest
import SwiftUI
@testable import Levitate

/// The one list row: its layout, its picture and its line of secondary text.
@MainActor
final class ListRowTests: XCTestCase {
    private func exercise(type: String = "set", weightType: String? = "barbell") throws -> Exercise {
        let weight = weightType.map { #""weight_type": "\#($0)","# } ?? ""
        return try JSONDecoder().decode(Exercise.self, from: Data(#"""
        {"id": "ex-rdl", "name": "Romanian Deadlift", "movement_id": "movement-hinge", "movement_name": "Hip Hinge",
         "exercise_type": "\#(type)", "suggested_sets": 3, "suggested_reps": 10, "aliases": ["RDL"], \#(weight)
         "resistance_type": "weight", "is_bilateral": true, "is_custom": false, "catalog_status": "approved",
         "created_at": "2026-11-25T00:00:00Z"}
        """#.utf8))
    }

    private func workout(exerciseCount: Int, sportName: String?) -> Workout {
        Workout(id: "w", name: "Push Day", workoutType: "personalized", defaultSessionMode: "youLead",
                defaultRestDuration: 60, setupDuration: 0, editPermission: "full", notes: nil, sportId: nil,
                sportName: sportName, exerciseCount: exerciseCount, rootId: "w", version: 1, createdAt: "", updatedAt: "")
    }

    private func progression() -> Progression {
        Progression(id: "p", rootId: "p", version: 1, name: "Starter Strength", description: nil, goal: nil,
                    category: "full body", difficulty: "Beginner", totalWeeks: 8, workoutsPerWeek: 3, source: "",
                    structure: "{}", icon: nil, isMarketplace: true, createdAt: "", updatedAt: "")
    }

    /// The picture and badges sit beside the title up to the largest standard
    /// size, and take lines of their own at accessibility sizes.
    func testRowStacksOnlyAtAccessibilitySizes() {
        for size in [DynamicTypeSize.xSmall, .large, .xxxLarge] {
            XCTAssertFalse(ListRowLayout.stacks(at: size), "\(size)")
        }
        for size in [DynamicTypeSize.accessibility1, .accessibility3, .accessibility5] {
            XCTAssertTrue(ListRowLayout.stacks(at: size), "\(size)")
        }
    }

    func testSecondaryTextJoinsOnlyThePartsThereAre() {
        XCTAssertEqual(ListRowLayout.secondary(["You Lead", nil, "", "3 exercises"]), "You Lead · 3 exercises")
        XCTAssertEqual(ListRowLayout.secondary([nil, ""]), "")
    }

    func testWorkoutDetail() {
        XCTAssertEqual(workout(exerciseCount: 1, sportName: nil).listDetail, "You Lead · 1 exercise")
        XCTAssertEqual(workout(exerciseCount: 5, sportName: "Climbing").listDetail, "You Lead · 5 exercises · Climbing")
        XCTAssertEqual(workout(exerciseCount: 0, sportName: "").listDetail, "You Lead · 0 exercises")
    }

    func testProgressionDetail() {
        XCTAssertEqual(progression().listDetail(pace: "Week 2/8"), "Full Body · Beginner · Week 2/8")
    }

    /// A row found through an alias says so first, where the line can't cut it off.
    func testExerciseDetailLeadsWithTheMatchedAlias() throws {
        XCTAssertEqual(try exercise().listDetail(matchedAlias: nil), "Hip Hinge · 3 sets · 10 reps · Barbell")
        XCTAssertEqual(try exercise().listDetail(matchedAlias: "RDL"),
                       "Also called RDL · Hip Hinge · 3 sets · 10 reps · Barbell")
    }

    /// Every exercise type has a picture when there is no figure or equipment icon.
    func testEveryExerciseTypeHasASymbol() throws {
        for type in ["set", "timer", "distance", "interval", "cardio", "something_new"] {
            let symbol = ExerciseIconView.systemIconName(for: type)
            XCTAssertNotNil(UIImage(systemName: symbol), "\(type): \(symbol)")
        }
        XCTAssertEqual(weightTypeImageName(for: try exercise()), "barbell")
        XCTAssertNil(weightTypeImageName(for: try exercise(weightType: "sandbag")))
        XCTAssertNil(weightTypeImageName(for: try exercise(type: "timer")))
    }

    /// One avatar size per use.
    func testAvatarSizes() {
        XCTAssertEqual(AvatarSize.allCases, [.listRow, .header])
        XCTAssertLessThan(AvatarSize.listRow.points, AvatarSize.header.points)
    }
}

/// Badges and filter chips are drawn by `PillBadge` and `FilterChip` alone. This
/// lint fails on a capsule anywhere else in the app's sources, so a screen can't
/// go back to drawing its own.
///
/// A capsule that is neither (a toast, a tab, a button) says so with a
/// `// capsule: exempt — <what it is>` comment on its line.
final class CapsuleLintTests: XCTestCase {
    private static let owners: Set<String> = ["SectionBadge.swift", "FilterChip.swift"]
    private static let exemptMarker = "// capsule: exempt"

    private func swiftFiles() throws -> [URL] {
        let root = URL(fileURLWithPath: #filePath)
            .deletingLastPathComponent()
            .deletingLastPathComponent()
            .appendingPathComponent("Levitate")
        let enumerator = try XCTUnwrap(FileManager.default.enumerator(at: root, includingPropertiesForKeys: nil))
        return enumerator.compactMap { $0 as? URL }.filter { $0.pathExtension == "swift" }
    }

    func testOnlyTheSharedComponentsDrawCapsules() throws {
        let files = try swiftFiles()
        XCTAssertGreaterThan(files.count, 50, "app sources not found")
        XCTAssertTrue(Self.owners.isSubset(of: Set(files.map(\.lastPathComponent))))

        var found: [String] = []
        for file in files where !Self.owners.contains(file.lastPathComponent) {
            let lines = try String(contentsOf: file, encoding: .utf8).components(separatedBy: "\n")
            for (index, line) in lines.enumerated()
            where (line.contains("Capsule(") || line.contains(".capsule")) && !line.contains(Self.exemptMarker) {
                found.append("\(file.lastPathComponent):\(index + 1)")
            }
        }
        XCTAssertEqual(found, [], "use PillBadge or FilterChip instead of a capsule at these lines")
    }
}
