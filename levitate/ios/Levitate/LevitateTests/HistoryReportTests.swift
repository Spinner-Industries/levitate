import XCTest
import Foundation
@testable import Levitate

/// ADR 047: the Reports screen's query building, chart series collapse,
/// decoding and formatting.
@MainActor
final class HistoryReportTests: XCTestCase {

    private let losAngeles = TimeZone(identifier: "America/Los_Angeles")!

    /// 2026-10-22 (a Thursday) at 18:00 in Los Angeles; already the 23rd in UTC.
    private let now = ISO8601DateFormatter().date(from: "2026-10-23T01:00:00Z")!

    private func date(_ s: String) -> Date {
        ISO8601DateFormatter().date(from: s + "T12:00:00-07:00")!
    }

    private func query(_ settings: ReportSettings = ReportSettings(), unit: String = "lb") -> HistoryReportQuery {
        ReportsViewModel.query(settings: settings, unit: unit, timeZone: losAngeles, now: now)
    }

    // MARK: - Query building

    func testDefaultsAreSessionsPerWeekOverLastFourWeeksAndCurrent() {
        let q = query()
        XCTAssertEqual(q.from, "2026-09-21") // the Monday four full weeks before this one
        XCTAssertEqual(q.to, "2026-10-22")   // today in the device's zone, not UTC
        XCTAssertEqual(q.bucket, .week)
        XCTAssertEqual(q.dimension, .session)
        XCTAssertEqual(q.weekStart, .monday)
        XCTAssertEqual(q.tz, "America/Los_Angeles")
        XCTAssertEqual(q.unit, "lb")
        XCTAssertEqual(ReportSettings().metric, .sessions)
        XCTAssertEqual(ReportSettings().range, .last4Weeks)
    }

    func testPathEncodesEveryParameter() {
        var settings = ReportSettings()
        settings.dimension = .bodyArea
        settings.bucket = .month
        let path = query(settings, unit: "kg").path
        XCTAssertTrue(path.hasPrefix("/reports/history?"))
        let items = URLComponents(string: path)!.queryItems!
        let byName = Dictionary(uniqueKeysWithValues: items.map { ($0.name, $0.value!) })
        XCTAssertEqual(byName, [
            "from": "2026-09-21", "to": "2026-10-22", "bucket": "month", "dimension": "body_area",
            "tz": "America/Los_Angeles", "week_start": "monday", "unit": "kg",
        ])
    }

    func testSundayWeekStartMovesTheRangeStart() {
        var settings = ReportSettings()
        settings.weekStart = .sunday
        let q = query(settings)
        XCTAssertEqual(q.from, "2026-09-20")
        XCTAssertEqual(q.weekStart, .sunday)
    }

    func testPresetRanges() {
        var settings = ReportSettings()
        settings.range = .last12Weeks
        XCTAssertEqual(query(settings).from, "2026-07-27")
        settings.range = .last6Months
        XCTAssertEqual(query(settings).from, "2026-04-01")
        settings.range = .last12Months
        XCTAssertEqual(query(settings).from, "2025-10-01")
    }

    func testCustomRangeIsUsedAsGiven() {
        var settings = ReportSettings()
        settings.range = .custom
        settings.customFrom = date("2026-03-02")
        settings.customTo = date("2026-03-29")
        XCTAssertEqual(query(settings).from, "2026-03-02")
        XCTAssertEqual(query(settings).to, "2026-03-29")
    }

    func testCustomRangeClampsTheFutureAndAReversedRange() {
        var settings = ReportSettings()
        settings.range = .custom
        settings.customFrom = date("2026-12-01")
        settings.customTo = date("2027-01-15")
        XCTAssertEqual(query(settings).to, "2026-10-22")
        XCTAssertEqual(query(settings).from, "2026-10-22")
    }

    func testCustomRangeClampsToTwoYears() {
        var settings = ReportSettings()
        settings.range = .custom
        settings.customFrom = date("2020-01-01")
        settings.customTo = date("2026-06-30")
        XCTAssertEqual(query(settings).from, "2024-06-30")
        XCTAssertEqual(query(settings).to, "2026-06-30")
    }

    func testCustomRangeClampsDayBucketsTo400Days() {
        var settings = ReportSettings()
        settings.range = .custom
        settings.bucket = .day
        settings.customFrom = date("2025-01-01")
        settings.customTo = date("2026-06-30")
        XCTAssertEqual(query(settings).from, "2025-05-27") // 400 days ending 2026-06-30
    }

    func testDistinctIsUnavailableForTheSessionsDimension() {
        XCTAssertFalse(ReportsViewModel.availableMetrics(for: .session).contains(.distinct))
        XCTAssertTrue(ReportsViewModel.availableMetrics(for: .movement).contains(.distinct))
        XCTAssertEqual(ReportsViewModel.effectiveMetric(.distinct, dimension: .session), .sessions)
        XCTAssertEqual(ReportsViewModel.effectiveMetric(.distinct, dimension: .exercise), .distinct)
        XCTAssertEqual(ReportsViewModel.effectiveMetric(.volume, dimension: .session), .volume)
    }

    func testWidenRangeStepsUpToTwelveMonths() {
        XCTAssertEqual(ReportsViewModel.widened(.last4Weeks), .last12Weeks)
        XCTAssertEqual(ReportsViewModel.widened(.last12Weeks), .last6Months)
        XCTAssertEqual(ReportsViewModel.widened(.last6Months), .last12Months)
        XCTAssertEqual(ReportsViewModel.widened(.custom), .last12Months)
        XCTAssertNil(ReportsViewModel.widened(.last12Months))
    }

    // MARK: - Decoding

    private let reportJSON = """
    {"from":"2026-09-21","to":"2026-10-04","bucket":"week","dimension":"body_area","tz":"UTC",
     "week_start":"monday","unit":"lb","notes":"Counts once in each.",
     "buckets":[{"start":"2026-09-21","end":"2026-09-27"},{"start":"2026-09-28","end":"2026-10-04"}],
     "series":[{"key":"area:Chest","name":"Chest","values":[
        {"bucket":"2026-09-21","sessions":1,"sets":4,"reps":32,"volume":5000.5,"duration_seconds":0,"distance_m":0},
        {"bucket":"2026-09-28","sessions":0,"sets":0,"reps":0,"volume":0,"duration_seconds":0,"distance_m":0}]}],
     "totals":[{"bucket":"2026-09-21","sessions":1,"sets":4,"reps":32,"volume":5000.5,"duration_seconds":3600,"distance_m":0,"distinct":1},
               {"bucket":"2026-09-28","sessions":0,"sets":0,"reps":0,"volume":0,"duration_seconds":0,"distance_m":0,"distinct":0}],
     "summary":{"sessions":1,"sets":4,"reps":32,"volume":5000.5,"duration_seconds":3600,"distance_m":0,
                "training_days":1,"longest_streak_buckets":1,"avg_session_rpe":null,"session_rpe_count":0,
                "avg_readiness":{"sleep":3.5,"soreness":null,"energy":null},
                "readiness_counts":{"sleep":2,"soreness":0,"energy":0},
                "scheduled":3,"completed_scheduled":2,
                "previous":{"sessions":2,"sets":6,"reps":40,"volume":4000,"duration_seconds":5000,"distance_m":0}}}
    """

    func testDecodesTheReport() throws {
        let r = try JSONDecoder().decode(HistoryReport.self, from: Data(reportJSON.utf8))
        XCTAssertEqual(r.weekStart, "monday")
        XCTAssertEqual(r.notes, "Counts once in each.")
        XCTAssertEqual(r.buckets.map(\.start), ["2026-09-21", "2026-09-28"])
        XCTAssertEqual(r.series[0].values[0].bucket, "2026-09-21")
        XCTAssertEqual(r.series[0].values[0].metrics.volume, 5000.5)
        XCTAssertEqual(r.totals[0].distinct, 1)
        XCTAssertEqual(r.totals[0].metrics.durationSeconds, 3600)
        XCTAssertEqual(r.summary.metrics.sessions, 1)
        XCTAssertNil(r.summary.avgSessionRPE)
        XCTAssertEqual(r.summary.avgReadiness.sleep, 3.5)
        XCTAssertEqual(r.summary.readinessCounts.sleep, 2)
        XCTAssertEqual(r.summary.completedScheduled, 2)
        XCTAssertEqual(r.summary.previous.sets, 6)
    }

    // MARK: - Top eight + Other

    private func metrics(sets: Int, sessions: Int = 1) -> ReportMetrics {
        ReportMetrics(sessions: sessions, sets: sets, reps: sets * 8, volume: Double(sets) * 100, durationSeconds: 0, distanceM: 0)
    }

    private func report(seriesCount: Int, dimension: String = "movement", names: [String]? = nil) -> HistoryReport {
        let buckets = [ReportBucketRange(start: "2026-09-21", end: "2026-09-27"), ReportBucketRange(start: "2026-09-28", end: "2026-10-04")]
        let series = (0..<seriesCount).map { i in
            ReportSeries(key: "movement:\(i)", name: names?[i] ?? "Movement \(i)", values: [
                ReportValue(bucket: "2026-09-21", metrics: metrics(sets: seriesCount - i)),
                ReportValue(bucket: "2026-09-28", metrics: metrics(sets: 1)),
            ])
        }
        let zero = ReportMetrics(sessions: 0, sets: 0, reps: 0, volume: 0, durationSeconds: 0, distanceM: 0)
        return HistoryReport(
            from: "2026-09-21", to: "2026-10-04", bucket: "week", dimension: dimension, tz: "UTC",
            weekStart: "monday", unit: "lb", notes: nil, buckets: buckets, series: series,
            totals: buckets.map { ReportTotal(bucket: $0.start, metrics: zero, distinct: seriesCount) },
            summary: ReportSummary(metrics: zero, trainingDays: 0, longestStreakBuckets: 0, avgSessionRPE: nil,
                                   sessionRPECount: 0, avgReadiness: ReportReadiness(sleep: nil, soreness: nil, energy: nil),
                                   readinessCounts: ReportReadinessCounts(sleep: 0, soreness: 0, energy: 0),
                                   scheduled: 0, completedScheduled: 0, previous: zero)
        )
    }

    func testEightOrFewerSeriesAreChartedAsIs() {
        let chart = ReportChart.series(report(seriesCount: 8), metric: .sets)
        XCTAssertEqual(chart.count, 8)
        XCTAssertFalse(chart.contains { $0.isOther })
        XCTAssertEqual(chart.map(\.colorSlot), Array(0..<8))
    }

    func testTheTailCollapsesIntoOther() {
        let chart = ReportChart.series(report(seriesCount: 11), metric: .sets)
        XCTAssertEqual(chart.count, 9)
        XCTAssertEqual(chart.prefix(8).map(\.id), (0..<8).map { "movement:\($0)" })
        let other = chart[8]
        XCTAssertTrue(other.isOther)
        XCTAssertEqual(other.label, "Other")
        XCTAssertNil(other.colorSlot)
        // Series 8, 9 and 10 had 3, 2 and 1 sets in the first week and 1 each in the second.
        XCTAssertEqual(other.values, [6, 3])
    }

    func testOtherFollowsTheChosenMetric() {
        let chart = ReportChart.series(report(seriesCount: 10), metric: .volume)
        XCTAssertEqual(chart.last?.values, [300, 200])
    }

    func testDistinctChartsPresencePerSeries() {
        let chart = ReportChart.series(report(seriesCount: 9), metric: .distinct)
        XCTAssertEqual(chart[0].values, [1, 1])
        XCTAssertEqual(chart.last?.values, [1, 1]) // one tail series, present in both weeks
    }

    func testDuplicateNamesGetDistinctLabels() {
        let chart = ReportChart.series(report(seriesCount: 3, names: ["Push", "Push", "Pull"]), metric: .sets)
        XCTAssertEqual(chart.map(\.label), ["Push", "Push (2)", "Pull"])
    }

    func testSessionsDimensionChartsOneSeries() {
        var r = report(seriesCount: 1, dimension: "session")
        r = HistoryReport(from: r.from, to: r.to, bucket: r.bucket, dimension: "session", tz: r.tz, weekStart: r.weekStart,
                          unit: r.unit, notes: nil, buckets: r.buckets,
                          series: [ReportSeries(key: "all", name: "Sessions", values: r.series[0].values)],
                          totals: r.totals, summary: r.summary)
        let chart = ReportChart.series(r, metric: .sessions)
        XCTAssertEqual(chart.count, 1)
        XCTAssertEqual(chart[0].label, "Sessions")
        XCTAssertEqual(chart[0].values, [1, 1])
    }

    func testFewBucketsAreAllLabelled() {
        let starts = (1...5).map { "2026-10-0\($0)" }
        XCTAssertEqual(ReportChart.axisLabelBuckets(starts, maxLabels: 6), starts)
    }

    func testFourWeeksOfDaysAreThinnedEvenly() {
        let starts = (0..<29).map { "day\($0)" }
        let labelled = ReportChart.axisLabelBuckets(starts, maxLabels: 6)
        XCTAssertEqual(labelled, ["day0", "day5", "day10", "day15", "day20", "day25"])
    }

    func testLargerTextGetsFewerLabels() {
        let starts = (0..<29).map { "day\($0)" }
        let labelled = ReportChart.axisLabelBuckets(starts, maxLabels: 4)
        XCTAssertEqual(labelled, ["day0", "day8", "day16", "day24"])
    }

    func testThinningNeverLabelsTheLastBucket() {
        let starts = (0..<31).map { "day\($0)" }
        let labelled = ReportChart.axisLabelBuckets(starts, maxLabels: 6)
        XCTAssertEqual(labelled, ["day0", "day6", "day12", "day18", "day24"])
        XCTAssertEqual(ReportChart.axisLabelBuckets((0..<400).map { "d\($0)" }, maxLabels: 6).count, 6)
    }

    // MARK: - Loading

    private struct Offline: Error {}

    func testARangeWithoutSessionsIsEmpty() async {
        let model = ReportsViewModel { _ in self.report(seriesCount: 0) }
        await model.load(query())
        XCTAssertEqual(model.phase, .empty)
        XCTAssertFalse(model.isLoading)
    }

    func testAReportWithSessionsLoads() async throws {
        let decoded = try JSONDecoder().decode(HistoryReport.self, from: Data(reportJSON.utf8))
        var requested: HistoryReportQuery?
        let model = ReportsViewModel { q in requested = q; return decoded }
        await model.load(query())
        XCTAssertEqual(model.phase, .loaded(decoded))
        XCTAssertEqual(requested, query())
    }

    func testAFailedRequestSaysSo() async {
        let model = ReportsViewModel { _ in throw Offline() }
        await model.load(query())
        guard case .failed = model.phase else { return XCTFail("phase = \(model.phase), want failed") }
    }

    // MARK: - Formatting

    func testBucketLabelsFollowTheBucketSize() {
        XCTAssertEqual(ReportFormat.bucketLabel("2026-09-21", bucket: .week, showsYear: false), "Sep 21")
        XCTAssertEqual(ReportFormat.bucketLabel("2026-09-21", bucket: .day, showsYear: false), "Sep 21")
        XCTAssertEqual(ReportFormat.bucketLabel("2026-09-01", bucket: .month, showsYear: false), "Sep")
        XCTAssertEqual(ReportFormat.bucketLabel("2026-09-01", bucket: .month, showsYear: true), "Sep 2026")
    }

    func testValuesAreFormattedPerMetric() {
        XCTAssertEqual(ReportFormat.value(12800, metric: .volume, unit: "lb"), "12,800 lb")
        XCTAssertEqual(ReportFormat.value(10920, metric: .time, unit: "lb"), "3h 2m")
        XCTAssertEqual(ReportFormat.value(45, metric: .time, unit: "lb"), "45s")
        XCTAssertEqual(ReportFormat.value(1500, metric: .distance, unit: "lb"), "1.5 km")
        XCTAssertEqual(ReportFormat.value(400, metric: .distance, unit: "lb"), "400 m")
        XCTAssertEqual(ReportFormat.value(9, metric: .sets, unit: "lb"), "9")
    }

    func testDeltaAgainstThePreviousPeriod() {
        XCTAssertEqual(ReportFormat.delta(12, previous: 9), "+3")
        XCTAssertEqual(ReportFormat.delta(7, previous: 9), "−2")
        XCTAssertEqual(ReportFormat.delta(9, previous: 9), "No change")
        XCTAssertNil(ReportFormat.delta(0, previous: 0))
    }
}
