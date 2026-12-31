import Foundation

/// One wording for a logged reps-and-weight set, in the order the set input
/// takes it: reps, then "@ weight unit". Every logged and "Last Session" row
/// reads through here so the two can't drift apart again.
enum SetSummary {
    /// "8 reps @ 135 lb"; "8 reps" without a weight, "135 lb" without reps.
    static func describe(reps: Int?, weight: Double?, unit: String) -> String {
        var parts: [String] = []
        if let reps { parts.append("\(reps) reps") }
        if let weight { parts.append("\(formatWeight(weight)) \(unit)") }
        return parts.isEmpty ? "—" : parts.joined(separator: " @ ")
    }

    /// One side of a unilateral set, compact enough for "L … · R …":
    /// "8 @ 135 lb", "8 reps" without a weight, "@ 135 lb" without reps.
    /// A weight of 0 is no weight: a side with nothing entered is logged as 0,
    /// so a bodyweight set's right side would otherwise read "8 @ 0 lb" beside
    /// a left side reading "8 reps".
    static func side(reps: Int?, weight: Double?, unit: String) -> String {
        let weight = weight.flatMap { $0 == 0 ? nil : $0 }
        switch (reps, weight) {
        case let (r?, w?): return "\(r) @ \(formatWeight(w)) \(unit)"
        case let (r?, nil): return "\(r) reps"
        case let (nil, w?): return "@ \(formatWeight(w)) \(unit)"
        default: return "—"
        }
    }

    /// "400 m"; "L 40 m · R 37.5 m" with a right side.
    static func distance(_ distance: Double?, right: Double? = nil, unit: String) -> String {
        let left = distance.map { "\(SetQuickFill.format($0)) \(unit)" } ?? "—"
        guard let right else { return left }
        return "L \(left) · R \(SetQuickFill.format(right)) \(unit)"
    }

    static func formatWeight(_ w: Double) -> String {
        w.truncatingRemainder(dividingBy: 1) == 0 ? String(Int(w)) : String(format: "%.1f", w)
    }
}
