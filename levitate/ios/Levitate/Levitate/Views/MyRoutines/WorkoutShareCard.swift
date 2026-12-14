import SwiftUI
import UIKit

/// The finish screen's shareable summary (ADR 057, #2357): the workout, its
/// date, duration and volume, the personal records it set, and the muscles it
/// worked. Drawn at a fixed 1080 × 1350 in the app's own colours for the
/// current appearance, and carries no personal data beyond first names: the
/// user's, and those of anyone they trained with (ADR 063, #2678).
struct WorkoutShareCard: View {
    static let size = CGSize(width: 1080, height: 1350)

    let firstName: String?
    let workoutName: String
    let date: Date
    let durationSeconds: Int
    /// Nil when the session moved no weight.
    let volumeLabel: String?
    /// The exercises records fell on, in order.
    let records: [String]
    let intensities: [String: Double]
    let gender: MuscleMapView.Gender
    /// The first names of the others in a together session, if any.
    var partners: [String] = []

    var body: some View {
        VStack(alignment: .leading, spacing: 48) {
            HStack(spacing: 16) {
                Image(systemName: "checkmark.seal.fill")
                    .foregroundStyle(Color.Theme.success)
                Text("Levitate")
                    .foregroundStyle(Color.Theme.accent)
            }
            .font(.system(size: 44, weight: .bold))

            VStack(alignment: .leading, spacing: 12) {
                if let firstName {
                    Text("\(firstName)’s workout")
                        .font(.system(size: 40, weight: .medium))
                        .foregroundStyle(.secondary)
                }
                Text(workoutName)
                    .font(.system(size: 88, weight: .bold))
                    .lineLimit(2)
                    .minimumScaleFactor(0.5)
                Text(date.formatted(date: .long, time: .omitted))
                    .font(.system(size: 40))
                    .foregroundStyle(.secondary)
                if let with = TrainedWith.line(partners) {
                    Label(with, systemImage: "person.2.fill")
                        .font(.system(size: 40, weight: .medium))
                        .foregroundStyle(Color.Theme.accent)
                        .lineLimit(1)
                        .minimumScaleFactor(0.5)
                }
            }

            HStack(spacing: 32) {
                stat(Self.durationText(durationSeconds), label: "Duration")
                if let volumeLabel {
                    stat(volumeLabel, label: "Volume")
                }
            }

            if let recordsText = Self.recordsText(records) {
                HStack(alignment: .top, spacing: 24) {
                    Image(systemName: AppIcon.records.systemImage)
                        .font(.system(size: 56))
                        .foregroundStyle(Color.Theme.accent)
                    VStack(alignment: .leading, spacing: 8) {
                        Text(Self.recordsTitle(records.count))
                            .font(.system(size: 44, weight: .bold))
                        Text(recordsText)
                            .font(.system(size: 36))
                            .foregroundStyle(.secondary)
                            .lineLimit(2)
                    }
                }
                .padding(32)
                .frame(maxWidth: .infinity, alignment: .leading)
                .cardStyle(radius: 32)
            }

            let musclesWorked = MuscleMapView(intensities: intensities, gender: gender)
            if !musclesWorked.isHidden {
                musclesWorked
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
            }

            Spacer(minLength: 0)
        }
        .padding(80)
        .frame(width: Self.size.width, height: Self.size.height, alignment: .topLeading)
        .background(Color(.systemGroupedBackground))
        // Fixed point sizes: the card is an image, not text that should follow
        // the reader's Dynamic Type setting.
        .dynamicTypeSize(.large)
    }

    private func stat(_ value: String, label: String) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            Text(value)
                .font(.system(size: 64, weight: .bold).monospacedDigit())
                .lineLimit(1)
                .minimumScaleFactor(0.5)
            Text(label)
                .font(.system(size: 32))
                .foregroundStyle(.secondary)
        }
        .padding(32)
        .frame(maxWidth: .infinity, alignment: .leading)
        .cardStyle(radius: 32)
    }

    /// The card as an image, one pixel per point. An `ImageRenderer` has no
    /// environment of its own, so the appearance is passed in.
    @MainActor
    static func render(_ card: WorkoutShareCard, colorScheme: ColorScheme) -> UIImage? {
        let renderer = ImageRenderer(content: card.environment(\.colorScheme, colorScheme))
        renderer.proposedSize = ProposedViewSize(size)
        renderer.scale = 1
        return renderer.uiImage
    }

    /// The only personal data on the card.
    static func firstName(from name: String?) -> String? {
        name?.split(separator: " ").first.map(String.init)
    }

    static func recordsTitle(_ count: Int) -> String {
        count == 1 ? "1 personal record" : "\(count) personal records"
    }

    /// "Squat, Bench Press, Row +2 more"; nil when no record fell.
    static func recordsText(_ records: [String]) -> String? {
        guard !records.isEmpty else { return nil }
        let shown = records.prefix(3).joined(separator: ", ")
        return records.count > 3 ? "\(shown) +\(records.count - 3) more" : shown
    }

    private static func durationText(_ seconds: Int) -> String {
        let h = seconds / 3600, m = (seconds % 3600) / 60, s = seconds % 60
        return h > 0 ? String(format: "%d:%02d:%02d", h, m, s) : String(format: "%d:%02d", m, s)
    }
}
