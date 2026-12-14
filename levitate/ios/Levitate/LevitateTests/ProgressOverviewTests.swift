import XCTest
import Foundation
@testable import Levitate

/// The Progress tab's overview (#2373): weekly sessions and volume from the
/// history report, the newest records, and the bodyweight trend.
@MainActor
final class ProgressOverviewTests: XCTestCase {

    private let zero = ReportMetrics(sessions: 0, sets: 0, reps: 0, volume: 0, durationSeconds: 0, distanceM: 0)

    private func metrics(sessions: Int, volume: Double) -> ReportMetrics {
        ReportMetrics(sessions: sessions, sets: sessions * 10, reps: 0, volume: volume, durationSeconds: 0, distanceM: 0)
    }

    /// Weekly buckets from 2026-10-05 to this week (2026-10-19), with totals
    /// only for the weeks given.
    private func report(totals: [String: ReportMetrics], unit: String = "lb") -> HistoryReport {
        let starts = ["2026-10-05", "2026-10-12", "2026-10-19"]
        let buckets = zip(starts, ["2026-10-11", "2026-10-18", "2026-10-22"]).map { ReportBucketRange(start: $0, end: $1) }
        return HistoryReport(
            from: "2026-10-05", to: "2026-10-22", bucket: "week", dimension: "session", tz: "UTC",
            weekStart: "monday", unit: unit, notes: nil, buckets: buckets, series: [],
            totals: totals.map { ReportTotal(bucket: $0.key, metrics: $0.value, distinct: 1) },
            summary: ReportSummary(metrics: zero, trainingDays: 0, longestStreakBuckets: 0, avgSessionRPE: nil,
                                   sessionRPECount: 0, avgReadiness: ReportReadiness(sleep: nil, soreness: nil, energy: nil),
                                   readinessCounts: ReportReadinessCounts(sleep: 0, soreness: 0, energy: 0),
                                   scheduled: 0, completedScheduled: 0, previous: zero)
        )
    }

    private func day(_ s: String) -> Date { ReportFormat.parseDay(s)! }

    // MARK: - Weekly aggregation

    func testOneWeekPerBucketInOrderWithEmptyWeeksAsZero() {
        let weeks = ProgressOverview.weeks(report(totals: [
            "2026-10-19": metrics(sessions: 2, volume: 9_000),
            "2026-10-05": metrics(sessions: 3, volume: 12_500),
        ]))
        XCTAssertEqual(weeks.map(\.start), [day("2026-10-05"), day("2026-10-12"), day("2026-10-19")])
        XCTAssertEqual(weeks.map(\.sessions), [3, 0, 2])
        XCTAssertEqual(weeks.map(\.volume), [12_500, 0, 9_000])
    }

    func testThisWeekIsTheLastBucket() {
        let data = ProgressOverview.make(
            report: report(totals: ["2026-10-19": metrics(sessions: 2, volume: 9_000), "2026-10-12": metrics(sessions: 4, volume: 20_000)]),
            records: [], bodyweight: [], weightUnit: "lb", now: day("2026-10-22"))
        XCTAssertEqual(data.thisWeek?.sessions, 2)
        XCTAssertEqual(data.thisWeek?.volume, 9_000)
        XCTAssertEqual(data.lastWeek?.volume, 20_000)
        XCTAssertEqual(data.volumeUnit, "lb")
    }

    func testAWeekWithNothingLoggedStillCounts() {
        let data = ProgressOverview.make(report: report(totals: ["2026-10-12": metrics(sessions: 1, volume: 500)]),
                                         records: [], bodyweight: [], weightUnit: "kg", now: day("2026-10-22"))
        XCTAssertEqual(data.thisWeek?.sessions, 0)
        XCTAssertEqual(data.thisWeek?.volume, 0)
        XCTAssertFalse(data.isEmpty)
    }

    func testDuplicateTotalsForABucketAreSummed() {
        var r = report(totals: [:])
        r = HistoryReport(from: r.from, to: r.to, bucket: r.bucket, dimension: r.dimension, tz: r.tz,
                          weekStart: r.weekStart, unit: r.unit, notes: nil, buckets: r.buckets, series: [],
                          totals: [ReportTotal(bucket: "2026-10-19", metrics: metrics(sessions: 1, volume: 100), distinct: 1),
                                   ReportTotal(bucket: "2026-10-19", metrics: metrics(sessions: 1, volume: 50), distinct: 1)],
                          summary: r.summary)
        let week = ProgressOverview.weeks(r).last
        XCTAssertEqual(week?.sessions, 2)
        XCTAssertEqual(week?.volume, 150)
    }

    func testVolumeText() {
        XCTAssertEqual(ProgressOverview.volumeText(12_345.6, unit: "lb"), "12,346 lb")
        XCTAssertEqual(ProgressOverview.volumeText(0, unit: "kg"), "0 kg")
    }

    func testVolumeChangeAgainstLastWeek() {
        XCTAssertEqual(ProgressOverview.volumeChange(this: 9_000, last: 6_000), 0.5)
        XCTAssertEqual(ProgressOverview.volumeChange(this: 3_000, last: 6_000), -0.5)
        // No base week, no percentage.
        XCTAssertNil(ProgressOverview.volumeChange(this: 3_000, last: 0))
    }

    // MARK: - Records

    private func row(_ name: String, _ lines: [(String, String, String?)]) -> RecordRow {
        let recordLines = lines.map { RecordLine(label: $0.0, value: $0.1, achievedAt: $0.2.flatMap(ServerDate.parse)) }
        return RecordRow(historyKey: name.lowercased(), name: name, lines: recordLines,
                         latest: recordLines.compactMap(\.achievedAt).max())
    }

    func testRecentRecordsAreTheNewestLinesAcrossExercises() {
        let rows = [
            row("Squat", [("Max weight", "315 lb", "2026-10-20T10:00:00Z"), ("Est. 1RM", "340 lb", "2026-09-01T10:00:00Z")]),
            row("Bench Press", [("Max weight", "225 lb", "2026-10-21T10:00:00Z")]),
            row("Deadlift", [("Est. 1RM", "405 lb", "2026-10-01T10:00:00Z"), ("Undated", "1", nil)]),
        ]
        let recent = ProgressOverview.recentRecords(rows, limit: 3)
        XCTAssertEqual(recent.map(\.exercise), ["Bench Press", "Squat", "Deadlift"])
        XCTAssertEqual(recent.map(\.label), ["Max weight", "Max weight", "Est. 1RM"])
        XCTAssertEqual(recent.first?.value, "225 lb")
        XCTAssertEqual(Set(recent.map(\.id)).count, 3)
    }

    func testRecordsWithoutADateAreLeftOut() {
        XCTAssertTrue(ProgressOverview.recentRecords([row("Plank", [("Longest time", "1:00", nil)])], limit: 3).isEmpty)
    }

    // MARK: - Bodyweight

    private func entry(_ id: String, _ weight: Double, _ unit: String, _ at: String) -> BodyweightEntry {
        BodyweightEntry(id: id, weight: weight, unit: unit, measuredAt: at)
    }

    func testBodyweightIsTheWindowOldestFirstInTheDisplayUnit() {
        let entries = [
            entry("c", 80, "kg", "2026-10-20T08:00:00Z"),
            entry("a", 180, "lb", "2026-06-01T08:00:00Z"),  // before the 12-week window
            entry("b", 182, "lb", "2026-09-01T08:00:00Z"),
        ]
        let points = ProgressOverview.bodyweight(entries, unit: "lb", now: day("2026-10-22"))
        XCTAssertEqual(points.map(\.id), ["b", "c"])
        XCTAssertEqual(points[0].weight, 182)
        XCTAssertEqual(points[1].weight, 80 / 0.45359237, accuracy: 0.01)
    }

    func testBodyweightChangeIsLatestMinusFirst() {
        let points = ProgressOverview.bodyweight([
            entry("a", 182, "lb", "2026-09-01T08:00:00Z"),
            entry("b", 179.5, "lb", "2026-10-20T08:00:00Z"),
        ], unit: "lb", now: day("2026-10-22"))
        XCTAssertEqual(ProgressOverview.bodyweightChange(points), -2.5)
        XCTAssertEqual(ProgressOverview.bodyweightChangeText(-2.5, unit: "lb"), "−2.5 lb")
        XCTAssertEqual(ProgressOverview.bodyweightChangeText(1, unit: "kg"), "+1 kg")
        XCTAssertEqual(ProgressOverview.bodyweightChangeText(0, unit: "kg"), "No change")
        XCTAssertNil(ProgressOverview.bodyweightChange(Array(points.prefix(1))))
    }

    // MARK: - Empty

    func testANewAccountIsEmpty() {
        let data = ProgressOverview.make(report: report(totals: [:]), records: [], bodyweight: [],
                                         weightUnit: "lb", now: day("2026-10-22"))
        XCTAssertTrue(data.isEmpty)
        XCTAssertTrue(ProgressOverviewData.empty.isEmpty)
    }

    func testAnyBodyweightOrRecordMeansNotEmpty() {
        let withWeight = ProgressOverview.make(report: report(totals: [:]), records: [],
                                               bodyweight: [entry("a", 180, "lb", "2026-10-20T08:00:00Z")],
                                               weightUnit: "lb", now: day("2026-10-22"))
        XCTAssertFalse(withWeight.isEmpty)
        let withRecord = ProgressOverview.make(
            report: report(totals: [:]),
            records: [ExerciseRecords(historyKey: "squat", movementName: "Squat",
                                      weight: PersonalRecordValue(value: 100, unit: "kg", achievedAt: "2026-10-20T08:00:00Z"))],
            bodyweight: [], weightUnit: "kg", now: day("2026-10-22"))
        XCTAssertFalse(withRecord.isEmpty)
        XCTAssertEqual(withRecord.records.first?.value, "100 kg")
    }

    func testTheUITestFixtureHasEverySection() {
        let fixture = ProgressOverviewData.uiTestFixture
        XCTAssertFalse(fixture.isEmpty)
        XCTAssertNotNil(fixture.thisWeek)
        XCTAssertFalse(fixture.records.isEmpty)
        XCTAssertGreaterThan(fixture.bodyweight.count, 1)
    }
}
