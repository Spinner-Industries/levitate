import SwiftUI

/// The record card shown over a workout when a logged set beats a personal
/// record (ADR 052), in both workout modes.
struct PersonalBestBanner: View {
    let event: PersonalRecordEvent
    let onDismiss: () -> Void
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    /// How long the card stays up, or nil to hold it until the next set is
    /// logged or it's tapped. A QA session holds it: the simulator takes longer
    /// than 3 s to read the screen, so the QA agent never saw the card (#2088).
    static func autoDismissDelay(voiceOver: Bool, qaSession: Bool = QALaunchToken.isQASession) -> Duration? {
        qaSession ? nil : .seconds(voiceOver ? 8 : 3)
    }

    var body: some View {
        Button(action: onDismiss) {
            HStack(spacing: 12) {
                Image(systemName: "trophy.fill")
                    .font(.title2)
                    .foregroundStyle(Color.Theme.record)
                    .symbolEffect(.variableColor.iterative, isActive: !reduceMotion)
                VStack(alignment: .leading, spacing: 2) {
                    Text(event.title)
                        .font(.headline)
                    Text(event.exerciseName)
                        .font(.subheadline)
                        .foregroundStyle(.secondary)
                        .lineLimit(2)
                    if let more = event.moreText {
                        Text(more)
                            .font(.footnote)
                            .foregroundStyle(.secondary)
                    }
                }
                Spacer(minLength: 8)
                Image(systemName: "xmark")
                    .font(.caption.bold())
                    .foregroundStyle(.secondary)
                    .accessibilityHidden(true)
            }
            .padding(.horizontal, 16)
            .padding(.vertical, 12)
            .background(.regularMaterial)
            .clipShape(RoundedRectangle(cornerRadius: 16))
            .shadow(color: .black.opacity(0.15), radius: 8, y: 4) // theme: exempt — a shadow is black in both appearances
        }
        .buttonStyle(.plain)
        .padding(.horizontal, 16)
        .padding(.top, 8)
        .accessibilityLabel(event.accessibilityLabel)
        .accessibilityHint(QALaunchToken.isQASession
            ? "Double tap to dismiss."
            : "Dismisses automatically. Double tap to dismiss now.")
    }
}
