import Foundation

/// One scale reading (ADR 031 Task 8). `weight` is in `unit`, the weight-unit
/// preference when it was entered; the app always displays it converted to the
/// current preference, so changing the preference never rewrites history.
struct BodyweightEntry: Identifiable, Codable, Equatable {
    let id: String
    let weight: Double
    let unit: String
    let measuredAt: String

    enum CodingKeys: String, CodingKey {
        case id, weight, unit
        case measuredAt = "measured_at"
    }

    var measuredDate: Date? { ServerDate.parse(measuredAt) }
}

struct BodyweightRequest: Encodable {
    let weight: Double
    let unit: String
    let measuredAt: Date

    enum CodingKeys: String, CodingKey {
        case weight, unit
        case measuredAt = "measured_at"
    }

    private static let formatter: ISO8601DateFormatter = {
        let f = ISO8601DateFormatter()
        f.formatOptions = [.withInternetDateTime]
        return f
    }()

    func encode(to encoder: Encoder) throws {
        var container = encoder.container(keyedBy: CodingKeys.self)
        try container.encode(weight, forKey: .weight)
        try container.encode(unit, forKey: .unit)
        try container.encode(Self.formatter.string(from: measuredAt), forKey: .measuredAt)
    }
}

enum Bodyweight {
    static func value(_ entry: BodyweightEntry, unit: String) -> Double {
        PrescribedTarget.convert(entry.weight, from: entry.unit, to: unit)
    }

    /// "180.5 lb", "80 kg": one decimal at most, in the preferred unit.
    static func label(_ entry: BodyweightEntry, unit: String) -> String {
        "\(formatted(value(entry, unit: unit))) \(unit)"
    }

    static func formatted(_ weight: Double) -> String {
        let text = String(format: "%.1f", weight)
        return text.hasSuffix(".0") ? String(text.dropLast(2)) : text
    }

    /// A positive weight from the text field, accepting a decimal comma.
    static func parse(_ text: String) -> Double? {
        let normalized = text.trimmingCharacters(in: .whitespaces).replacingOccurrences(of: ",", with: ".")
        guard let weight = Double(normalized), weight > 0 else { return nil }
        return weight
    }
}

/// The weekly Home prompt. It shows only when nothing has been logged and the
/// prompt has not been dismissed within the last seven days; it never blocks.
enum BodyweightPrompt {
    static let interval: TimeInterval = 7 * 24 * 60 * 60

    /// @AppStorage key holding the last dismissal as seconds since 1970 (0 = never).
    static let dismissedAtKey = "bodyweightPromptDismissedAt"

    static func shouldShow(lastMeasuredAt: Date?, dismissedAt: Date?, now: Date = Date()) -> Bool {
        for date in [lastMeasuredAt, dismissedAt].compactMap({ $0 }) where now.timeIntervalSince(date) < interval {
            return false
        }
        return true
    }

    static func storedValue(for date: Date) -> Double {
        date.timeIntervalSince1970
    }

    static func date(fromStored value: Double) -> Date? {
        value > 0 ? Date(timeIntervalSince1970: value) : nil
    }
}
