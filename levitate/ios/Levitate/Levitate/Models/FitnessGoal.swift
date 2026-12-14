import Foundation

struct FitnessGoal: Identifiable, Codable {
    let id: String
    let title: String
    let category: String
    let targetDate: Date       // decoded from "YYYY-MM-DD" target_date
    let notes: String?
    let status: String         // "active" | "completed" | "abandoned"

    private enum CodingKeys: String, CodingKey {
        case id, title, category, notes, status
        case targetDate = "target_date"
    }

    init(from decoder: Decoder) throws {
        let c  = try decoder.container(keyedBy: CodingKeys.self)
        id     = try c.decode(String.self, forKey: .id)
        title  = try c.decode(String.self, forKey: .title)
        category = try c.decode(String.self, forKey: .category)
        notes  = try c.decodeIfPresent(String.self, forKey: .notes)
        status = try c.decode(String.self, forKey: .status)
        let raw = try c.decode(String.self, forKey: .targetDate)
        guard let date = FitnessGoal.ymdFormatter().date(from: raw) else {
            throw DecodingError.dataCorruptedError(forKey: .targetDate, in: c,
                debugDescription: "Expected YYYY-MM-DD, got \(raw)")
        }
        targetDate = date
    }

    func encode(to encoder: Encoder) throws {
        var c = encoder.container(keyedBy: CodingKeys.self)
        try c.encode(id, forKey: .id)
        try c.encode(title, forKey: .title)
        try c.encode(category, forKey: .category)
        try c.encodeIfPresent(notes, forKey: .notes)
        try c.encode(status, forKey: .status)
        try c.encode(FitnessGoal.ymdFormatter().string(from: targetDate), forKey: .targetDate)
    }

    /// `target_date` is a calendar day, so it is read and written in the
    /// device's time zone: midnight local, which is what `GoalRow` and the
    /// DatePicker compare against. Decoding it as UTC midnight put every goal
    /// a day early west of UTC (#2938).
    static func ymdFormatter(timeZone: TimeZone = .current) -> DateFormatter {
        let f = DateFormatter()
        f.dateFormat = "yyyy-MM-dd"
        f.locale = Locale(identifier: "en_US_POSIX")
        f.timeZone = timeZone
        return f
    }
}
