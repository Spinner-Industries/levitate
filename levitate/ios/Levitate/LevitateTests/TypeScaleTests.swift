import XCTest
import SwiftUI
@testable import Levitate

/// The type scale: which text style each role uses, and the title mode every
/// screen takes from it.
final class TypeScaleTests: XCTestCase {

    func testTheScale() {
        XCTAssertEqual(Theme.TypeScale.screenTitle, .large)
        XCTAssertEqual(Theme.TypeScale.sectionHeader, .headline)
        XCTAssertEqual(Theme.TypeScale.number, .body)
        XCTAssertEqual(Theme.TypeScale.supporting, .subheadline)
    }

    /// A one- or two-line preview keeps its limit at standard sizes and wraps
    /// in full at accessibility sizes, so nothing truncates there.
    func testPreviewsWrapInFullAtAccessibilitySizes() {
        for size in [DynamicTypeSize.xSmall, .large, .xxxLarge] {
            XCTAssertEqual(SessionLayout.previewLineLimit(1, typeSize: size), 1, "\(size)")
            XCTAssertEqual(SessionLayout.previewLineLimit(2, typeSize: size), 2, "\(size)")
        }
        for size in [DynamicTypeSize.accessibility1, .accessibility3, .accessibility5] {
            XCTAssertNil(SessionLayout.previewLineLimit(2, typeSize: size), "\(size)")
        }
    }

    /// A set field's placeholder is a word at standard sizes and a dash at
    /// accessibility sizes, where the word no longer fits the field.
    func testFieldPlaceholdersShortenAtAccessibilitySizes() {
        for size in [DynamicTypeSize.xSmall, .large, .xxxLarge] {
            XCTAssertEqual(SessionLayout.fieldPlaceholder("Weight", typeSize: size), "Weight", "\(size)")
        }
        for size in [DynamicTypeSize.accessibility1, .accessibility3, .accessibility5] {
            XCTAssertEqual(SessionLayout.fieldPlaceholder("Weight", typeSize: size), "—", "\(size)")
        }
    }

    /// A field whose hint is a phrase holds it at standard sizes; at
    /// accessibility sizes, where a placeholder is cut to one line, the hint is
    /// text above the field and the field holds none (#264).
    func testAPhraseHintLeavesTheFieldAtAccessibilitySizes() {
        for size in [DynamicTypeSize.xSmall, .large, .xxxLarge] {
            XCTAssertFalse(SessionLayout.showsHintAboveField(typeSize: size), "\(size)")
        }
        for size in [DynamicTypeSize.accessibility1, .accessibility3, .accessibility5] {
            XCTAssertTrue(SessionLayout.showsHintAboveField(typeSize: size), "\(size)")
        }
    }
}

/// Only the five tab roots have a large title. A pushed screen that sets no
/// mode takes the one of the screen that pushed it, so this lint fails on a
/// title with no mode beside it, and on a large one anywhere but a tab root.
final class NavigationTitleModeTests: XCTestCase {
    /// Files with a title that sets no mode, none of them pushed from a tab.
    private static let exempt: Set<String> = [
        "RootView.swift",                     // UI test hosts
        "ActivityShareSheet.swift",           // UI test stand-in for the share sheet
        "GymManagementView.swift",            // sheets with a stack of their own
        "NotificationDestinationView.swift",  // a sheet with a stack of its own
        "SlotPickDrillDownView.swift",        // pushed in a sheet whose root is inline
    ]

    private static let largeMode = ".navigationBarTitleDisplayMode(Theme.TypeScale.screenTitle)"

    private var sourceRoot: URL {
        URL(fileURLWithPath: #filePath)
            .deletingLastPathComponent()
            .deletingLastPathComponent()
            .appendingPathComponent("Levitate")
    }

    private func sources() throws -> [(name: String, text: String)] {
        let enumerator = try XCTUnwrap(FileManager.default.enumerator(at: sourceRoot, includingPropertiesForKeys: nil))
        return try enumerator.compactMap { $0 as? URL }.filter { $0.pathExtension == "swift" }
            .map { ($0.lastPathComponent, try String(contentsOf: $0, encoding: .utf8)) }
    }

    private func count(_ needle: String, in text: String) -> Int {
        text.components(separatedBy: needle).count - 1
    }

    func testOnlyTheTabRootsHaveALargeTitle() throws {
        var large: [String: Int] = [:]
        for source in try sources() {
            let uses = count(Self.largeMode, in: source.text)
            if uses > 0 { large[source.name] = uses }
            XCTAssertEqual(count(".navigationBarTitleDisplayMode(.large)", in: source.text), 0, source.name)
        }
        // Train, Library and Profile are in MainTabView.
        XCTAssertEqual(large, ["HomeView.swift": 1, "MainTabView.swift": 3, "ProgressOverviewView.swift": 1])
    }

    func testEveryOtherTitleSetsItsMode() throws {
        let sources = try sources()
        XCTAssertGreaterThan(sources.count, 50, "app sources not found under \(sourceRoot.path)")
        let missing = sources.filter { source in
            !Self.exempt.contains(source.name)
                && count(".navigationTitle(", in: source.text) > count(".navigationBarTitleDisplayMode(", in: source.text)
        }
        XCTAssertEqual(missing.map(\.name), [], "add .navigationBarTitleDisplayMode(.inline) in these files")
    }

    /// `.background(.bar)` runs up under the navigation bar and over a large
    /// title, so a bar pinned above a tab's list uses `pinnedBarBackground()`.
    func testBarsPinnedUnderALargeTitleLeaveItUncovered() throws {
        let pinned: Set<String> = [
            "TrainView.swift", "MyExercisesView.swift", "MyMovementsView.swift",
            "ProgressOverviewView.swift",
            "MarketplaceView.swift", "MarketplaceWorkoutsView.swift", "MarketplaceProgressionsView.swift",
        ]
        let sources = try sources().filter { pinned.contains($0.name) }
        XCTAssertEqual(Set(sources.map(\.name)), pinned)
        for source in sources {
            XCTAssertEqual(count(".background(.bar)", in: source.text), 0, source.name)
            XCTAssertEqual(count(".pinnedBarBackground()", in: source.text),
                           count(".safeAreaInset(edge: .top", in: source.text), source.name)
        }
    }

    /// Swapping views that each have a `.searchable` leaves the navigation bar
    /// without its large title or its search field, so a list under a sub-tab
    /// bar uses `InlineSearchBar` (#293).
    func testSubTabsSearchInline() throws {
        let subTabs: Set<String> = [
            "TrainView.swift", "MyWorkoutsView.swift", "MyProgressionsView.swift", "CalendarView.swift",
            "WorkoutHistoryView.swift", "MyExercisesView.swift", "MyMovementsView.swift",
            "MarketplaceView.swift", "MarketplaceWorkoutsView.swift", "MarketplaceProgressionsView.swift",
            "MarketplaceCoachesView.swift",
        ]
        let sources = try sources().filter { subTabs.contains($0.name) }
        XCTAssertEqual(Set(sources.map(\.name)), subTabs)
        for source in sources {
            XCTAssertEqual(count(".searchable(", in: source.text), 0, source.name)
        }
    }

    func testExemptFilesExist() throws {
        let names = Set(try sources().map(\.name))
        XCTAssertTrue(Self.exempt.isSubset(of: names), "stale exemption: \(Self.exempt.subtracting(names))")
    }
}
