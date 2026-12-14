import Foundation
import SwiftUI

/// One movement's e1RM trend on one side, from `GET /progress` (ADR 031 Tasks 11
/// and 12). The server decides whether a change is real; the app only words it.
struct MovementTrend: Identifiable, Decodable, Equatable {
    let historyKey: String
    let movementName: String
    let unit: String
    let side: String
    let qualifyingSets: Int
    let trend: StrengthTrend

    var id: String { "\(historyKey)|\(side)" }

    enum CodingKeys: String, CodingKey {
        case historyKey = "history_key"
        case movementName = "movement_name"
        case unit, side, trend
        case qualifyingSets = "qualifying_sets"
    }
}

/// The fitted trend. For `not_enough_data` every figure and the band are nil.
struct StrengthTrend: Decodable, Equatable {
    let classification: String
    let observations: Int
    let spanDays: Double
    let change: Double?
    let typicalError: Double?
    let slopePerDay: Double?
    let band: [TrendBandPoint]?

    enum CodingKeys: String, CodingKey {
        case classification, observations, change, band
        case spanDays = "span_days"
        case typicalError = "typical_error"
        case slopePerDay = "slope_per_day"
    }
}

/// The fitted mean at an observation date and its 95% confidence interval.
struct TrendBandPoint: Decodable, Equatable {
    let date: String
    let fitted: Double
    let lower: Double
    let upper: Double

    var parsedDate: Date? { ServerDate.parse(date) }
}

enum StrengthProgress {
    static let notEnoughData = "not_enough_data"

    /// The classification in words.
    static func headline(_ classification: String) -> String {
        switch classification {
        case "confirmed_improving": return "Getting stronger"
        case "probably_improving": return "Probably getting stronger"
        case "no_detectable_change": return "Holding steady"
        case "probably_declining": return "Probably slipping"
        case "confirmed_declining": return "Getting weaker"
        default: return "Not enough data yet"
        }
    }

    /// SF Symbol for the classification.
    static func symbol(_ classification: String) -> String {
        switch classification {
        case "confirmed_improving", "probably_improving": return "arrow.up.right"
        case "confirmed_declining", "probably_declining": return "arrow.down.right"
        case "no_detectable_change": return "arrow.right"
        default: return "hourglass"
        }
    }

    /// What the classification means, against the user's own typical error.
    /// An honest null reads as care, not as a failure.
    static func explanation(_ trend: StrengthTrend, unit: String) -> String {
        guard let typicalError = trend.typicalError, let slope = trend.slopePerDay else {
            return "We need a few more sessions before we can tell. "
                + "Day-to-day strength varies by several percent, so we wait for enough sessions "
                + "over enough weeks to separate a real change from noise. \(sessions(trend.observations)) so far."
        }
        let noise = "±\(Bodyweight.formatted(typicalError)) \(unit)"
        let rate = weeklyRate(slope, unit: unit)
        switch trend.classification {
        case "confirmed_improving", "confirmed_declining":
            return "Trending \(rate) — well beyond your typical session-to-session variation of \(noise)."
        case "probably_improving", "probably_declining":
            return "Trending \(rate) — larger than your typical variation of \(noise), but not yet by enough to be sure."
        default:
            return "Any movement is within your typical session-to-session variation of \(noise), so there's no real change to report."
        }
    }

    /// The fitted slope as a weekly rate, e.g. "+1.2 lb/week".
    static func weeklyRate(_ slopePerDay: Double, unit: String) -> String {
        let weekly = slopePerDay * 7
        let text = Bodyweight.formatted(abs(weekly))
        let sign = text == "0" ? "" : (weekly > 0 ? "+" : "−")
        return "\(sign)\(text) \(unit)/week"
    }

    /// "Based on 14 qualifying sets across 8 sessions".
    static func basis(_ movement: MovementTrend) -> String {
        let sets = movement.qualifyingSets == 1 ? "1 qualifying set" : "\(movement.qualifyingSets) qualifying sets"
        return "Based on \(sets) across \(sessions(movement.trend.observations).lowercased())"
    }

    static func title(_ movement: MovementTrend) -> String {
        switch movement.side {
        case "left": return "\(movement.movementName) (left)"
        case "right": return "\(movement.movementName) (right)"
        default: return movement.movementName
        }
    }

    /// Analysed trends first, each group by name.
    static func sorted(_ trends: [MovementTrend]) -> [MovementTrend] {
        trends.sorted { a, b in
            let aReady = a.trend.classification != notEnoughData
            let bReady = b.trend.classification != notEnoughData
            if aReady != bReady { return aReady }
            return title(a).localizedCaseInsensitiveCompare(title(b)) == .orderedAscending
        }
    }

    /// The trend chart's plot height. At accessibility sizes the axis labels
    /// grow several-fold, so a fixed plot leaves a thin strip whose labels
    /// stack on top of each other (#2274); it grows with them instead.
    static func chartPlotHeight(at size: DynamicTypeSize) -> CGFloat {
        size.isAccessibilitySize ? 320 : 160
    }

    /// Fewer y-axis labels at accessibility sizes, so each keeps its own line.
    static func chartYAxisTickCount(at size: DynamicTypeSize) -> Int {
        size.isAccessibilitySize ? 3 : 4
    }

    /// Fewer date labels at accessibility sizes, where four don't fit across.
    static func chartXAxisTickCount(at size: DynamicTypeSize) -> Int {
        size.isAccessibilitySize ? 2 : 4
    }

    /// The legend's two entries side by side truncate at accessibility sizes
    /// ("e1RM tr…"), so they stack, each on its own wrapping line.
    static func chartLegendStacks(at size: DynamicTypeSize) -> Bool {
        size.isAccessibilitySize
    }

    private static func sessions(_ n: Int) -> String {
        n == 1 ? "1 session" : "\(n) sessions"
    }
}

/// Bodyweight drawn over an e1RM chart on its own trailing axis: readings are
/// mapped linearly into the e1RM axis's range so a small movement's band is not
/// flattened by a much larger bodyweight, and the axis labels map back.
struct BodyweightOverlay: Equatable {
    struct Point: Equatable {
        let date: Date
        let weight: Double
    }

    let points: [Point]
    let e1rmRange: ClosedRange<Double>
    let weightRange: ClosedRange<Double>

    /// Readings within the band's dates, in `unit`; nil without any.
    init?(entries: [BodyweightEntry], from start: Date, to end: Date, unit: String, e1rmRange: ClosedRange<Double>) {
        let points = entries.compactMap { entry -> Point? in
            guard let date = entry.measuredDate, date >= start, date <= end else { return nil }
            return Point(date: date, weight: Bodyweight.value(entry, unit: unit))
        }.sorted { $0.date < $1.date }
        guard let lo = points.map(\.weight).min(), let hi = points.map(\.weight).max() else { return nil }
        // A flat or single reading still needs a span to map; centre it.
        let pad = max((hi - lo) * 0.1, 1)
        self.points = points
        self.e1rmRange = e1rmRange
        self.weightRange = (lo - pad)...(hi + pad)
    }

    /// A bodyweight as a position on the e1RM axis.
    func position(_ weight: Double) -> Double {
        let t = (weight - weightRange.lowerBound) / (weightRange.upperBound - weightRange.lowerBound)
        return e1rmRange.lowerBound + t * (e1rmRange.upperBound - e1rmRange.lowerBound)
    }

    /// A position on the e1RM axis as a bodyweight, for the trailing labels.
    func weight(at position: Double) -> Double {
        let t = (position - e1rmRange.lowerBound) / (e1rmRange.upperBound - e1rmRange.lowerBound)
        return weightRange.lowerBound + t * (weightRange.upperBound - weightRange.lowerBound)
    }
}

extension StrengthTrend {
    /// The e1RM axis range: the whole band with a little headroom.
    var chartRange: ClosedRange<Double>? {
        guard let band, let lo = band.map(\.lower).min(), let hi = band.map(\.upper).max() else { return nil }
        let pad = max((hi - lo) * 0.1, 1)
        return (lo - pad)...(hi + pad)
    }
}
