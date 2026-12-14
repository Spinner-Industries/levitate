import XCTest
import Foundation
import SwiftUI
@testable import Levitate

/// ADR 031 Task 12: the progress view words the server's classification, shows
/// the trend's slope and qualifying-set count, and overlays bodyweight.
final class StrengthProgressTests: XCTestCase {

    private func decode(_ json: String) throws -> [MovementTrend] {
        try JSONDecoder().decode([MovementTrend].self, from: Data(json.utf8))
    }

    private func trend(_ classification: String, typicalError: Double? = 2, slope: Double? = 0.5, observations: Int = 8) -> StrengthTrend {
        StrengthTrend(
            classification: classification, observations: observations, spanDays: 49,
            change: slope.map { $0 * 49 }, typicalError: typicalError, slopePerDay: slope, band: nil
        )
    }

    private func movement(_ name: String, side: String = "both", classification: String = "no_detectable_change", sets: Int = 12) -> MovementTrend {
        MovementTrend(historyKey: "name:\(name.lowercased())", movementName: name, unit: "lb", side: side, qualifyingSets: sets, trend: trend(classification))
    }

    // MARK: - Decoding

    func testDecodesAnalysedTrend() throws {
        let trends = try decode("""
        [{"history_key":"name:bench","movement_name":"Bench","unit":"lb","side":"both","qualifying_sets":14,
          "trend":{"classification":"confirmed_improving","observations":8,"span_days":49,"change":49,
                   "typical_error":1.5,"slope_per_day":1,
                   "band":[{"date":"2026-08-21T10:00:00.123456Z","elapsed_days":0,"fitted":140,"lower":138,"upper":142},
                           {"date":"2026-10-09T10:00:00Z","elapsed_days":49,"fitted":189,"lower":187,"upper":191}]}}]
        """)
        XCTAssertEqual(trends.count, 1)
        let m = trends[0]
        XCTAssertEqual(m.qualifyingSets, 14)
        XCTAssertEqual(m.trend.classification, "confirmed_improving")
        XCTAssertEqual(m.trend.slopePerDay, 1)
        XCTAssertEqual(m.trend.band?.count, 2)
        XCTAssertNotNil(m.trend.band?.first?.parsedDate)
        XCTAssertNotNil(m.trend.band?.last?.parsedDate)
    }

    func testDecodesNotEnoughDataWithNullFigures() throws {
        let trends = try decode("""
        [{"history_key":"name:squat","movement_name":"Squat","unit":"kg","side":"left","qualifying_sets":3,
          "trend":{"classification":"not_enough_data","observations":2,"span_days":7,"change":null,
                   "typical_error":null,"slope_per_day":null,"band":null}}]
        """)
        XCTAssertNil(trends[0].trend.change)
        XCTAssertNil(trends[0].trend.band)
        XCTAssertNil(trends[0].trend.chartRange)
        XCTAssertEqual(trends[0].id, "name:squat|left")
    }

    // MARK: - Wording

    func testEveryClassificationHasWords() {
        let all = ["confirmed_improving", "probably_improving", "no_detectable_change",
                   "probably_declining", "confirmed_declining", "not_enough_data"]
        XCTAssertEqual(Set(all.map(StrengthProgress.headline)).count, all.count)
    }

    func testHonestNullAsksForMoreSessions() {
        let text = StrengthProgress.explanation(trend("not_enough_data", typicalError: nil, slope: nil, observations: 3), unit: "lb")
        XCTAssertTrue(text.hasPrefix("We need a few more sessions before we can tell."))
        XCTAssertTrue(text.contains("3 sessions so far"))
        XCTAssertFalse(text.contains("/week"), "a null never shows a rate")
    }

    func testNoDetectableChangeQuotesTypicalErrorButNoRate() {
        let text = StrengthProgress.explanation(trend("no_detectable_change", typicalError: 2.34, slope: 0.01), unit: "kg")
        XCTAssertTrue(text.contains("±2.3 kg"))
        XCTAssertFalse(text.contains("/week"))
    }

    func testChangeQuotesWeeklySlopeAndTypicalError() {
        let confirmed = StrengthProgress.explanation(trend("confirmed_improving", typicalError: 1.5, slope: 0.5), unit: "lb")
        XCTAssertTrue(confirmed.contains("+3.5 lb/week"))
        XCTAssertTrue(confirmed.contains("±1.5 lb"))
        let probable = StrengthProgress.explanation(trend("probably_declining", typicalError: 3, slope: -0.2), unit: "lb")
        XCTAssertTrue(probable.contains("−1.4 lb/week"))
        XCTAssertTrue(probable.contains("not yet"))
    }

    func testWeeklyRate() {
        XCTAssertEqual(StrengthProgress.weeklyRate(1, unit: "lb"), "+7 lb/week")
        XCTAssertEqual(StrengthProgress.weeklyRate(-0.1, unit: "kg"), "−0.7 kg/week")
        XCTAssertEqual(StrengthProgress.weeklyRate(0.001, unit: "kg"), "0 kg/week")
    }

    func testBasisCountsQualifyingSetsAndSessions() {
        XCTAssertEqual(StrengthProgress.basis(movement("Bench", sets: 14)), "Based on 14 qualifying sets across 8 sessions")
        let single = MovementTrend(historyKey: "k", movementName: "Row", unit: "lb", side: "both", qualifyingSets: 1,
                                   trend: trend("not_enough_data", typicalError: nil, slope: nil, observations: 1))
        XCTAssertEqual(StrengthProgress.basis(single), "Based on 1 qualifying set across 1 session")
    }

    func testTitleNamesUnilateralSide() {
        XCTAssertEqual(StrengthProgress.title(movement("Lunge", side: "left")), "Lunge (left)")
        XCTAssertEqual(StrengthProgress.title(movement("Lunge", side: "right")), "Lunge (right)")
        XCTAssertEqual(StrengthProgress.title(movement("Bench")), "Bench")
    }

    func testSortPutsAnalysedTrendsFirst() {
        let sorted = StrengthProgress.sorted([
            movement("Bench", classification: "not_enough_data"),
            movement("Squat"),
            movement("Deadlift", classification: "confirmed_improving"),
        ])
        XCTAssertEqual(sorted.map(\.movementName), ["Deadlift", "Squat", "Bench"])
    }

    // MARK: - Chart range and bodyweight overlay

    func testChartRangeCoversTheWholeBand() throws {
        let t = StrengthTrend(classification: "confirmed_improving", observations: 8, spanDays: 49, change: 10, typicalError: 1, slopePerDay: 0.2, band: [
            TrendBandPoint(date: "2026-08-21T00:00:00Z", fitted: 100, lower: 95, upper: 105),
            TrendBandPoint(date: "2026-10-09T00:00:00Z", fitted: 110, lower: 106, upper: 115),
        ])
        let range = try XCTUnwrap(t.chartRange)
        XCTAssertLessThan(range.lowerBound, 95)
        XCTAssertGreaterThan(range.upperBound, 115)
    }

    private let start = ServerDate.parse("2026-08-21T00:00:00Z")!
    private let end = ServerDate.parse("2026-10-09T00:00:00Z")!

    private func entry(_ weight: Double, _ unit: String = "lb", _ at: String) -> BodyweightEntry {
        BodyweightEntry(id: at, weight: weight, unit: unit, measuredAt: at)
    }

    func testOverlayKeepsReadingsInsideTheBandAndConvertsUnits() throws {
        let overlay = try XCTUnwrap(BodyweightOverlay(entries: [
            entry(80, "kg", "2026-09-01T08:00:00Z"),
            entry(170, "lb", "2026-08-01T08:00:00Z"),
            entry(182, "lb", "2026-10-20T08:00:00Z"),
            entry(178, "lb", "2026-08-25T08:00:00Z"),
        ], from: start, to: end, unit: "lb", e1rmRange: 100...200))
        XCTAssertEqual(overlay.points.count, 2)
        XCTAssertEqual(overlay.points[0].weight, 178)
        XCTAssertEqual(overlay.points[1].weight, 176.37, accuracy: 0.01)
    }

    func testOverlayIsNilWithoutReadingsInRange() {
        XCTAssertNil(BodyweightOverlay(entries: [], from: start, to: end, unit: "lb", e1rmRange: 100...200))
        XCTAssertNil(BodyweightOverlay(entries: [entry(180, "lb", "2026-11-01T00:00:00Z")], from: start, to: end, unit: "lb", e1rmRange: 100...200))
    }

    func testOverlayMapsIntoTheE1RMAxisAndBack() throws {
        let overlay = try XCTUnwrap(BodyweightOverlay(entries: [
            entry(170, "lb", "2026-09-01T00:00:00Z"),
            entry(180, "lb", "2026-09-15T00:00:00Z"),
        ], from: start, to: end, unit: "lb", e1rmRange: 100...200))
        for weight in [170.0, 175, 180] {
            let position = overlay.position(weight)
            XCTAssertTrue((100...200).contains(position), "\(weight) maps inside the axis")
            XCTAssertEqual(overlay.weight(at: position), weight, accuracy: 1e-9)
        }
        XCTAssertLessThan(overlay.position(170), overlay.position(180))
    }

    func testOverlayWithOneReadingStillMaps() throws {
        let overlay = try XCTUnwrap(BodyweightOverlay(entries: [entry(180, "lb", "2026-09-01T00:00:00Z")],
                                                      from: start, to: end, unit: "lb", e1rmRange: 100...200))
        XCTAssertEqual(overlay.position(180), 150, accuracy: 1e-9)
    }

    // MARK: - Chart layout (#2274)

    func testChartGrowsAtAccessibilitySizes() {
        XCTAssertEqual(StrengthProgress.chartPlotHeight(at: .large), 160)
        XCTAssertGreaterThan(StrengthProgress.chartPlotHeight(at: .accessibility1), StrengthProgress.chartPlotHeight(at: .xxxLarge))
        XCTAssertEqual(StrengthProgress.chartPlotHeight(at: .accessibility5), StrengthProgress.chartPlotHeight(at: .accessibility1))
    }

    func testChartThinsAxisLabelsAtAccessibilitySizes() {
        XCTAssertEqual(StrengthProgress.chartYAxisTickCount(at: .large), 4)
        XCTAssertEqual(StrengthProgress.chartXAxisTickCount(at: .large), 4)
        XCTAssertLessThan(StrengthProgress.chartYAxisTickCount(at: .accessibility5), 4)
        XCTAssertLessThan(StrengthProgress.chartXAxisTickCount(at: .accessibility5), 4)
    }

    func testChartLegendStacksOnlyAtAccessibilitySizes() {
        XCTAssertFalse(StrengthProgress.chartLegendStacks(at: .xxxLarge))
        XCTAssertTrue(StrengthProgress.chartLegendStacks(at: .accessibility1))
        XCTAssertTrue(StrengthProgress.chartLegendStacks(at: .accessibility5))
    }
}
