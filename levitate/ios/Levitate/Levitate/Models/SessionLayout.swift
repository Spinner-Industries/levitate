import SwiftUI

/// The side-by-side layout of Workout Mode and App Leads (#2360): on a regular
/// width or a phone in landscape, the session splits into two columns.
enum SessionLayout {
    /// Accessibility text sizes keep the stacked layout: two columns would
    /// leave each too narrow for the enlarged text.
    static func isSideBySide(horizontal: UserInterfaceSizeClass?, vertical: UserInterfaceSizeClass?,
                             typeSize: DynamicTypeSize) -> Bool {
        guard !typeSize.isAccessibilitySize else { return false }
        return horizontal == .regular || vertical == .compact
    }

    /// Accessibility text sizes stack App Leads' side-by-side controls — the
    /// action bar, the exercise header, the rest buttons — so no label is
    /// squeezed into a column too narrow for one word (#2656).
    static func stacksControls(typeSize: DynamicTypeSize) -> Bool {
        typeSize.isAccessibilitySize
    }

    /// The row Workout Mode's right column shows: the one picked in the left
    /// column, else the current row, else the last row.
    static func activeRowID(selected: String?, current: String?, rowIDs: [String]) -> String? {
        if let selected, rowIDs.contains(selected) { return selected }
        if let current, rowIDs.contains(current) { return current }
        return rowIDs.last
    }
}
