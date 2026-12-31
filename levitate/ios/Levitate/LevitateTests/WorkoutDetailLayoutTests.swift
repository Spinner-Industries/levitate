import XCTest
import SwiftUI
@testable import Levitate

/// Workout Detail keeps each element in its own space at accessibility sizes:
/// rows stack instead of squeezing a name between capsules or buttons.
final class WorkoutDetailLayoutTests: XCTestCase {

    private let standardSizes: [DynamicTypeSize] = [.xSmall, .large, .xxxLarge]
    private let accessibilitySizes: [DynamicTypeSize] = [.accessibility1, .accessibility3, .accessibility5]

    /// Exercise rows, the superset header and the Details row sit on one line up to
    /// the largest standard size and stack at accessibility sizes.
    func testRowsStackOnlyAtAccessibilitySizes() {
        for size in standardSizes {
            XCTAssertFalse(WorkoutDetailView.stacksRowParts(at: size), "\(size)")
        }
        for size in accessibilitySizes {
            XCTAssertTrue(WorkoutDetailView.stacksRowParts(at: size), "\(size)")
        }
    }

    /// Badges are capsules at standard sizes and square off at
    /// accessibility sizes, where a wrapped badge's letters ran under the round
    /// ends. A two-line-tall rect tells the two shapes apart.
    func testBadgesSquareOffAtAccessibilitySizes() {
        let rect = CGRect(x: 0, y: 0, width: 80, height: 40)
        let capsule = Capsule().path(in: rect)
        let rounded = RoundedRectangle(cornerRadius: 8, style: .continuous).path(in: rect)
        for size in standardSizes {
            XCTAssertEqual(PillBadge.shape(at: size).path(in: rect), capsule, "\(size)")
        }
        for size in accessibilitySizes {
            XCTAssertEqual(PillBadge.shape(at: size).path(in: rect), rounded, "\(size)")
        }
    }

    /// A rest chip too long for one line wraps, and keeps every line when its row
    /// offers less height than that; it was cut to "60s rest (def…" (#265).
    @MainActor
    func testRestChipWrapsInsteadOfTruncating() {
        // About the width a list row leaves the chip on an iPhone 13.
        let rowWidth: CGFloat = 320
        for size in accessibilitySizes {
            for label in ["default", "setup", nil] {
                let chip = WorkoutDetailView.restTimerChipView(seconds: 60, label: label).dynamicTypeSize(size)
                XCTAssertEqual(renderedHeight(of: chip, width: rowWidth, height: 20),
                               renderedHeight(of: chip, width: rowWidth, height: nil),
                               accuracy: 0.5, "\(label ?? "no label") at \(size)")
            }
        }
        let largest = WorkoutDetailView.restTimerChipView(seconds: 60, label: "default").dynamicTypeSize(.accessibility5)
        XCTAssertGreaterThan(renderedHeight(of: largest, width: rowWidth, height: 20),
                             renderedHeight(of: largest, width: 1000, height: nil) * 1.5,
                             "the chip should need a second line at this width")
    }

    /// The navigation bar keeps its title to one line, which cut a workout's name
    /// to "QA 17 Worko…" at the largest text size (#285): at accessibility sizes
    /// the page itself shows the name.
    func testNameMovesIntoThePageOnlyAtAccessibilitySizes() {
        for size in standardSizes {
            XCTAssertFalse(WorkoutDetailView.showsNameInPage(at: size), "\(size)")
        }
        for size in accessibilitySizes {
            XCTAssertTrue(WorkoutDetailView.showsNameInPage(at: size), "\(size)")
        }
    }

    /// The name in the page wraps, and keeps every line when offered less height.
    @MainActor
    func testNameInThePageWrapsInsteadOfTruncating() {
        let rowWidth: CGFloat = 320
        for size in accessibilitySizes {
            let name = WorkoutDetailView.nameHeader("QA 17 Workout page large text").dynamicTypeSize(size)
            XCTAssertEqual(renderedHeight(of: name, width: rowWidth, height: 20),
                           renderedHeight(of: name, width: rowWidth, height: nil),
                           accuracy: 0.5, "\(size)")
        }
        let largest = WorkoutDetailView.nameHeader("QA 17 Workout page large text").dynamicTypeSize(.accessibility5)
        XCTAssertGreaterThan(renderedHeight(of: largest, width: rowWidth, height: 20),
                             renderedHeight(of: largest, width: 2000, height: nil) * 1.5,
                             "the name should need a second line at this width")
    }

    /// The height `view` takes when offered `width` by `height`.
    @MainActor
    private func renderedHeight(of view: some View, width: CGFloat, height: CGFloat?) -> CGFloat {
        let renderer = ImageRenderer(content: view)
        renderer.proposedSize = ProposedViewSize(width: width, height: height)
        var rendered = CGSize.zero
        renderer.render { size, _ in rendered = size }
        return rendered.height
    }

    /// Every laterality the row can show has an icon in the asset catalog, so
    /// the row never draws an empty space where the icon belongs.
    func testEveryLateralityHasARowIcon() {
        for laterality in Laterality.allCases {
            XCTAssertNotNil(UIImage(named: laterality.iconName), laterality.iconName)
        }
    }

    /// The Exercise Rest sheet keeps its short fixed height at standard sizes and
    /// opens full height at accessibility sizes, where 260 points clips the form.
    func testRestSheetOpensFullHeightAtAccessibilitySizes() {
        for size in standardSizes {
            XCTAssertEqual(WorkoutDetailView.restSheetDetents(at: size), [.height(260)], "\(size)")
        }
        for size in accessibilitySizes {
            XCTAssertEqual(WorkoutDetailView.restSheetDetents(at: size), [.large], "\(size)")
        }
    }

    /// The Start Workout choices stay a confirmation dialog at standard sizes and
    /// open in a full-height sheet at accessibility sizes, where the dialog's
    /// popover had room for about one choice.
    func testStartChoicesUseSheetOnlyAtAccessibilitySizes() {
        for size in standardSizes {
            XCTAssertFalse(WorkoutDetailView.startChoicesUseSheet(at: size), "\(size)")
        }
        for size in accessibilitySizes {
            XCTAssertTrue(WorkoutDetailView.startChoicesUseSheet(at: size), "\(size)")
        }
    }

    /// The dialog and the sheet offer the same three choices, in order, marking
    /// the workout's default session mode.
    func testStartChoiceTitlesMarkTheDefaultMode() {
        XCTAssertEqual(WorkoutDetailView.StartChoice.allCases.map { $0.title(defaultMode: "youLead") },
                       ["You Lead (Default)", "App Leads", "Combine with Other Workout"])
        XCTAssertEqual(WorkoutDetailView.StartChoice.allCases.map { $0.title(defaultMode: "appLeads") },
                       ["You Lead", "App Leads (Default)", "Combine with Other Workout"])
    }

    /// A suggestion's "Now …" text, value field and Accept button share a line only
    /// at standard sizes.
    func testSuggestionValueRowStacksOnlyAtAccessibilitySizes() {
        for size in standardSizes {
            XCTAssertFalse(EngineSuggestionRow.stacksValueRow(at: size), "\(size)")
        }
        for size in accessibilitySizes {
            XCTAssertTrue(EngineSuggestionRow.stacksValueRow(at: size), "\(size)")
        }
    }

    /// The per-set table's fixed-width columns are used only at standard sizes.
    func testSuggestedSetsUseColumnsOnlyAtStandardSizes() {
        for size in standardSizes {
            XCTAssertTrue(SuggestedSetsView.usesColumns(at: size), "\(size)")
        }
        for size in accessibilitySizes {
            XCTAssertFalse(SuggestedSetsView.usesColumns(at: size), "\(size)")
        }
    }

    /// At accessibility sizes each set reads as one wrapping line carrying every
    /// value the columns would have shown.
    func testSuggestedSetLineCarriesEveryValue() {
        let set = makeSet(repsLo: 8, repsHi: 10, tempo: "3010", rirLo: 2, weight: 135, hint: "heavy")
        XCTAssertEqual(SuggestedSetsView.line(for: set, primaryHeader: "Reps"),
                       "Set 1 · Reps 8–10 · Tempo 3010 · RIR 2 · 135 lb · heavy")
    }

    /// Values a set doesn't have are left out rather than shown as "—".
    func testSuggestedSetLineOmitsMissingValues() {
        let set = makeSet(durationSec: 30)
        XCTAssertEqual(SuggestedSetsView.line(for: set, primaryHeader: "Time"), "Set 1 · Time 30s")
    }

    private func makeSet(repsLo: Int? = nil, repsHi: Int? = nil, durationSec: Int? = nil,
                         tempo: String? = nil, rirLo: Int? = nil, weight: Double? = nil,
                         hint: String? = nil) -> WorkoutExerciseSet {
        WorkoutExerciseSet(
            id: "s1", workoutExerciseId: "e1", setIndex: 1, setType: "working",
            repsLo: repsLo, repsHi: repsHi, durationSec: durationSec, tempo: tempo,
            targetRirLo: rirLo, targetRirHi: nil, targetWeight: weight,
            targetWeightUnit: weight == nil ? nil : "lb", weightHint: hint,
            restAfterSec: nil, notes: nil
        )
    }
}
