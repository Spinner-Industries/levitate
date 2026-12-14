import Foundation

/// Copy for an exercise's Movement in the custom-exercise forms. An exercise
/// may have no movement (ADR 042); the footer states what that costs.
enum ExerciseMovementCopy {
    static let none = "None"
    static let footer = "The movement this exercise is based on (e.g. Bench Press, Squat)."
    static let noneFooter = "With no movement, this exercise is added by its name. Body area and movement slots never offer it, because they find exercises through their movements."

    static func footer(hasMovement: Bool) -> String { hasMovement ? footer : noneFooter }

    static var all: [String] { [none, footer, noneFooter] }
}
