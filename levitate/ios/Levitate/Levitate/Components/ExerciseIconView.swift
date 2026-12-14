import SwiftUI

/// Maps an exercise to its custom SVG asset name.
/// Checks weightType first, then falls back to resistanceType (legacy seed data stores
/// specific equipment names like "barbell"/"dumbbell" in resistance_type).
/// Returns nil if no matching icon exists.
func weightTypeImageName(for exercise: Exercise) -> String? {
    guard exercise.exerciseType == "set" else { return nil }
    let value = exercise.weightType ?? exercise.resistanceType
    switch value {
    case "barbell":      return "barbell"
    case "dumbbell":     return "dumbbell"
    case "kettlebell":   return "kettlebell"
    case "landmine":     return "landmine"
    case "ez_bar":       return "ez_bar"
    case "cable_pulley": return "cable"
    case "trap_bar":     return "trap_bar"
    default:             return nil
    }
}

/// A list row's leading icon (ADR 055): the still figure, 40 pt, when there is
/// a pose; `fallback` (today's icon, or nothing) otherwise.
struct PoseFigureIcon<Fallback: View>: View {
    let pose: Pose?
    @ViewBuilder var fallback: () -> Fallback

    var body: some View {
        if let pose {
            PoseFigureView(pose: pose)
                .frame(width: 40, height: 40)
                .accessibilityHidden(true)
        } else {
            fallback()
        }
    }
}

extension PoseFigureIcon where Fallback == EmptyView {
    /// For rows that had no icon: the figure, or nothing.
    init(pose: Pose?) {
        self.init(pose: pose) { EmptyView() }
    }
}

/// Leading icon for an exercise list row.
/// - An exercise with a pose shows its figure (ADR 055).
/// - Weight-type exercises show a custom SVG icon keyed on `weightType`.
/// - Timer/distance exercises use SF Symbols.
/// - Falls back to the SF Symbol "dumbbell" when no specific icon is available.
struct ExerciseIconView: View {
    let exercise: Exercise

    var body: some View {
        PoseFigureIcon(pose: exercise.pose) {
            Group {
                if let imageName = weightTypeImageName(for: exercise) {
                    Image(imageName)
                        .resizable()
                        .scaledToFit()
                        .frame(width: 26, height: 26)
                } else {
                    Image(systemName: systemIconName)
                        .font(.title3)
                }
            }
            .foregroundStyle(.secondary)
            .frame(width: 40)
        }
    }

    private var systemIconName: String {
        switch exercise.exerciseType {
        case "timer":    return "timer"
        case "distance": return "figure.run"
        default:         return "dumbbell"
        }
    }
}

/// Small inline weight-type icon shown after an exercise title.
/// Renders nothing if the exercise has no matching weight type icon.
struct ExerciseWeightIcon: View {
    let exercise: Exercise

    var body: some View {
        if let imageName = weightTypeImageName(for: exercise) {
            Image(imageName)
                .resizable()
                .scaledToFit()
                .frame(width: 14, height: 14)
                .foregroundStyle(.secondary)
        }
    }
}
