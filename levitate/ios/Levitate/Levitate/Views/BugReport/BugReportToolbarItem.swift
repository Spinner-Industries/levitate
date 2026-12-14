import SwiftUI

extension View {
    /// Puts the bug-report button in this screen's navigation bar (ADR 045).
    ///
    /// Toolbar items don't carry down a `NavigationStack` or into sheets, so
    /// every screen with a navigation bar adds its own;
    /// `BugReportToolbarCoverageTests` fails on a `.navigationTitle` without
    /// one. Leading by default, after the back button on a pushed screen.
    func bugReportToolbarItem(placement: ToolbarItemPlacement = .topBarLeading) -> some View {
        modifier(BugReportToolbarItem(placement: placement))
    }
}

private struct BugReportToolbarItem: ViewModifier {
    let placement: ToolbarItemPlacement
    @AppStorage(BugReporter.showButtonKey) private var showButton = true

    func body(content: Content) -> some View {
        content.toolbar {
            if showButton {
                ToolbarItem(placement: placement) {
                    Button { BugReporter.shared.present() } label: {
                        Image(systemName: "ladybug")
                    }
                    // Held at the workout toolbar's cap so it can't crowd the timer there (#2119).
                    .dynamicTypeSize(...WorkoutModeView.toolbarTypeSizeLimit)
                    .accessibilityShowsLargeContentViewer { Label("Report a Problem", systemImage: "ladybug") }
                    .accessibilityLabel("Report a Problem")
                    .accessibilityHint("Sends a screenshot and a description of what went wrong.")
                    .accessibilityIdentifier("bugReportButton")
                }
            }
        }
    }
}
