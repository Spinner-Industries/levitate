import XCTest
import PDFKit
import UIKit
@testable import Levitate

/// ADR 047: the report's PDF export and the CSV export paths.
@MainActor
final class ReportDocumentTests: XCTestCase {

    /// Thirteen weekly buckets from 2026-07-20 and ten movement series, so the
    /// table needs three pages after the overview.
    private func fixture() -> HistoryReport {
        let parser = DateFormatter()
        parser.locale = Locale(identifier: "en_US_POSIX")
        parser.timeZone = TimeZone(identifier: "UTC")
        parser.dateFormat = "yyyy-MM-dd"
        let first = parser.date(from: "2026-07-20")!
        let buckets = (0..<13).map { week -> ReportBucketRange in
            let start = first.addingTimeInterval(Double(week) * 7 * 86_400)
            return ReportBucketRange(start: parser.string(from: start),
                                     end: parser.string(from: start.addingTimeInterval(6 * 86_400)))
        }
        func metrics(_ n: Int) -> ReportMetrics {
            ReportMetrics(sessions: n > 0 ? 1 : 0, sets: n, reps: n * 8, volume: Double(n) * 450, durationSeconds: n * 300, distanceM: 0)
        }
        let series = (0..<10).map { i in
            ReportSeries(key: "movement:\(i)", name: "Movement \(i)",
                         values: buckets.enumerated().map { w, b in ReportValue(bucket: b.start, metrics: metrics((w + i) % 4)) })
        }
        let totals = buckets.map { ReportTotal(bucket: $0.start, metrics: metrics(12), distinct: 7) }
        return HistoryReport(
            from: buckets.first!.start, to: "2026-10-18", bucket: "week", dimension: "movement", tz: "UTC",
            weekStart: "monday", unit: "lb", notes: nil, buckets: buckets, series: series, totals: totals,
            summary: ReportSummary(metrics: metrics(156), trainingDays: 30, longestStreakBuckets: 13, avgSessionRPE: 7.4,
                                   sessionRPECount: 20, avgReadiness: ReportReadiness(sleep: 3.5, soreness: nil, energy: nil),
                                   readinessCounts: ReportReadinessCounts(sleep: 4, soreness: 0, energy: 0),
                                   scheduled: 30, completedScheduled: 26, previous: metrics(120))
        )
    }

    // MARK: - Pagination

    func testTableSplitsIntoPagesOfSixBuckets() {
        XCTAssertEqual(ReportDocument.tablePages(bucketCount: 13), [0..<6, 6..<12, 12..<13])
        XCTAssertEqual(ReportDocument.tablePages(bucketCount: 6), [0..<6])
        XCTAssertEqual(ReportDocument.tablePages(bucketCount: 0), [])
        XCTAssertEqual(ReportDocument.pageCount(fixture()), 4)
    }

    func testFilenameCarriesTheRange() {
        XCTAssertEqual(ReportDocument.filename(fixture()), "levitate-report-2026-07-20-2026-10-18.pdf")
    }

    func testSettingsLineNamesWhatIsCounted() {
        XCTAssertEqual(ReportDocument.settingsLine(fixture(), metric: .volume),
                       "Movements · Volume (lb) per week · weeks start Monday")
    }

    // MARK: - Rendering

    func testRendersEveryPageAtUSLetterWithContent() throws {
        let data = ReportDocument.pdfData(report: fixture(), metric: .sets, generated: Date(timeIntervalSince1970: 1_792_000_000))
        let pdf = try XCTUnwrap(PDFDocument(data: data))
        XCTAssertEqual(pdf.pageCount, 4)
        for i in 0..<pdf.pageCount {
            let page = try XCTUnwrap(pdf.page(at: i))
            XCTAssertEqual(page.bounds(for: .mediaBox).size, CGSize(width: 612, height: 792), "page \(i + 1)")
            XCTAssertGreaterThan(inkedFraction(page), 0.002, "page \(i + 1) is blank")
        }
    }

    func testFirstPageIsTheOverviewAndTheTableFollows() {
        let pages = ReportDocument.pages(report: fixture(), metric: .sets, generated: Date(timeIntervalSince1970: 1_792_000_000))
        XCTAssertEqual(pages.map(\.tableBuckets), [nil, 0..<6, 6..<12, 12..<13])
        XCTAssertEqual(pages.map(\.number), [1, 2, 3, 4])
        XCTAssertTrue(pages.allSatisfy { $0.total == 4 })
    }

    func testOverviewPageIsPortraitWithTitleSummaryAndChart() throws {
        let data = ReportDocument.pdfData(report: fixture(), metric: .sets, generated: Date(timeIntervalSince1970: 1_792_000_000))
        let pdf = try XCTUnwrap(PDFDocument(data: data))
        let first = try XCTUnwrap(pdf.page(at: 0))
        let size = first.bounds(for: .mediaBox).size
        XCTAssertGreaterThan(size.height, size.width, "first page is landscape")
        XCTAssertEqual(first.rotation, 0)

        let text = try XCTUnwrap(first.string)
        XCTAssertTrue(text.contains("Training Report"), text)
        XCTAssertTrue(text.contains(ReportDocument.settingsLine(fixture(), metric: .sets)), text)
        XCTAssertTrue(text.contains("Adherence"), "no summary strip:\n\(text)")
        XCTAssertTrue(text.contains("Page 1 of 4"), text)
        XCTAssertFalse(text.contains("Movement 9"), "the table is on the overview page:\n\(text)")
        // The 240 pt chart sits under the header and the summary.
        XCTAssertGreaterThan(inkedFraction(first, rows: 300..<480), 0.01, "no chart under the summary")
    }

    func testTablePagesListEverySeriesAndTheTotal() throws {
        let data = ReportDocument.pdfData(report: fixture(), metric: .sets, generated: Date(timeIntervalSince1970: 1_792_000_000))
        let pdf = try XCTUnwrap(PDFDocument(data: data))
        for i in 1..<pdf.pageCount {
            let text = try XCTUnwrap(pdf.page(at: i)?.string, "page \(i + 1)")
            XCTAssertTrue(text.contains("Training Report — Sets by movement"), "page \(i + 1):\n\(text)")
            for series in 0..<10 {
                XCTAssertTrue(text.contains("Movement \(series)"), "page \(i + 1) has no Movement \(series):\n\(text)")
            }
            XCTAssertTrue(text.contains("Total"), "page \(i + 1):\n\(text)")
            XCTAssertTrue(text.contains("Page \(i + 1) of 4"), "page \(i + 1):\n\(text)")
            XCTAssertFalse(text.contains("Adherence"), "page \(i + 1) repeats the summary:\n\(text)")
        }
    }

    /// The share of a page's thumbnail that isn't white, optionally only within
    /// a band of the page given in points from the top.
    private func inkedFraction(_ page: PDFPage, rows band: Range<Int>? = nil) -> Double {
        let size = CGSize(width: 153, height: 198)
        let image = page.thumbnail(of: size, for: .mediaBox)
        let width = Int(size.width), height = Int(size.height)
        var pixels = [UInt8](repeating: 0, count: width * height * 4)
        let drawn = pixels.withUnsafeMutableBytes { buffer -> Bool in
            guard let cg = image.cgImage,
                  let context = CGContext(data: buffer.baseAddress, width: width, height: height, bitsPerComponent: 8,
                                          bytesPerRow: width * 4, space: CGColorSpaceCreateDeviceRGB(),
                                          bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue) else { return false }
            context.setFillColor(UIColor.white.cgColor)
            context.fill(CGRect(origin: .zero, size: size))
            context.draw(cg, in: CGRect(origin: .zero, size: size))
            return true
        }
        guard drawn else { return 0 }
        // Bitmap rows run top-down; the thumbnail is a quarter of the page's points.
        let rows = band.map { max(0, $0.lowerBound / 4)..<min(height, $0.upperBound / 4) } ?? 0..<height
        var inked = 0
        for p in stride(from: rows.lowerBound * width * 4, to: rows.upperBound * width * 4, by: 4)
        where pixels[p] < 235 || pixels[p + 1] < 235 || pixels[p + 2] < 235 {
            inked += 1
        }
        return Double(inked) / Double(width * rows.count)
    }

    // MARK: - CSV exports

    func testCSVPathsCarryTheCurrentParameters() {
        let q = HistoryReportQuery(from: "2026-09-21", to: "2026-10-22", bucket: .month, dimension: .gym,
                                   tz: "America/Los_Angeles", weekStart: .sunday, unit: "kg")
        let history = URLComponents(string: q.historyCSVPath)!
        XCTAssertEqual(history.path, "/reports/history.csv")
        XCTAssertEqual(Set(history.queryItems!.map(\.name)), ["from", "to", "tz", "unit", "bucket", "dimension", "week_start"])
        XCTAssertTrue(history.queryItems!.contains(URLQueryItem(name: "dimension", value: "gym")))

        let sets = URLComponents(string: q.setsCSVPath)!
        XCTAssertEqual(sets.path, "/reports/sets.csv")
        XCTAssertEqual(sets.queryItems, [
            URLQueryItem(name: "from", value: "2026-09-21"), URLQueryItem(name: "to", value: "2026-10-22"),
            URLQueryItem(name: "tz", value: "America/Los_Angeles"), URLQueryItem(name: "unit", value: "kg"),
        ])
        XCTAssertEqual(q.historyCSVFilename, "levitate-report-2026-09-21-2026-10-22.csv")
        XCTAssertEqual(q.setsCSVFilename, "levitate-sets-2026-09-21-2026-10-22.csv")
    }
}
