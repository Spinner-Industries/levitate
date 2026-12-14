import Foundation
import AuthKit

/// One week of the Progress overview's sparkline (#2373). `start` is the
/// week's first day at UTC midnight, as `ReportFormat.parseDay` reads it.
struct ProgressWeek: Identifiable, Equatable {
    let start: Date
    let sessions: Int
    let volume: Double

    var id: Date { start }
}

/// A record on the overview, its value already in the display unit.
struct RecentRecord: Identifiable, Equatable {
    let id: String
    let exercise: String
    let label: String
    let value: String
    let achievedAt: Date
}

/// A bodyweight reading converted to the display unit.
struct BodyweightPoint: Identifiable, Equatable {
    let id: String
    let date: Date
    let weight: Double
}

/// Everything the Progress tab's overview shows.
struct ProgressOverviewData: Equatable {
    /// Oldest first; the last is this week.
    var weeks: [ProgressWeek]
    var volumeUnit: String
    var records: [RecentRecord]
    /// Oldest first, in `volumeUnit`.
    var bodyweight: [BodyweightPoint]

    var thisWeek: ProgressWeek? { weeks.last }
    var lastWeek: ProgressWeek? { weeks.count > 1 ? weeks[weeks.count - 2] : nil }

    /// A new account: nothing logged in the window, no record, no weigh-in.
    var isEmpty: Bool {
        weeks.allSatisfy { $0.sessions == 0 } && records.isEmpty && bodyweight.isEmpty
    }

    static let empty = ProgressOverviewData(weeks: [], volumeUnit: "lb", records: [], bodyweight: [])
}

enum ProgressOverview {
    static let recentRecordLimit = 3
    static let windowWeeks = 12

    /// The last twelve full weeks and this one, by session, in `weightUnit`.
    @MainActor
    static func query(weightUnit: String, weekStart: ReportWeekStart, timeZone: TimeZone = .current, now: Date = Date()) -> HistoryReportQuery {
        let settings = ReportSettings(range: .last12Weeks, bucket: .week, dimension: .session, metric: .volume, weekStart: weekStart)
        return ReportsViewModel.query(settings: settings, unit: weightUnit, timeZone: timeZone, now: now)
    }

    /// Loads the report, the records and the weigh-ins together; any failure
    /// fails the overview, so a network error never reads as a new account.
    @MainActor
    static func fetch(weightUnit: String, weekStart: ReportWeekStart) async throws -> ProgressOverviewData {
        let api = APIClient.shared
        async let report = api.fetchHistoryReport(query(weightUnit: weightUnit, weekStart: weekStart))
        async let records = api.fetchRecords(workoutId: nil)
        async let bodyweight = api.listBodyweight()
        return make(report: try await report, records: try await records, bodyweight: try await bodyweight,
                    weightUnit: weightUnit)
    }

    @MainActor
    static func make(report: HistoryReport, records: [ExerciseRecords], bodyweight entries: [BodyweightEntry],
                     weightUnit: String, now: Date = Date()) -> ProgressOverviewData {
        ProgressOverviewData(
            weeks: weeks(report),
            volumeUnit: report.unit,
            records: recentRecords(RecordsAndBadgesModel.rows(records, weightUnit: weightUnit), limit: recentRecordLimit),
            bodyweight: bodyweight(entries, unit: weightUnit, now: now)
        )
    }

    /// One week per report bucket, in bucket order; a week with no total is zero.
    static func weeks(_ report: HistoryReport) -> [ProgressWeek] {
        var sessions: [String: Int] = [:]
        var volume: [String: Double] = [:]
        for total in report.totals {
            sessions[total.bucket, default: 0] += total.metrics.sessions
            volume[total.bucket, default: 0] += total.metrics.volume
        }
        return report.buckets.compactMap { bucket in
            guard let start = ReportFormat.parseDay(bucket.start) else { return nil }
            return ProgressWeek(start: start, sessions: sessions[bucket.start] ?? 0, volume: volume[bucket.start] ?? 0)
        }
    }

    /// The newest dated records across every exercise.
    static func recentRecords(_ rows: [RecordRow], limit: Int) -> [RecentRecord] {
        rows.flatMap { row in
            row.lines.compactMap { line -> RecentRecord? in
                guard let date = line.achievedAt else { return nil }
                return RecentRecord(id: "\(row.historyKey):\(line.label)", exercise: row.name,
                                    label: line.label, value: line.value, achievedAt: date)
            }
        }
        .sorted { $0.achievedAt > $1.achievedAt }
        .prefix(limit)
        .map { $0 }
    }

    /// The weigh-ins of the last `windowWeeks` weeks, oldest first, in `unit`.
    static func bodyweight(_ entries: [BodyweightEntry], unit: String, now: Date = Date()) -> [BodyweightPoint] {
        let since = now.addingTimeInterval(-Double(windowWeeks) * 7 * 24 * 60 * 60)
        return entries.compactMap { entry -> BodyweightPoint? in
            guard let date = entry.measuredDate, date >= since else { return nil }
            return BodyweightPoint(id: entry.id, date: date, weight: Bodyweight.value(entry, unit: unit))
        }
        .sorted { $0.date < $1.date }
    }

    /// Latest minus first over the window; nil with fewer than two readings.
    static func bodyweightChange(_ points: [BodyweightPoint]) -> Double? {
        guard points.count > 1, let first = points.first, let last = points.last else { return nil }
        return ((last.weight - first.weight) * 10).rounded() / 10
    }

    static func bodyweightChangeText(_ change: Double, unit: String) -> String {
        if change == 0 { return "No change" }
        return "\(change > 0 ? "+" : "−")\(Bodyweight.formatted(abs(change))) \(unit)"
    }

    /// This week against last as a fraction (0.5 is half as much again);
    /// nil when last week had none to compare with.
    static func volumeChange(this: Double, last: Double) -> Double? {
        guard last > 0 else { return nil }
        return (this - last) / last
    }

    static func volumeText(_ volume: Double, unit: String) -> String {
        ReportFormat.value(volume, metric: .volume, unit: unit)
    }
}

// MARK: - UI test fixtures

extension ProgressOverviewData {
    /// Two weeks of training, two records and three weigh-ins, under
    /// --ui-testing-progress.
    static var uiTestFixture: ProgressOverviewData {
        let day: TimeInterval = 24 * 60 * 60
        let thisWeek = Calendar.current.dateInterval(of: .weekOfYear, for: Date())?.start ?? Date()
        let weeks = (0..<13).map { i -> ProgressWeek in
            let start = thisWeek.addingTimeInterval(-Double(12 - i) * 7 * day)
            return ProgressWeek(start: start, sessions: (i + 1) % 4 == 0 ? 0 : 3, volume: (i + 1) % 4 == 0 ? 0 : Double(8_000 + i * 400))
        }
        return ProgressOverviewData(
            weeks: weeks,
            volumeUnit: "lb",
            records: [
                RecentRecord(id: "squat:Max weight", exercise: "Back Squat", label: "Max weight", value: "275 lb",
                             achievedAt: Date().addingTimeInterval(-2 * day)),
                RecentRecord(id: "bench:Est. 1RM", exercise: "Bench Press", label: "Est. 1RM", value: "205 lb",
                             achievedAt: Date().addingTimeInterval(-9 * day)),
            ],
            bodyweight: [
                BodyweightPoint(id: "a", date: Date().addingTimeInterval(-60 * day), weight: 184),
                BodyweightPoint(id: "b", date: Date().addingTimeInterval(-30 * day), weight: 182.5),
                BodyweightPoint(id: "c", date: Date().addingTimeInterval(-2 * day), weight: 181),
            ]
        )
    }
}
