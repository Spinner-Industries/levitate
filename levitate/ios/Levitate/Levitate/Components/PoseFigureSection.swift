import SwiftUI

/// A list section with the exercise's animated figure (ADR 055), turnable
/// (ADR 065), for the top of a detail screen. Adds nothing — no section, no
/// space — without a pose.
struct PoseFigureSection: View {
    let pose: Pose?
    let name: String

    var body: some View {
        if let pose {
            Section {
                TurnablePoseFigure(pose: pose, name: name)
                    .frame(maxWidth: .infinity)
                    .frame(height: PoseFigureCopy.previewHeight)
                    .padding(.vertical, 8)
            }
        }
    }
}

/// The still figure beside an exercise's name on a workout card; tapping it
/// shows the animated preview in a sheet. Nothing without a pose.
struct PoseFigureCardButton: View {
    let pose: Pose?
    let name: String
    var onTap: () -> Void

    var body: some View {
        if let pose {
            Button(action: onTap) {
                PoseFigureView(pose: pose)
                    .frame(width: 40, height: 40)
                    .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .accessibilityLabel(PoseFigureCopy.showPreviewLabel(name))
        }
    }
}

/// The animated, turnable figure on its own, from a workout card.
struct PoseFigurePreviewSheet: View {
    let pose: Pose
    let name: String
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        NavigationStack {
            TurnablePoseFigure(pose: pose, name: name)
                .frame(maxWidth: .infinity, maxHeight: 320)
                .padding()
                .navigationTitle(name)
                .bugReportToolbarItem()
                .navigationBarTitleDisplayMode(.inline)
                .toolbar {
                    ToolbarItem(placement: .confirmationAction) {
                        Button("Done") { dismiss() }
                            .accessibilityIdentifier("posePreviewDone")
                    }
                }
        }
        .presentationDetents([.medium])
    }
}

enum PoseFigureCopy {
    /// The tallest a detail screen's preview gets.
    static let previewHeight: CGFloat = 220

    /// The turnable figure's VoiceOver label; its value names the view.
    static func figureLabel(_ name: String) -> String { "\(name) figure" }
    static func showPreviewLabel(_ name: String) -> String { "Show how \(name) moves" }
}
