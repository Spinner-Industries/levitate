import SwiftUI
import Charts

/// A history report's summary strip, chart and table (ADR 047). Plain stacks,
/// no List; `ReportDocument` lays the same pieces out on PDF pages.
struct ReportContent: View {
    let report: HistoryReport
    let metric: ReportMetric

    private var bucketSize: ReportBucketSize { ReportBucketSize(rawValue: report.bucket) ?? .week }
    private var chartSeries: [ReportChartSeries] { ReportChart.series(report, metric: metric) }

    var body: some View {
        VStack(alignment: .leading, spacing: 20) {
            ReportSummaryStrip(report: report)
            ReportBarChart(report: report, metric: metric, series: chartSeries, bucketSize: bucketSize)
            ReportTable(report: report, metric: metric, series: chartSeries, bucketSize: bucketSize)
            if let notes = report.notes {
                Text(notes)
                    .font(.caption)
                    .foregroundStyle(.secondary)
                    .fixedSize(horizontal: false, vertical: true)
            }
        }
    }
}

// MARK: - Palette

/// The categorical palette in its fixed order, stepped separately for light
/// and dark; validated for colour-vision deficiency on adjacent stacked
/// segments. A ninth series is never a new hue: it folds into Other.
enum ReportPalette {
    private static let slots: [(light: UInt32, dark: UInt32)] = [
        (0x2a78d6, 0x3987e5), (0xeb6834, 0xd95926), (0x1baf7a, 0x199e70), (0xeda100, 0xc98500),
        (0xe87ba4, 0xd55181), (0x008300, 0x008300), (0x4a3aa7, 0x9085e9), (0xe34948, 0xe66767),
    ]

    static func color(slot: Int?) -> Color {
        guard let slot, slots.indices.contains(slot) else { return Color(.systemGray) }
        let pair = slots[slot]
        return Color(UIColor { traits in
            uiColor(traits.userInterfaceStyle == .dark ? pair.dark : pair.light)
        })
    }

    nonisolated private static func uiColor(_ hex: UInt32) -> UIColor {
        UIColor(red: CGFloat((hex >> 16) & 0xff) / 255, green: CGFloat((hex >> 8) & 0xff) / 255,
                blue: CGFloat(hex & 0xff) / 255, alpha: 1)
    }
}

// MARK: - Summary

struct ReportSummaryStrip: View {
    let report: HistoryReport
    /// A fixed column count for print; nil adapts to the width on screen.
    var columns: Int?
    /// Scales with the text, so accessibility sizes get one tile per row.
    @ScaledMetric(relativeTo: .title3) private var tileMinWidth: CGFloat = 120

    private var summary: ReportSummary { report.summary }

    private enum Stat: Hashable {
        case metric(ReportMetric), adherence, rpe
    }

    private var stats: [Stat] {
        var out: [Stat] = [.metric(.sessions), .metric(.sets), .metric(.volume), .metric(.time)]
        if summary.scheduled > 0 { out.append(.adherence) }
        if summary.avgSessionRPE != nil { out.append(.rpe) }
        return out
    }

    var body: some View {
        if let columns {
            // ImageRenderer can't be trusted with lazy containers.
            Grid(alignment: .topLeading, horizontalSpacing: 12, verticalSpacing: 12) {
                ForEach(Array(stride(from: 0, to: stats.count, by: columns)), id: \.self) { start in
                    GridRow {
                        ForEach(stats[start..<min(start + columns, stats.count)], id: \.self) { view(for: $0) }
                    }
                }
            }
        } else {
            LazyVGrid(columns: [GridItem(.adaptive(minimum: tileMinWidth), spacing: 12, alignment: .topLeading)],
                      alignment: .leading, spacing: 12) {
                ForEach(stats, id: \.self) { view(for: $0) }
            }
        }
    }

    @ViewBuilder
    private func view(for stat: Stat) -> some View {
        switch stat {
        case .metric(let metric):
            tile(metric)
        case .adherence:
            self.stat(title: "Adherence",
                      value: "\(summary.completedScheduled) of \(summary.scheduled)",
                      detail: "scheduled sessions done")
        case .rpe:
            self.stat(title: "Avg session RPE",
                      value: (summary.avgSessionRPE ?? 0).formatted(.number.precision(.fractionLength(0...1))),
                      detail: "from \(summary.sessionRPECount) \(summary.sessionRPECount == 1 ? "session" : "sessions")")
        }
    }

    private func tile(_ metric: ReportMetric) -> some View {
        let current = metric.value(summary.metrics)
        let previous = metric.value(summary.previous)
        return stat(title: metric.title,
                    value: ReportFormat.value(current, metric: metric, unit: report.unit),
                    detail: ReportFormat.delta(current, previous: previous).map { "\($0) vs previous period" })
    }

    private func stat(title: String, value: String, detail: String?) -> some View {
        VStack(alignment: .leading, spacing: 2) {
            Text(title)
                .font(.caption)
                .foregroundStyle(.secondary)
            Text(value)
                .font(.title3.weight(.semibold))
                .monospacedDigit()
                .lineLimit(1)
                .minimumScaleFactor(0.6)
            if let detail {
                Text(detail)
                    .font(.caption2)
                    .foregroundStyle(.secondary)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .accessibilityElement(children: .combine)
    }
}

// MARK: - Chart

struct ReportBarChart: View {
    let report: HistoryReport
    let metric: ReportMetric
    let series: [ReportChartSeries]
    let bucketSize: ReportBucketSize

    @State private var selectedBucket: String?
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    private var showsYear: Bool { report.from.prefix(4) != report.to.prefix(4) }

    private func label(_ start: String) -> String {
        ReportFormat.bucketLabel(start, bucket: bucketSize, showsYear: showsYear)
    }

    /// Evenly spaced axis labels, fewer at larger text, so day buckets never
    /// collide. A categorical axis draws every category whatever
    /// `AxisMarks(values:)` is given, so the rest get a mark with no label.
    private var labelledBuckets: Set<String> {
        Set(ReportChart.axisLabelBuckets(report.buckets.map(\.start), maxLabels: dynamicTypeSize > .large ? 4 : 6))
    }

    var body: some View {
        Chart {
            ForEach(series) { s in
                ForEach(Array(report.buckets.enumerated()), id: \.offset) { i, bucket in
                    BarMark(
                        x: .value("Period", bucket.start),
                        y: .value(metric.title, s.values[i])
                    )
                    .foregroundStyle(by: .value("Series", s.label))
                    .cornerRadius(2)
                    .accessibilityLabel("\(s.label), \(label(bucket.start))")
                    .accessibilityValue(ReportFormat.value(s.values[i], metric: metric, unit: report.unit))
                    // Past a month of bars the table below is the accessible form.
                    .accessibilityHidden(report.buckets.count > 31)
                }
            }
            if let selectedBucket, let total = report.totals.first(where: { $0.bucket == selectedBucket }) {
                RuleMark(x: .value("Period", selectedBucket))
                    .foregroundStyle(Color.secondary.opacity(0.3))
                    .annotation(position: .top, overflowResolution: .init(x: .fit(to: .chart), y: .disabled)) {
                        VStack(alignment: .leading, spacing: 2) {
                            Text(label(selectedBucket))
                                .font(.caption2)
                                .foregroundStyle(.secondary)
                            Text(ReportFormat.value(metric.value(total), metric: metric, unit: report.unit))
                                .font(.caption.weight(.semibold))
                        }
                        .padding(6)
                        .background(.regularMaterial, in: RoundedRectangle(cornerRadius: 6))
                    }
            }
        }
        .chartForegroundStyleScale(domain: series.map(\.label), range: series.map { ReportPalette.color(slot: $0.colorSlot) })
        .chartLegend(series.count > 1 ? .visible : .hidden)
        .chartXSelection(value: $selectedBucket)
        .chartXAxis {
            AxisMarks(values: report.buckets.map(\.start)) { value in
                if let start = value.as(String.self), labelledBuckets.contains(start) {
                    AxisValueLabel(collisionResolution: .greedy) {
                        Text(label(start))
                    }
                }
            }
        }
        .chartYAxis {
            AxisMarks(position: .leading, values: .automatic(desiredCount: 4)) { value in
                AxisGridLine()
                AxisValueLabel {
                    if let v = value.as(Double.self) {
                        Text(ReportFormat.value(v, metric: metric, unit: report.unit))
                    }
                }
            }
        }
        // The axes have a fixed width to share; the table below scales fully.
        .dynamicTypeSize(...DynamicTypeSize.xxxLarge)
        .frame(height: 240)
    }
}

// MARK: - Table

/// One row per series, one column per bucket, and a totals row. On screen it
/// scrolls sideways once the buckets outgrow the width; in print each page
/// passes the slice of buckets it has room for.
struct ReportTable: View {
    let report: HistoryReport
    let metric: ReportMetric
    let series: [ReportChartSeries]
    let bucketSize: ReportBucketSize
    /// The bucket indices to show without scrolling; nil shows every bucket in a scroll view.
    var bucketRange: Range<Int>?

    private var showsYear: Bool { report.from.prefix(4) != report.to.prefix(4) }

    /// Every series the server sent, including those charted as Other; a
    /// charted series shows its colour so the table doubles as a legend.
    private struct Row: Identifiable {
        let id: String
        let name: String
        let slot: Int?
        let values: [Double]
    }

    private var rows: [Row] {
        let slots = Dictionary(uniqueKeysWithValues: series.compactMap { s in s.colorSlot.map { (s.id, $0) } })
        let labels = Dictionary(uniqueKeysWithValues: series.map { ($0.id, $0.label) })
        return report.series.map { s in
            let byBucket = Dictionary(s.values.map { ($0.bucket, metric.value($0.metrics)) }, uniquingKeysWith: +)
            return Row(id: s.key, name: labels[s.key] ?? s.name, slot: slots[s.key],
                       values: report.buckets.map { byBucket[$0.start] ?? 0 })
        }
    }

    var body: some View {
        if let bucketRange {
            grid(bucketRange)
        } else {
            ScrollView(.horizontal) {
                grid(report.buckets.indices)
            }
            .scrollIndicators(.visible)
        }
    }

    private func grid(_ columns: Range<Int>) -> some View {
        Grid(alignment: .trailing, horizontalSpacing: 16, verticalSpacing: 8) {
            GridRow {
                Text(metric.title)
                    .gridColumnAlignment(.leading)
                ForEach(report.buckets[columns], id: \.start) { b in
                    Text(ReportFormat.bucketLabel(b.start, bucket: bucketSize, showsYear: showsYear))
                }
            }
            .font(.caption.weight(.semibold))
            .foregroundStyle(.secondary)

            if report.dimension != ReportDimension.session.rawValue {
                ForEach(rows) { row in
                    GridRow {
                        HStack(spacing: 6) {
                            Circle()
                                .fill(ReportPalette.color(slot: row.slot))
                                .frame(width: 8, height: 8)
                                .accessibilityHidden(true)
                            Text(row.name)
                                .lineLimit(1)
                                .frame(maxWidth: bucketRange == nil ? 160 : 110, alignment: .leading)
                        }
                        ForEach(columns, id: \.self) { i in
                            Text(ReportFormat.value(row.values[i], metric: metric, unit: report.unit))
                                .monospacedDigit()
                        }
                    }
                    .font(.caption)
                }
                Divider()
            }

            GridRow {
                Text("Total")
                ForEach(report.totals[columns], id: \.bucket) { t in
                    Text(ReportFormat.value(metric.value(t), metric: metric, unit: report.unit))
                        .monospacedDigit()
                }
            }
            .font(.caption.weight(.semibold))
        }
        .padding(.vertical, 4)
    }
}
