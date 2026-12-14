import Foundation

/// A deload the adaptive engine offered (ADR 031 Task 17): a week of fewer
/// working sets after a fatigue signal fired. `reason` is the server's sentence
/// saying which signal fired; the user accepts or dismisses the offer.
struct Deload: Identifiable, Decodable, Equatable {
    let id: String
    /// "load_spike" | "target_misses" | "form_breakdown"
    let signal: String
    let reason: String
    let reductionPercent: Int
    let startsAt: String
    let endsAt: String
    /// "accepted" | "dismissed", nil while the offer is open.
    let disposition: String?
    /// "offered" | "active" | "dismissed" | "completed" | "expired"
    let status: String

    enum CodingKeys: String, CodingKey {
        case id, signal, reason, disposition, status
        case reductionPercent = "reduction_percent"
        case startsAt = "starts_at"
        case endsAt = "ends_at"
    }

    var endDate: Date? { ServerDate.parse(endsAt) }

    var isOffered: Bool { status == "offered" }
    var isActive: Bool { status == "active" }

    /// The signal in a few words, for the card title.
    var signalTitle: String {
        switch signal {
        case "load_spike": return "Training load spiked"
        case "target_misses": return "Missing your targets"
        case "form_breakdown": return "Form breaking down"
        default: return "Recovery needed"
        }
    }

    /// What accepting does.
    var responseSummary: String {
        "Taking it means \(reductionPercent)% fewer working sets for a week, keeping at least one per exercise. Adaptive workouts change automatically."
    }

    /// The deload Home shows: an open offer or one in progress.
    static func current(_ deloads: [Deload]) -> Deload? {
        deloads.first { $0.isOffered || $0.isActive }
    }
}
