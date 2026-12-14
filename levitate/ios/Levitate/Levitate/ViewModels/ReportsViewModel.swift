import AuthKit
import Foundation
import Combine

/// The Reports screen (ADR 047): turns the persisted settings into a query and
/// loads the report. Online-only; nothing is cached.
@MainActor
final class ReportsViewModel: ObservableObject {
    enum Phase: Equatable {
        case loading
        case loaded(HistoryReport)
        /// No sessions in the range.
        case empty
        case failed(String)
    }

    @Published private(set) var phase: Phase = .loading
    /// A request is in flight; a loaded report stays on screen meanwhile.
    @Published private(set) var isLoading = false

    /// Bumped by every load so a slow, superseded response is dropped.
    private var generation = 0
    private let fetch: (HistoryReportQuery) async throws -> HistoryReport

    init(fetch: @escaping (HistoryReportQuery) async throws -> HistoryReport = { try await APIClient.shared.fetchHistoryReport($0) }) {
        self.fetch = fetch
    }

    func load(_ query: HistoryReportQuery) async {
        generation += 1
        let current = generation
        if case .loaded = phase {} else { phase = .loading }
        isLoading = true
        defer { if current == generation { isLoading = false } }
        do {
            let report = try await fetch(query)
            guard current == generation else { return }
            phase = report.summary.metrics.sessions == 0 ? .empty : .loaded(report)
        } catch {
            guard current == generation, !(error is CancellationError) else { return }
            phase = .failed("Couldn't load the report. Check your connection and try again.")
        }
    }

    // MARK: - Query building

    /// The server's limits (ADR 047); a custom range is clamped to them rather
    /// than sent to be refused.
    static let maxRangeYears = 2
    static let maxDayBuckets = 400

    /// Presets end today and start at the beginning of the week or month that
    /// many full periods back, so the first bucket is never partial. Dates are
    /// local to `timeZone`.
    static func query(settings: ReportSettings, unit: String, timeZone: TimeZone, now: Date = Date()) -> HistoryReportQuery {
        var calendar = Calendar(identifier: .gregorian)
        calendar.timeZone = timeZone
        calendar.firstWeekday = settings.weekStart == .sunday ? 1 : 2
        let today = calendar.startOfDay(for: now)

        var from: Date
        var to = today
        switch settings.range {
        case .last4Weeks, .last12Weeks:
            let weeks = settings.range == .last4Weeks ? 4 : 12
            let weekStart = calendar.dateInterval(of: .weekOfYear, for: today)!.start
            from = calendar.date(byAdding: .day, value: -7 * weeks, to: weekStart)!
        case .last6Months, .last12Months:
            let months = settings.range == .last6Months ? 6 : 12
            let monthStart = calendar.dateInterval(of: .month, for: today)!.start
            from = calendar.date(byAdding: .month, value: -months, to: monthStart)!
        case .custom:
            to = min(calendar.startOfDay(for: settings.customTo), today)
            from = min(calendar.startOfDay(for: settings.customFrom), to)
            from = max(from, calendar.date(byAdding: .year, value: -maxRangeYears, to: to)!)
        }
        if settings.bucket == .day {
            from = max(from, calendar.date(byAdding: .day, value: -(maxDayBuckets - 1), to: to)!)
        }

        let formatter = DateFormatter()
        formatter.calendar = calendar
        formatter.timeZone = timeZone
        formatter.locale = Locale(identifier: "en_US_POSIX")
        formatter.dateFormat = "yyyy-MM-dd"
        return HistoryReportQuery(
            from: formatter.string(from: from), to: formatter.string(from: to),
            bucket: settings.bucket, dimension: settings.dimension, tz: timeZone.identifier,
            weekStart: settings.weekStart, unit: unit
        )
    }

    /// Distinct items is a count of series, and the Sessions dimension has one.
    static func availableMetrics(for dimension: ReportDimension) -> [ReportMetric] {
        ReportMetric.allCases.filter { dimension != .session || $0 != .distinct }
    }

    static func effectiveMetric(_ metric: ReportMetric, dimension: ReportDimension) -> ReportMetric {
        availableMetrics(for: dimension).contains(metric) ? metric : .sessions
    }

    /// The next larger preset for "Widen range", or nil at the largest.
    static func widened(_ range: ReportRangePreset) -> ReportRangePreset? {
        switch range {
        case .last4Weeks: return .last12Weeks
        case .last12Weeks: return .last6Months
        case .last6Months, .custom: return .last12Months
        case .last12Months: return nil
        }
    }
}
