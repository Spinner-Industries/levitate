import SwiftUI

/// One earned badge tier: the family's icon, its title, and the tier as a
/// threshold in the user's weight unit (ADR 052). Shown on the completion
/// screen and the Records & Badges screen.
struct BadgeTile: View {
    let badge: EarnedBadge
    let weightUnit: String
    /// Adds the date the tier was earned, where the server sent one.
    var showsDate = false
    /// Fills its grid cell instead of keeping the fixed tile width.
    var fillsWidth = false

    @ScaledMetric(relativeTo: .body) private var tileWidth: CGFloat = 96
    /// Grows with the `.title2` glyph so the icon never outgrows its circle.
    @ScaledMetric(relativeTo: .title2) private var iconSize: CGFloat = 48

    var body: some View {
        VStack(spacing: 6) {
            Image(systemName: badge.family?.systemImage ?? "rosette")
                .font(.title2)
                .foregroundStyle(Color.Theme.record)
                .frame(width: iconSize, height: iconSize)
                .background(Color.Theme.record.opacity(0.15))
                .clipShape(Circle())
            Text(badge.tierText(weightUnit: weightUnit))
                .font(.subheadline.bold().monospacedDigit())
                .lineLimit(1)
                .minimumScaleFactor(0.7)
            Text(badge.title)
                .font(.caption)
                .foregroundStyle(.secondary)
                .lineLimit(3)
                .multilineTextAlignment(.center)
            if showsDate, let date = earnedDate {
                Text(date, format: .dateTime.month(.abbreviated).day().year())
                    .font(.caption2)
                    .foregroundStyle(.secondary)
            }
        }
        .frame(minWidth: fillsWidth ? tileWidth : nil, maxWidth: fillsWidth ? .infinity : nil)
        .frame(width: fillsWidth ? nil : tileWidth)
        .padding(.vertical, 12)
        .padding(.horizontal, 8)
        .cardStyle()
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(accessibilityLabel)
    }

    private var earnedDate: Date? { badge.earnedAt.flatMap(ServerDate.parse) }

    private var accessibilityLabel: String {
        let label = badge.accessibilityLabel(weightUnit: weightUnit)
        guard showsDate, let earnedDate else { return label }
        return "\(label), earned \(earnedDate.formatted(date: .long, time: .omitted))"
    }
}
