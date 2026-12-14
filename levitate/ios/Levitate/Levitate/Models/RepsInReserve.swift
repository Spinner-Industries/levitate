import Foundation

/// Reps in reserve — the only set-level effort scale the app shows (ADR 031).
/// The API also keeps the legacy 1–10 exertion fields for older clients; this
/// app never reads or sends them.
enum RepsInReserve {
    /// 0 is "to failure"; 5 stands for "5 or more".
    static let values = Array(0...5)
    static let explainer = "How many more reps could you have done?"

    static func label(_ rir: Int) -> String {
        rir >= 5 ? "5+" : "\(rir)"
    }

    /// A prescribed target: "1–3" for a range, "2" for a single value, "—" when unset.
    /// A ramp converted from the legacy scale may carry only one bound, so either side can stand alone.
    static func rangeLabel(lo: Int?, hi: Int?) -> String {
        switch (lo, hi) {
        case let (lo?, hi?) where lo != hi: return "\(label(lo))–\(label(hi))"
        case let (lo?, _): return label(lo)
        case let (nil, hi?): return label(hi)
        default: return "—"
        }
    }

    /// A logged set's effort, e.g. "RIR 2" or "RIR L 2 · R 1"; nil when none was recorded.
    static func summary(left: Int?, right: Int?) -> String? {
        switch (left, right) {
        case let (left?, right?): return "RIR L \(label(left)) · R \(label(right))"
        case let (left?, nil): return "RIR \(label(left))"
        case let (nil, right?): return "RIR R \(label(right))"
        default: return nil
        }
    }

    /// The inline control's value after tapping `value` (#2348): tapping the
    /// selected one clears it, so blank stays a choice and records nothing.
    static func tapped(_ value: Int, current: Int?) -> Int? {
        current == value ? nil : value
    }
}
