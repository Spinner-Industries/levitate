import Foundation

/// The per-bucket history report from `GET /reports/history` (ADR 047). Every
/// series has one value per bucket, empty buckets included, in bucket order.
struct HistoryReport: Decodable, Equatable {
    let from: String
    let to: String
    let bucket: String
    let dimension: String
    let tz: String
    let weekStart: String
    let unit: String
    /// A fixed footnote, sent with body-area reports (a set counts once in each area).
    let notes: String?
    let buckets: [ReportBucketRange]
    /// At most 25, ordered by total sets, most first.
    let series: [ReportSeries]
    let totals: [ReportTotal]
    let summary: ReportSummary

    enum CodingKeys: String, CodingKey {
        case from, to, bucket, dimension, tz, unit, notes, buckets, series, totals, summary
        case weekStart = "week_start"
    }
}

/// A bucket's inclusive local dates, clipped to the report's range.
struct ReportBucketRange: Decodable, Equatable {
    let start: String
    let end: String
}

/// Every metric, always; the client picks which to chart. Volume is in the
/// report's unit and distance in metres.
struct ReportMetrics: Decodable, Equatable {
    let sessions: Int
    let sets: Int
    let reps: Int
    let volume: Double
    let durationSeconds: Int
    let distanceM: Double

    enum CodingKeys: String, CodingKey {
        case sessions, sets, reps, volume
        case durationSeconds = "duration_seconds"
        case distanceM = "distance_m"
    }
}

struct ReportSeries: Decodable, Equatable {
    let key: String
    let name: String
    let values: [ReportValue]
}

struct ReportValue: Equatable {
    let bucket: String
    let metrics: ReportMetrics
}

extension ReportValue: Decodable {
    private enum CodingKeys: String, CodingKey { case bucket }

    init(from decoder: Decoder) throws {
        bucket = try decoder.container(keyedBy: CodingKeys.self).decode(String.self, forKey: .bucket)
        metrics = try ReportMetrics(from: decoder)
    }
}

/// A bucket's totals; `distinct` counts the series present in it.
struct ReportTotal: Equatable {
    let bucket: String
    let metrics: ReportMetrics
    let distinct: Int
}

extension ReportTotal: Decodable {
    private enum CodingKeys: String, CodingKey { case bucket, distinct }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        bucket = try c.decode(String.self, forKey: .bucket)
        distinct = try c.decode(Int.self, forKey: .distinct)
        metrics = try ReportMetrics(from: decoder)
    }
}

struct ReportReadiness: Decodable, Equatable {
    let sleep: Double?
    let soreness: Double?
    let energy: Double?
}

struct ReportReadinessCounts: Decodable, Equatable {
    let sleep: Int
    let soreness: Int
    let energy: Int
}

/// Range-wide figures. Averages are nil when no session recorded the input.
struct ReportSummary: Equatable {
    let metrics: ReportMetrics
    let trainingDays: Int
    let longestStreakBuckets: Int
    let avgSessionRPE: Double?
    let sessionRPECount: Int
    let avgReadiness: ReportReadiness
    let readinessCounts: ReportReadinessCounts
    let scheduled: Int
    let completedScheduled: Int
    /// The same totals for the equal-length range just before this one.
    let previous: ReportMetrics
}

extension ReportSummary: Decodable {
    private enum CodingKeys: String, CodingKey {
        case scheduled, previous
        case trainingDays = "training_days"
        case longestStreakBuckets = "longest_streak_buckets"
        case avgSessionRPE = "avg_session_rpe"
        case sessionRPECount = "session_rpe_count"
        case avgReadiness = "avg_readiness"
        case readinessCounts = "readiness_counts"
        case completedScheduled = "completed_scheduled"
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        metrics = try ReportMetrics(from: decoder)
        trainingDays = try c.decode(Int.self, forKey: .trainingDays)
        longestStreakBuckets = try c.decode(Int.self, forKey: .longestStreakBuckets)
        avgSessionRPE = try c.decodeIfPresent(Double.self, forKey: .avgSessionRPE)
        sessionRPECount = try c.decode(Int.self, forKey: .sessionRPECount)
        avgReadiness = try c.decode(ReportReadiness.self, forKey: .avgReadiness)
        readinessCounts = try c.decode(ReportReadinessCounts.self, forKey: .readinessCounts)
        scheduled = try c.decode(Int.self, forKey: .scheduled)
        completedScheduled = try c.decode(Int.self, forKey: .completedScheduled)
        previous = try c.decode(ReportMetrics.self, forKey: .previous)
    }
}

// MARK: - Options

enum ReportRangePreset: String, CaseIterable, Identifiable {
    case last4Weeks, last12Weeks, last6Months, last12Months, custom

    var id: String { rawValue }

    var title: String {
        switch self {
        case .last4Weeks: return "Last 4 weeks"
        case .last12Weeks: return "Last 12 weeks"
        case .last6Months: return "Last 6 months"
        case .last12Months: return "Last 12 months"
        case .custom: return "Custom"
        }
    }
}

enum ReportBucketSize: String, CaseIterable, Identifiable {
    case day, week, month

    var id: String { rawValue }
    var title: String { rawValue.capitalized }
}

enum ReportDimension: String, CaseIterable, Identifiable {
    case session, workout, exercise, movement
    case bodyArea = "body_area"
    case gym

    var id: String { rawValue }

    var title: String {
        switch self {
        case .session: return "Sessions"
        case .workout: return "Workouts"
        case .exercise: return "Exercises"
        case .movement: return "Movements"
        case .bodyArea: return "Body areas"
        case .gym: return "Gyms"
        }
    }
}

enum ReportMetric: String, CaseIterable, Identifiable {
    case sessions, sets, reps, volume, time, distance, distinct

    var id: String { rawValue }

    var title: String {
        switch self {
        case .sessions: return "Sessions"
        case .sets: return "Sets"
        case .reps: return "Reps"
        case .volume: return "Volume"
        case .time: return "Time"
        case .distance: return "Distance"
        case .distinct: return "Distinct items"
        }
    }

    /// The metric in one series value. For distinct items a series counts 1 in
    /// every bucket it appears in, so a bucket's stack adds up to its distinct count.
    func value(_ m: ReportMetrics) -> Double {
        switch self {
        case .sessions: return Double(m.sessions)
        case .sets: return Double(m.sets)
        case .reps: return Double(m.reps)
        case .volume: return m.volume
        case .time: return Double(m.durationSeconds)
        case .distance: return m.distanceM
        case .distinct: return m.sessions > 0 || m.sets > 0 ? 1 : 0
        }
    }

    func value(_ total: ReportTotal) -> Double {
        self == .distinct ? Double(total.distinct) : value(total.metrics)
    }
}

enum ReportWeekStart: String, CaseIterable, Identifiable {
    case monday, sunday

    var id: String { rawValue }
    var title: String { rawValue.capitalized }
}

/// The screen's persisted choices (`report.*` in UserDefaults).
struct ReportSettings: Equatable {
    var range: ReportRangePreset = .last4Weeks
    var bucket: ReportBucketSize = .week
    var dimension: ReportDimension = .session
    var metric: ReportMetric = .sessions
    var weekStart: ReportWeekStart = .monday
    var customFrom: Date = Date().addingTimeInterval(-28 * 24 * 60 * 60)
    var customTo: Date = Date()
}

/// One request to `GET /reports/history`; from and to are local dates.
struct HistoryReportQuery: Equatable {
    let from: String
    let to: String
    let bucket: ReportBucketSize
    let dimension: ReportDimension
    let tz: String
    let weekStart: ReportWeekStart
    let unit: String

    var path: String { "/reports/history?" + encoded(reportItems) }

    /// The same report flattened to one row per bucket × series.
    var historyCSVPath: String { "/reports/history.csv?" + encoded(reportItems) }

    /// One row per logged set; only the range, zone and unit apply.
    var setsCSVPath: String { "/reports/sets.csv?" + encoded(rangeItems) }

    var historyCSVFilename: String { "levitate-report-\(from)-\(to).csv" }
    var setsCSVFilename: String { "levitate-sets-\(from)-\(to).csv" }

    private var rangeItems: [URLQueryItem] {
        [
            URLQueryItem(name: "from", value: from),
            URLQueryItem(name: "to", value: to),
            URLQueryItem(name: "tz", value: tz),
            URLQueryItem(name: "unit", value: unit),
        ]
    }

    private var reportItems: [URLQueryItem] {
        rangeItems + [
            URLQueryItem(name: "bucket", value: bucket.rawValue),
            URLQueryItem(name: "dimension", value: dimension.rawValue),
            URLQueryItem(name: "week_start", value: weekStart.rawValue),
        ]
    }

    private func encoded(_ items: [URLQueryItem]) -> String {
        var components = URLComponents()
        components.queryItems = items
        return components.percentEncodedQuery ?? ""
    }
}

// MARK: - Chart series

/// A series as charted: one of the top eight, or "Other" holding the rest.
struct ReportChartSeries: Identifiable, Equatable {
    let id: String
    /// Unique within the chart, so the legend never merges two series.
    let label: String
    /// One value per report bucket, in bucket order.
    let values: [Double]
    /// The categorical palette slot; nil for Other.
    let colorSlot: Int?

    var isOther: Bool { colorSlot == nil }
}

enum ReportChart {
    static let maxColoredSeries = 8
    static let otherKey = "__other__"

    /// The server's first eight series (it orders by sets) keep their own
    /// colour slot, in that order, whichever metric is shown; the tail is
    /// summed into Other.
    static func series(_ report: HistoryReport, metric: ReportMetric) -> [ReportChartSeries] {
        let buckets = report.buckets.map(\.start)
        func values(_ s: ReportSeries) -> [Double] {
            let byBucket = Dictionary(s.values.map { ($0.bucket, metric.value($0.metrics)) }, uniquingKeysWith: +)
            return buckets.map { byBucket[$0] ?? 0 }
        }

        var seen: [String: Int] = [:]
        var charted = report.series.prefix(maxColoredSeries).enumerated().map { i, s -> ReportChartSeries in
            seen[s.name, default: 0] += 1
            let n = seen[s.name]!
            return ReportChartSeries(id: s.key, label: n == 1 ? s.name : "\(s.name) (\(n))", values: values(s), colorSlot: i)
        }
        let tail = report.series.dropFirst(maxColoredSeries)
        if !tail.isEmpty {
            let summed = tail.map(values).reduce([Double](repeating: 0, count: buckets.count)) { zip($0, $1).map(+) }
            charted.append(ReportChartSeries(id: otherKey, label: "Other", values: summed, colorSlot: nil))
        }
        return charted
    }

    /// The buckets that get an x-axis label: at most `maxLabels`, evenly
    /// spaced from the first. When thinning, the last bucket goes unlabelled,
    /// since its label centred on a thin end bar runs past the chart's edge.
    static func axisLabelBuckets(_ starts: [String], maxLabels: Int) -> [String] {
        let stride = max(1, Int((Double(starts.count) / Double(max(1, maxLabels))).rounded(.up)))
        return starts.enumerated()
            .filter { $0.offset % stride == 0 && (stride == 1 || $0.offset < starts.count - 1) }
            .map(\.element)
    }
}

// MARK: - Formatting

enum ReportFormat {
    private static let dayParser: DateFormatter = {
        let f = DateFormatter()
        f.calendar = Calendar(identifier: .gregorian)
        f.locale = Locale(identifier: "en_US_POSIX")
        f.timeZone = TimeZone(identifier: "UTC")
        f.dateFormat = "yyyy-MM-dd"
        return f
    }()

    static func parseDay(_ s: String) -> Date? { dayParser.date(from: s) }

    private static func labelFormatter(_ template: String) -> DateFormatter {
        let f = DateFormatter()
        f.timeZone = TimeZone(identifier: "UTC")
        f.setLocalizedDateFormatFromTemplate(template)
        return f
    }

    private static let dayLabel = labelFormatter("MMMd")
    private static let monthLabel = labelFormatter("MMM")
    private static let monthYearLabel = labelFormatter("MMMyyyy")

    /// A bucket's axis and column label: its start day for days and weeks, its
    /// month for months (with the year when the range crosses one).
    static func bucketLabel(_ start: String, bucket: ReportBucketSize, showsYear: Bool) -> String {
        guard let date = parseDay(start) else { return start }
        switch bucket {
        case .day, .week: return dayLabel.string(from: date)
        case .month: return (showsYear ? monthYearLabel : monthLabel).string(from: date)
        }
    }

    static func value(_ v: Double, metric: ReportMetric, unit: String) -> String {
        switch metric {
        case .volume:
            return "\(Int(v.rounded()).formatted()) \(unit)"
        case .time:
            let seconds = Int(v)
            let h = seconds / 3600, m = (seconds % 3600) / 60
            if h == 0 && m == 0 { return "\(seconds)s" }
            return h > 0 ? "\(h)h \(m)m" : "\(m)m"
        case .distance:
            return v >= 1000
                ? "\((v / 1000).formatted(.number.precision(.fractionLength(0...1)))) km"
                : "\(Int(v.rounded())) m"
        case .sessions, .sets, .reps, .distinct:
            return Int(v.rounded()).formatted()
        }
    }

    /// The change from the previous period, or nil when neither had any.
    static func delta(_ current: Double, previous: Double) -> String? {
        if current == 0 && previous == 0 { return nil }
        let diff = Int((current - previous).rounded())
        if diff == 0 { return "No change" }
        return diff > 0 ? "+\(diff.formatted())" : "−\(abs(diff).formatted())"
    }
}
