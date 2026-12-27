import SwiftUI

/// The side-by-side layout of Workout Mode and App Leads: on a regular
/// width or a phone in landscape, the session splits into two columns.
enum SessionLayout {
    /// Workout Mode's toolbar holds Cancel and the bug button, the elapsed timer and four trailing controls;
    /// past the default size the trailing group covers the timer. Like system bar
    /// buttons, they stay at this size and offer the large content viewer instead.
    static let toolbarTypeSizeLimit: DynamicTypeSize = .large

    /// Accessibility text sizes keep the stacked layout: two columns would
    /// leave each too narrow for the enlarged text.
    static func isSideBySide(horizontal: UserInterfaceSizeClass?, vertical: UserInterfaceSizeClass?,
                             typeSize: DynamicTypeSize) -> Bool {
        guard !typeSize.isAccessibilitySize else { return false }
        return horizontal == .regular || vertical == .compact
    }

    /// Accessibility text sizes stack the sessions' side-by-side controls — the
    /// exercise header, the rest timer — so no label is squeezed into a column
    /// too narrow for one word.
    static func stacksControls(typeSize: DynamicTypeSize) -> Bool {
        typeSize.isAccessibilitySize
    }

    /// The line limit of a short preview (the next exercise's name, a note):
    /// none at accessibility text sizes, where it wraps instead of truncating.
    static func previewLineLimit(_ limit: Int, typeSize: DynamicTypeSize) -> Int? {
        typeSize.isAccessibilitySize ? nil : limit
    }

    /// An empty set field's placeholder: at accessibility text sizes a word
    /// is wider than the field, so a dash stands in for it.
    static func fieldPlaceholder(_ word: String, typeSize: DynamicTypeSize) -> String {
        typeSize.isAccessibilitySize ? "—" : word
    }

    /// A placeholder never wraps, so at accessibility text sizes a field's
    /// longer hint is text above the field instead.
    static func showsHintAboveField(typeSize: DynamicTypeSize) -> Bool {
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
