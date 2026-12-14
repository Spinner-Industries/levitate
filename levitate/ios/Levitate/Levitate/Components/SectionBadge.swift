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

/// A small tinted capsule label: section badges, study-type badges.
struct PillBadge: View {
    let text: String
    let color: Color

    var body: some View {
        Text(text)
            .font(.caption2.weight(.medium))
            .padding(.horizontal, 7)
            .padding(.vertical, 3)
            .background(color.opacity(0.15))
            .foregroundStyle(color)
            .clipShape(Capsule())
    }
}

/// A section's **Guided** or **Self-paced** chip (ADR 062); nothing for the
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
