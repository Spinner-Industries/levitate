import SwiftUI

/// The toolbar button that leaves a workout session, the same in You Lead and
/// App Leads. An icon, not "Cancel": with the bug button beside it the text
/// pushed You Lead's trailing group over the timer.
struct LeaveSessionButton: View {
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            Image(systemName: "xmark")
        }
        .foregroundStyle(.secondary)
        .accessibilityLabel("Cancel")
        .dynamicTypeSize(...WorkoutModeView.toolbarTypeSizeLimit)
        .accessibilityShowsLargeContentViewer { Label("Cancel", systemImage: "xmark") }
    }
}
