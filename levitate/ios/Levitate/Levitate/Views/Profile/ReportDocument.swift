import SwiftUI
import UIKit
import UniformTypeIdentifiers
import AuthKit

/// The report as a US Letter PDF (ADR 047): the first page carries the title,
/// range and settings, the summary and the chart; the table follows, a slice
/// of buckets per page. Every page names the app and the generation date.
enum ReportDocument {
    static let pageSize = CGSize(width: 612, height: 792)
    static let margin: CGFloat = 36
    /// Columns of buckets that fit beside the series names across a page. The
    /// server returns at most 25 series, which always fit down one page.
    static let bucketsPerTablePage = 6

    static func tablePages(bucketCount: Int) -> [Range<Int>] {
        stride(from: 0, to: bucketCount, by: bucketsPerTablePage).map { $0..<min($0 + bucketsPerTablePage, bucketCount) }
    }

    static func pageCount(_ report: HistoryReport) -> Int {
        1 + tablePages(bucketCount: report.buckets.count).count
    }

    static func filename(_ report: HistoryReport) -> String {
        "levitate-report-\(report.from)-\(report.to).pdf"
    }

    /// What was counted, per what, e.g. "Movements · Volume (lb) per week · weeks start Monday".
    static func settingsLine(_ report: HistoryReport, metric: ReportMetric) -> String {
        let dimension = ReportDimension(rawValue: report.dimension)?.title ?? report.dimension
        let measure = metric == .volume ? "\(metric.title) (\(report.unit))" : metric.title
        var parts = [dimension, "\(measure) per \(report.bucket)"]
        if report.bucket == ReportBucketSize.week.rawValue {
            parts.append("weeks start \(report.weekStart.capitalized)")
        }
        return parts.joined(separator: " · ")
    }

    static func rangeLine(_ report: HistoryReport) -> String {
        let formatter = DateFormatter()
        formatter.timeZone = TimeZone(identifier: "UTC")
        formatter.dateStyle = .medium
        guard let from = ReportFormat.parseDay(report.from), let to = ReportFormat.parseDay(report.to) else {
            return "\(report.from) – \(report.to)"
        }
        return "\(formatter.string(from: from)) – \(formatter.string(from: to))"
    }

    /// The overview page, then one table page per slice of buckets.
    static func pages(report: HistoryReport, metric: ReportMetric, generated: Date) -> [ReportDocumentPage] {
        let total = pageCount(report)
        var pages: [ReportDocumentPage] = [
            ReportDocumentPage(report: report, metric: metric, generated: generated, number: 1, total: total, tableBuckets: nil),
        ]
        for (i, buckets) in tablePages(bucketCount: report.buckets.count).enumerated() {
            pages.append(ReportDocumentPage(report: report, metric: metric, generated: generated,
                                            number: i + 2, total: total, tableBuckets: buckets))
        }
        return pages
    }

    /// Renders every page through ImageRenderer into a vector PDF.
    static func pdfData(report: HistoryReport, metric: ReportMetric, generated: Date = Date()) -> Data {
        let pages = Self.pages(report: report, metric: metric, generated: generated)
        let bounds = CGRect(origin: .zero, size: pageSize)
        return UIGraphicsPDFRenderer(bounds: bounds).pdfData { context in
            for page in pages {
                context.beginPage()
                let renderer = ImageRenderer(content: page)
                renderer.proposedSize = ProposedViewSize(pageSize)
                renderer.render { _, draw in
                    // ImageRenderer draws in Core Graphics' y-up space; the
                    // UIKit PDF context is y-down.
                    let cg = context.cgContext
                    cg.saveGState()
                    cg.translateBy(x: 0, y: pageSize.height)
                    cg.scaleBy(x: 1, y: -1)
                    draw(cg)
                    cg.restoreGState()
                }
            }
        }
    }
}

/// One printed page, always light, at a fixed type size so the layout never
/// depends on the device's settings.
struct ReportDocumentPage: View {
    let report: HistoryReport
    let metric: ReportMetric
    let generated: Date
    let number: Int
    let total: Int
    /// The buckets of the table on this page; nil for the overview page.
    let tableBuckets: Range<Int>?

    private var bucketSize: ReportBucketSize { ReportBucketSize(rawValue: report.bucket) ?? .week }

    var body: some View {
        VStack(alignment: .leading, spacing: 18) {
            header
            if let tableBuckets {
                ReportTable(report: report, metric: metric, series: ReportChart.series(report, metric: metric),
                            bucketSize: bucketSize, bucketRange: tableBuckets)
            } else {
                ReportSummaryStrip(report: report, columns: 3)
                ReportBarChart(report: report, metric: metric, series: ReportChart.series(report, metric: metric),
                               bucketSize: bucketSize)
                if let notes = report.notes {
                    Text(notes)
                        .font(.caption)
                        .foregroundStyle(.secondary)
                        .fixedSize(horizontal: false, vertical: true)
                }
            }
            Spacer(minLength: 0)
            footer
        }
        .padding(ReportDocument.margin)
        .frame(width: ReportDocument.pageSize.width, height: ReportDocument.pageSize.height, alignment: .topLeading)
        .background(Color.white) // theme: exempt — the page is paper, white in both appearances
        .environment(\.colorScheme, .light)
        .dynamicTypeSize(.medium)
    }

    @ViewBuilder
    private var header: some View {
        if tableBuckets == nil {
            VStack(alignment: .leading, spacing: 4) {
                Text("Training Report")
                    .font(.title2.bold())
                Text(ReportDocument.rangeLine(report))
                    .font(.headline)
                Text(ReportDocument.settingsLine(report, metric: metric))
                    .font(.subheadline)
                    .foregroundStyle(.secondary)
            }
        } else {
            VStack(alignment: .leading, spacing: 2) {
                Text("Training Report — \(metric.title) by \(ReportDimension(rawValue: report.dimension)?.title.lowercased() ?? report.dimension)")
                    .font(.headline)
                Text(ReportDocument.rangeLine(report))
                    .font(.caption)
                    .foregroundStyle(.secondary)
            }
        }
    }

    private var footer: some View {
        HStack {
            Text("Levitate")
            Spacer()
            Text("Generated \(generated.formatted(date: .abbreviated, time: .shortened))")
            Spacer()
            Text("Page \(number) of \(total)")
        }
        .font(.caption2)
        .foregroundStyle(.secondary)
    }
}

/// The PDF as a shareable file; it is drawn only when the share sheet asks.
nonisolated struct ReportPDFExport: Transferable {
    let report: HistoryReport
    let metric: ReportMetric

    static var transferRepresentation: some TransferRepresentation {
        FileRepresentation(exportedContentType: .pdf) { export in
            let url = try await MainActor.run { () throws -> URL in
                let url = FileManager.default.temporaryDirectory.appendingPathComponent(ReportDocument.filename(export.report))
                try ReportDocument.pdfData(report: export.report, metric: export.metric).write(to: url, options: .atomic)
                return url
            }
            return SentTransferredFile(url)
        }
    }
}

/// A CSV export as a shareable file, downloaded only when the share sheet asks.
nonisolated struct ReportCSVExport: Transferable {
    let path: String
    let filename: String

    static var transferRepresentation: some TransferRepresentation {
        FileRepresentation(exportedContentType: .commaSeparatedText) { export in
            SentTransferredFile(try await APIClient.shared.downloadReportCSV(path: export.path, filename: export.filename))
        }
    }
}
