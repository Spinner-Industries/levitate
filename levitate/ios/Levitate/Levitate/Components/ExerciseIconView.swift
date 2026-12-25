import SwiftUI

/// Maps an exercise to its custom SVG asset name.
/// Checks weightType first, then falls back to resistanceType (legacy seed data stores
/// specific equipment names like "barbell"/"dumbbell" in resistance_type).
/// Returns nil if no matching icon exists.
func weightTypeImageName(for exercise: Exercise) -> String? {
    weightTypeImageName(exerciseType: exercise.exerciseType, weightType: exercise.weightType,
                        resistanceType: exercise.resistanceType)
}

func weightTypeImageName(exerciseType: String, weightType: String?, resistanceType: String?) -> String? {
    guard exerciseType == "set" else { return nil }
    switch weightType ?? resistanceType {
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

/// A list row's leading icon: the still figure when there is
/// a pose; `fallback` (the item's icon, or a placeholder) otherwise.
struct PoseFigureIcon<Fallback: View>: View {
    let pose: Pose?
    @ViewBuilder var fallback: () -> Fallback

    var body: some View {
        if let pose {
            PoseFigureView(pose: pose)
                .frame(width: AvatarSize.listRow.points, height: AvatarSize.listRow.points)
                .accessibilityHidden(true)
        } else {
            fallback()
        }
    }
}

extension PoseFigureIcon where Fallback == ListRowPlaceholder {
    /// For rows whose item has no icon: the figure, or its concept's symbol.
    init(pose: Pose?, placeholder: AppIcon) {
        self.init(pose: pose) { ListRowPlaceholder(icon: placeholder) }
    }
}

/// Leading icon for an exercise list row.
/// - An exercise with a pose shows its figure.
/// - Weight-type exercises show a custom SVG icon keyed on `weightType`.
/// - Timed and distance exercises use SF Symbols.
/// - Falls back to the SF Symbol "dumbbell" when no specific icon is available.
struct ExerciseIconView: View {
    private let pose: Pose?
    private let exerciseType: String
    private let imageName: String?

    init(exercise: Exercise) {
        pose = exercise.pose
        exerciseType = exercise.exerciseType
        imageName = weightTypeImageName(for: exercise)
    }

    init(exercise: WorkoutExercise) {
        pose = exercise.pose
        exerciseType = exercise.exerciseType
        imageName = weightTypeImageName(exerciseType: exercise.exerciseType, weightType: exercise.weightType,
                                        resistanceType: exercise.resistanceType)
    }

    var body: some View {
        PoseFigureIcon(pose: pose) {
            Group {
                if let imageName {
                    Image(imageName)
                        .resizable()
                        .scaledToFit()
                        .frame(width: 26, height: 26)
                } else {
                    Image(systemName: Self.systemIconName(for: exerciseType))
                        .font(.title3)
                }
            }
            .foregroundStyle(.secondary)
            .frame(width: AvatarSize.listRow.points)
        }
    }

    static func systemIconName(for exerciseType: String) -> String {
        switch exerciseType {
        case "timer", "interval":  return "timer"
        case "distance", "cardio": return "figure.run"
        default:                   return "dumbbell"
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
