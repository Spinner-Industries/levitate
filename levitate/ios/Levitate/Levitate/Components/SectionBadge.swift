import SwiftUI

/// Small pill badge showing which workout section an exercise belongs to.
struct SectionBadge: View {
    let section: String
    let name: String

    private var color: Color {
        switch section {
        case "warmup":   return Color.Theme.warning
        case "main":     return Color.Theme.accent
        case "cooldown": return Color.Theme.rest
        default:         return .secondary
        }
    }

    var body: some View {
        PillBadge(text: name, color: color)
    }
}

/// The app's one badge: a small capsule label, tinted with its colour or, for a
/// count or state that wants attention, filled with it.
struct PillBadge: View {
    let text: String
    let color: Color
    /// The text's colour when `color` itself is too light to read on its own tint.
    var textColor: Color? = nil
    var systemImage: String? = nil
    var isFilled = false

    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    /// A badge can wrap at accessibility sizes, and a capsule's round ends then
    /// cut off the first and last letters of its lines ("Sets & Rep"), so it
    /// squares off there.
    static func shape(at size: DynamicTypeSize) -> AnyShape {
        size.isAccessibilitySize ? AnyShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                                 : AnyShape(Capsule())
    }

    var body: some View {
        label
            .font(.caption2.weight(.medium))
            .padding(.horizontal, 7)
            .padding(.vertical, 3)
            .foregroundStyle(isFilled ? Color.Theme.onTint : textColor ?? color)
            .background(isFilled ? color : color.opacity(0.15), in: Self.shape(at: dynamicTypeSize))
    }

    @ViewBuilder
    private var label: some View {
        if let systemImage {
            HStack(spacing: 4) {
                Image(systemName: systemImage)
                    .accessibilityHidden(true)
                Text(text)
            }
        } else {
            Text(text)
        }
    }
}

/// A section's **Guided** or **Self-paced** chip; nothing for the
/// athlete's choice.
struct SectionSessionModeChip: View {
    let mode: String?

    var body: some View {
        if let label = WorkoutSection.sessionModeLabel(mode) {
            PillBadge(text: label, color: mode == WorkoutSection.guided ? Color.Theme.accent : .secondary)
                .textCase(nil)
                .accessibilityIdentifier("sectionSessionModeChip")
        }
    }
}
