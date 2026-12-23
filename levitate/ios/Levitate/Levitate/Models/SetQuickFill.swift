import Foundation

/// Quick-fill for a set's inputs (#2346): the plus and minus steps, and copying
/// a Last Session row.
enum SetQuickFill {
    static let repsStep = 1

    /// Plate-loaded bars move by a pair of the smallest common plates.
    static let barbellWeightTypes: Set<String> = ["barbell", "ezBar", "ez_bar"]

    /// A field holding a two-dumbbell pair's total (#155) steps each dumbbell
    /// by one step, so the total by two.
    static func weightStep(unit: String, weightType: String?, pairTotal: Bool = false) -> Double {
        let isBar = weightType.map(barbellWeightTypes.contains) ?? false
        let step: Double = unit == "kg" ? (isBar ? 2.5 : 1.25) : (isBar ? 5 : 2.5)
        return pairTotal ? step * 2 : step
    }

    /// `text` moved by `step`, floored at zero. Text that isn't a number counts as zero.
    static func stepped(_ text: String, by step: Double) -> String {
        let value = max(0, ((Double(text) ?? 0) + step) * 100).rounded() / 100
        return format(value)
    }

    /// The pause before each repeat while a stepper is held: a beat before the
    /// first, so a tap stays a single step, then quicker the longer it's held.
    static func holdInterval(afterRepeats repeats: Int) -> Duration {
        switch repeats {
        case 0:      return .milliseconds(400)
        case 1...5:  return .milliseconds(150)
        case 6...15: return .milliseconds(80)
        default:     return .milliseconds(40)
        }
    }

    /// The inputs with a Last Session row's reps and weight, each side's.
    static func copying(_ set: SetLog, into input: ExerciseInput) -> ExerciseInput {
        var result = filling(input, reps: set.reps, weight: set.weight,
                             repsRight: set.repsRight, weightRight: set.weightRight)
        if let brand = set.bandBrand { result.bandBrand = brand }
        if let color = set.bandColor { result.bandColor = color }
        return result
    }

    private static func filling(_ input: ExerciseInput, reps: Int?, weight: Double?,
                                repsRight: Int?, weightRight: Double?) -> ExerciseInput {
        var result = input
        result.repsText = reps.map(String.init) ?? ""
        result.weightText = weight.map(format) ?? ""
        result.repsRightText = repsRight.map(String.init) ?? ""
        result.weightRightText = weightRight.map(format) ?? ""
        result.rightSetByHand = []
        return result
    }

    /// A unilateral set's reps or weight, which the L row carries to the R row (#2502).
    enum MirroredField {
        case reps, weight

        var left: WritableKeyPath<ExerciseInput, String> {
            self == .reps ? \.repsText : \.weightText
        }

        var right: WritableKeyPath<ExerciseInput, String> {
            self == .reps ? \.repsRightText : \.weightRightText
        }
    }

    /// The R value once L changes from `oldLeft` to `newLeft`: R follows unless
    /// the user typed or stepped a different value into it. A value seeded from
    /// history or Last Session still follows (#2648).
    static func mirrored(right: String, oldLeft: String, newLeft: String, setByHand: Bool) -> String {
        !setByHand || right.isEmpty || right == oldLeft ? newLeft : right
    }

    /// The inputs with `value` typed or stepped into the L row's `field`. Only the
    /// L row's bindings call this: Last Session and priming fill both
    /// sides themselves.
    static func settingLeft(_ value: String, _ field: MirroredField, in input: ExerciseInput) -> ExerciseInput {
        var result = input
        result[keyPath: field.right] = mirrored(right: input[keyPath: field.right],
                                                oldLeft: input[keyPath: field.left], newLeft: value,
                                                setByHand: input.rightSetByHand.contains(field))
        result[keyPath: field.left] = value
        return result
    }

    /// The inputs with `value` typed or stepped into the R row's `field`, which
    /// stops it following the L row. Writing back the value it already holds
    /// doesn't count.
    static func settingRight(_ value: String, _ field: MirroredField, in input: ExerciseInput) -> ExerciseInput {
        guard value != input[keyPath: field.right] else { return input }
        var result = input
        result[keyPath: field.right] = value
        result.rightSetByHand.insert(field)
        return result
    }

    /// "100" or "102.5".
    static func format(_ value: Double) -> String {
        value.truncatingRemainder(dividingBy: 1) == 0 ? String(Int(value)) : String(value)
    }
}
