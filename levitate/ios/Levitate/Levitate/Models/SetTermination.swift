import Foundation

/// Why a set ended (ADR 031 Task 6), so under-recovery, pain and running out of
/// time can be told apart. Always optional: nothing downstream requires it.
enum SetTerminationReason: String, Codable, CaseIterable, Identifiable {
    case hitTarget = "hit_target"
    case tooEasy = "too_easy"
    case formBreakdown = "form_breakdown"
    case pain
    case outOfTime = "out_of_time"
    case equipmentUnavailable = "equipment_unavailable"

    var id: String { rawValue }

    /// The choices offered when a set falls short of its rep target.
    static let shortfall: [SetTerminationReason] = [.formBreakdown, .pain, .outOfTime, .equipmentUnavailable]

    var label: String {
        switch self {
        case .hitTarget: return "Hit target"
        case .tooEasy: return "Too easy"
        case .formBreakdown: return "Form broke down"
        case .pain: return "Pain"
        case .outOfTime: return "Out of time"
        case .equipmentUnavailable: return "Equipment unavailable"
        }
    }

    var systemImage: String {
        switch self {
        case .hitTarget: return "checkmark.circle"
        case .tooEasy: return "hare"
        case .formBreakdown: return "figure.fall"
        case .pain: return "bandage"
        case .outOfTime: return "clock"
        case .equipmentUnavailable: return "dumbbell"
        }
    }
}

/// Where a logged set's reps landed against its snapshotted rep target.
enum RepOutcome: Equatable {
    case belowRange, inRange, aboveRange
    /// No rep target was prescribed, or no reps were logged.
    case noTarget

    /// Classifies the reps of every side performed. A unilateral set is below range
    /// when either side falls short, and above range only when both sides exceed it.
    static func of(reps: [Int?], target: PrescribedTarget?) -> RepOutcome {
        guard let lo = target?.repsLo ?? target?.repsHi,
              let hi = target?.repsHi ?? target?.repsLo else { return .noTarget }
        let performed = reps.compactMap { $0 }
        guard !performed.isEmpty, performed.count == reps.count else { return .noTarget }
        if performed.contains(where: { $0 < lo }) { return .belowRange }
        if performed.allSatisfy({ $0 > hi }) { return .aboveRange }
        return .inRange
    }

    /// Recorded with no tap: in range is `hit_target`; anything else waits for the user.
    var automaticReason: SetTerminationReason? {
        self == .inRange ? .hitTarget : nil
    }

    /// Falling short asks why, on the logged row's "Why short?" chip.
    var asksForShortfall: Bool { self == .belowRange }

    /// The optional one-tap actions offered after a working set. Pain is always there.
    var quickActions: [SetTerminationReason] {
        self == .aboveRange ? [.tooEasy, .pain] : [.pain]
    }
}

extension LoggedSet {
    var repOutcome: RepOutcome {
        RepOutcome.of(reps: isUnilateral ? [reps, repsRight] : [reps], target: target)
    }

    /// A working set short of its rep target carries the "Why short?" chip (#2348).
    var asksWhyShort: Bool { isWorking && repOutcome.asksForShortfall }

    /// The reason after the user taps a quick action: tapping the selected one
    /// again undoes it, back to whatever was recorded without a tap.
    func toggling(_ reason: SetTerminationReason) -> SetTerminationReason? {
        terminationReason == reason ? repOutcome.automaticReason : reason
    }
}

/// Points at one logged set, e.g. the one waiting on the shortfall sheet.
struct LoggedSetRef: Identifiable, Equatable {
    let exerciseID: String
    let setID: UUID
    var id: UUID { setID }
}

/// The "Why short?" chip on a short working set's row (#2348). It replaced the
/// sheet that opened on logging, so logging never presents a modal; its menu
/// offers the same reasons and stores them the same way (`LoggedSet.toggling`).
enum WhyShortChip {
    static let prompt = "Why short?"
    static let reasons = SetTerminationReason.shortfall

    static func title(for set: LoggedSet) -> String {
        set.terminationReason.map(\.label) ?? prompt
    }
}
