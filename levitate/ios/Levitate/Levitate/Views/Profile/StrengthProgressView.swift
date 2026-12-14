import SwiftUI
import Charts
import AuthKit

/// Strength progress (ADR 031 Task 12): each movement's fitted e1RM trend with
/// its 95% confidence band, the server's change classification in words, and
/// the qualifying-set count behind it. It shows the trend's slope, never
/// week-over-week deltas, which at a 4%-plus CV are mostly noise.
struct StrengthProgressView: View {
    @AppStorage("weightUnit") private var weightUnit = "lb"
    @State private var trends: [MovementTrend] = []
    @State private var bodyweight: [BodyweightEntry] = []
    @State private var isLoading = false
    @State private var loadError: String?

    var body: some View {
        Group {
            if isLoading && trends.isEmpty {
                ProgressView()
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
            } else if let msg = loadError {
                ContentUnavailableView(
                    "Couldn't Load",
                    systemImage: "exclamationmark.triangle",
                    description: Text(msg)
                )
            } else if trends.isEmpty {
                ContentUnavailableView(
                    "No Trends Yet",
                    systemImage: AppIcon.strength.systemImage,
                    description: Text("Log working sets with reps in reserve and your strength trends will appear here.")
                )
            } else {
                List {
                    Section {
                        ForEach(trends) { movement in
                            MovementTrendCard(movement: movement, bodyweight: bodyweight, unit: weightUnit)
                        }
                    } footer: {
                        Text("Estimated 1RM from your best qualifying set each session over the last eight weeks. The shaded band is the 95% confidence range of the trend.")
                    }
                }
                .listStyle(.insetGrouped)
            }
        }
        .navigationTitle("Strength")
        .bugReportToolbarItem()
        .navigationBarTitleDisplayMode(.inline)
        .task(id: weightUnit) { await load() }
        .refreshable { await load() }
    }

    private func load() async {
        isLoading = true
        loadError = nil
        defer { isLoading = false }
        // Bodyweight is only an overlay; a failure there never hides the trends.
        async let readings = try? APIClient.shared.listBodyweight()
        do {
            trends = StrengthProgress.sorted(try await APIClient.shared.listProgress(unit: weightUnit))
        } catch {
            loadError = "Failed to load progress."
        }
        bodyweight = await readings ?? []
    }
}

// MARK: - Card

private struct MovementTrendCard: View {
    let movement: MovementTrend
    let bodyweight: [BodyweightEntry]
    let unit: String

    private var trend: StrengthTrend { movement.trend }

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            Text(StrengthProgress.title(movement))
                .font(.headline)
            Label(StrengthProgress.headline(trend.classification), systemImage: StrengthProgress.symbol(trend.classification))
                .font(.subheadline.bold())
                .foregroundStyle(trend.classification == StrengthProgress.notEnoughData ? Color.secondary : Color.primary)
            Text(StrengthProgress.explanation(trend, unit: unit))
                .font(.subheadline)
                .foregroundStyle(.secondary)
                .fixedSize(horizontal: false, vertical: true)
            if let points = bandPoints, let range = trend.chartRange {
                TrendChart(points: points, range: range, overlay: overlay(points: points, range: range), unit: unit)
            }
            Text(StrengthProgress.basis(movement))
                .font(.caption)
                .foregroundStyle(.secondary)
        }
        .padding(.vertical, 4)
        .accessibilityElement(children: .combine)
    }

    /// Band points with parsed dates; nil when there is no band to draw, so the
    /// chart never appears as a bare line.
    private var bandPoints: [PlottedBandPoint]? {
        let points = (trend.band ?? []).enumerated().compactMap { i, p -> PlottedBandPoint? in
            p.parsedDate.map { PlottedBandPoint(id: i, date: $0, point: p) }
        }
        return points.count >= 2 ? points : nil
    }

    private func overlay(points: [PlottedBandPoint], range: ClosedRange<Double>) -> BodyweightOverlay? {
        guard let first = points.first?.date, let last = points.last?.date else { return nil }
        // The band's dates are session start times; include that whole last day.
        let end = Calendar.current.startOfDay(for: last).addingTimeInterval(24 * 60 * 60)
        let start = Calendar.current.startOfDay(for: first)
        return BodyweightOverlay(entries: bodyweight, from: start, to: end, unit: unit, e1rmRange: range)
    }
}

// MARK: - Chart

private struct PlottedBandPoint: Identifiable {
    let id: Int
    let date: Date
    let point: TrendBandPoint
}

private struct TrendChart: View {
    let points: [PlottedBandPoint]
    let range: ClosedRange<Double>
    let overlay: BodyweightOverlay?
    let unit: String
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            Chart {
                ForEach(points) { p in
                    AreaMark(
                        x: .value("Date", p.date),
                        yStart: .value("Lower", p.point.lower),
                        yEnd: .value("Upper", p.point.upper)
                    )
                    .foregroundStyle(Color.Theme.accent.opacity(0.2))
                }
                ForEach(points) { p in
                    LineMark(
                        x: .value("Date", p.date),
                        y: .value("e1RM", p.point.fitted),
                        series: .value("Series", "Trend")
                    )
                    .foregroundStyle(Color.Theme.accent)
                    .lineStyle(StrokeStyle(lineWidth: 2))
                }
                if let overlay {
                    ForEach(Array(overlay.points.enumerated()), id: \.offset) { _, p in
                        LineMark(
                            x: .value("Date", p.date),
                            y: .value("Bodyweight", overlay.position(p.weight)),
                            series: .value("Series", "Bodyweight")
                        )
                        .foregroundStyle(Color.secondary)
                        .lineStyle(StrokeStyle(lineWidth: 1.5, dash: [4, 3]))
                        PointMark(
                            x: .value("Date", p.date),
                            y: .value("Bodyweight", overlay.position(p.weight))
                        )
                        .foregroundStyle(Color.secondary)
                        .symbolSize(16)
                    }
                }
            }
            .chartYScale(domain: range)
            .chartXAxis {
                AxisMarks(values: .automatic(desiredCount: StrengthProgress.chartXAxisTickCount(at: dynamicTypeSize))) {
                    AxisGridLine()
                    AxisValueLabel(format: .dateTime.month(.abbreviated).day())
                }
            }
            .chartYAxis {
                AxisMarks(position: .leading, values: .automatic(desiredCount: yTicks))
                if let overlay {
                    AxisMarks(position: .trailing, values: .automatic(desiredCount: yTicks)) { value in
                        AxisValueLabel {
                            if let position = value.as(Double.self) {
                                Text(Bodyweight.formatted(overlay.weight(at: position)))
                            }
                        }
                    }
                }
            }
            .frame(height: StrengthProgress.chartPlotHeight(at: dynamicTypeSize))

            legendLayout {
                legend(color: Color.Theme.accent, text: "e1RM trend (\(unit))")
                if overlay != nil {
                    legend(color: .secondary, text: "Bodyweight (\(unit), right axis)")
                }
            }
            .font(.caption2)
            .foregroundStyle(.secondary)
        }
    }

    private var yTicks: Int { StrengthProgress.chartYAxisTickCount(at: dynamicTypeSize) }

    private var legendLayout: AnyLayout {
        StrengthProgress.chartLegendStacks(at: dynamicTypeSize)
            ? AnyLayout(VStackLayout(alignment: .leading, spacing: 4))
            : AnyLayout(HStackLayout(spacing: 12))
    }

    private func legend(color: Color, text: String) -> some View {
        HStack(alignment: .firstTextBaseline, spacing: 4) {
            Circle().fill(color).frame(width: 6, height: 6)
            Text(text)
                .fixedSize(horizontal: false, vertical: true)
        }
    }
}
