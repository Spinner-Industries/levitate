import Foundation

/// Parses the API's RFC 3339 timestamps. Go omits the fractional part when it
/// is zero, so a formatter that requires fractional seconds silently drops
/// whole-second values; this accepts both forms.
enum ServerDate {
    private static let fractional: ISO8601DateFormatter = {
        let f = ISO8601DateFormatter()
        f.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
        return f
    }()

    private static let whole: ISO8601DateFormatter = {
        let f = ISO8601DateFormatter()
        f.formatOptions = [.withInternetDateTime]
        return f
    }()

    static func parse(_ value: String) -> Date? {
        fractional.date(from: value) ?? whole.date(from: value)
    }
}
