import SwiftUI

/// History reports (ADR 047): what the trainee did per day, week or month,
/// counted by the dimension and metric they choose. Every control persists.
struct ReportsView: View {
    @AppStorage("weightUnit") private var weightUnit = "lb"
    @AppStorage("report.range") private var range: ReportRangePreset = .last4Weeks
    @AppStorage("report.bucket") private var bucket: ReportBucketSize = .week
    @AppStorage("report.dimension") private var dimension: ReportDimension = .session
    @AppStorage("report.metric") private var metric: ReportMetric = .sessions
    @AppStorage("report.weekStart") private var weekStart: ReportWeekStart = .monday
    /// Seconds since 1970; 0 until the user first picks a custom range.
    @AppStorage("report.customFrom") private var customFrom: Double = 0
    @AppStorage("report.customTo") private var customTo: Double = 0

    @StateObject private var model = ReportsViewModel()

    private var settings: ReportSettings {
        var s = ReportSettings(range: range, bucket: bucket, dimension: dimension, metric: metric, weekStart: weekStart)
        if customFrom > 0 { s.customFrom = Date(timeIntervalSince1970: customFrom) }
        if customTo > 0 { s.customTo = Date(timeIntervalSince1970: customTo) }
        return s
    }

    private var query: HistoryReportQuery {
        ReportsViewModel.query(settings: settings, unit: weightUnit, timeZone: .current)
    }

    private var shownMetric: ReportMetric { ReportsViewModel.effectiveMetric(metric, dimension: dimension) }

    var body: some View {
        List {
            Section {
                pickerRow("Range", selection: $range, value: range.title) {
                    ForEach(ReportRangePreset.allCases) { Text($0.title).tag($0) }
                }
                if range == .custom {
                    DatePicker("From", selection: dateBinding($customFrom, fallback: settings.customFrom),
                               in: ...Date(), displayedComponents: .date)
                    DatePicker("To", selection: dateBinding($customTo, fallback: settings.customTo),
                               in: ...Date(), displayedComponents: .date)
                }
                pickerRow("Group by", selection: $bucket, value: bucket.title) {
                    ForEach(ReportBucketSize.allCases) { Text($0.title).tag($0) }
                }
                pickerRow("Count", selection: $dimension, value: dimension.title) {
                    ForEach(ReportDimension.allCases) { Text($0.title).tag($0) }
                }
                pickerRow("Show", selection: metricBinding, value: shownMetric.title) {
                    ForEach(ReportsViewModel.availableMetrics(for: dimension)) { Text($0.title).tag($0) }
                }
                if bucket == .week {
                    pickerRow("Week starts", selection: $weekStart, value: weekStart.title) {
                        ForEach(ReportWeekStart.allCases) { Text($0.title).tag($0) }
                    }
                }
            } footer: {
                if let limit = rangeLimitNote {
                    Text(limit)
                }
            }

            Section {
                content
            }
        }
        .listStyle(.insetGrouped)
        .navigationTitle("Reports")
        .bugReportToolbarItem()
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            ToolbarItem(placement: .topBarTrailing) { exportMenu }
        }
        .task(id: query) { await model.load(query) }
        .refreshable { await model.load(query) }
    }

    @ViewBuilder
    private var content: some View {
        switch model.phase {
        case .loading:
            ProgressView()
                .frame(maxWidth: .infinity, minHeight: 200)
        case .failed(let message):
            ContentUnavailableView {
                Label("Couldn't Load", systemImage: "exclamationmark.triangle")
            } description: {
                Text(message)
            } actions: {
                Button("Try Again") { Task { await model.load(query) } }
                    .buttonStyle(.bordered)
            }
        case .empty:
            ContentUnavailableView {
                Label("No Sessions", systemImage: AppIcon.reports.systemImage)
            } description: {
                Text("You didn't log any sessions in this range.")
            } actions: {
                if let wider = ReportsViewModel.widened(range) {
                    Button("Widen Range") { range = wider }
                        .buttonStyle(.bordered)
                }
            }
        case .loaded(let report):
            ReportContent(report: report, metric: shownMetric)
                .padding(.vertical, 8)
                .opacity(model.isLoading ? 0.4 : 1)
                .overlay {
                    if model.isLoading { ProgressView() }
                }
                .animation(.default, value: model.isLoading)
        }
    }

    private var loadedReport: HistoryReport? {
        switch model.phase {
        case .loaded(let report): return report
        case .loading, .empty, .failed: return nil
        }
    }

    /// PDF of what's on screen, and the two CSV exports with the same parameters.
    private var exportMenu: some View {
        Menu {
            if let report = loadedReport {
                ShareLink(item: ReportPDFExport(report: report, metric: shownMetric),
                          preview: SharePreview(ReportDocument.filename(report))) {
                    Label("PDF", systemImage: "doc.richtext")
                }
            }
            ShareLink(item: ReportCSVExport(path: query.historyCSVPath, filename: query.historyCSVFilename),
                      preview: SharePreview(query.historyCSVFilename)) {
                Label("Report CSV", systemImage: "tablecells")
            }
            ShareLink(item: ReportCSVExport(path: query.setsCSVPath, filename: query.setsCSVFilename),
                      preview: SharePreview(query.setsCSVFilename)) {
                Label("Sets CSV", systemImage: "list.bullet.rectangle")
            }
        } label: {
            Label("Export", systemImage: "square.and.arrow.up")
        }
        .disabled(loadedReport == nil || model.isLoading)
    }

    /// The server's limits, said up front rather than applied silently.
    private var rangeLimitNote: String? {
        switch (range == .custom, bucket == .day) {
        case (true, true):
            return "Custom ranges cover at most \(ReportsViewModel.maxRangeYears) years, and daily reports the last \(ReportsViewModel.maxDayBuckets) days of it."
        case (true, false):
            return "Custom ranges cover at most \(ReportsViewModel.maxRangeYears) years, ending today at the latest."
        case (false, true):
            return "Daily reports cover at most the last \(ReportsViewModel.maxDayBuckets) days of the range."
        case (false, false):
            return nil
        }
    }

    /// The metric picker always shows a choice the dimension allows.
    private var metricBinding: Binding<ReportMetric> {
        Binding(get: { shownMetric }, set: { metric = $0 })
    }

    /// A menu picker whose selected value wraps instead of truncating, which
    /// a `.menu` Picker's single-line value does at accessibility sizes.
    private func pickerRow<Value: Hashable, Options: View>(
        _ title: String, selection: Binding<Value>, value: String, @ViewBuilder options: () -> Options
    ) -> some View {
        Menu {
            Picker(title, selection: selection, content: options)
                .pickerStyle(.inline)
        } label: {
            LabeledContent {
                HStack(spacing: 4) {
                    Text(value)
                        .multilineTextAlignment(.trailing)
                    Image(systemName: "chevron.up.chevron.down")
                        .imageScale(.small)
                        .accessibilityHidden(true)
                }
                .foregroundStyle(.secondary)
            } label: {
                Text(title)
                    .foregroundStyle(.primary)
            }
        }
    }

    private func dateBinding(_ storage: Binding<Double>, fallback: Date) -> Binding<Date> {
        Binding(
            get: { storage.wrappedValue > 0 ? Date(timeIntervalSince1970: storage.wrappedValue) : fallback },
            set: { storage.wrappedValue = $0.timeIntervalSince1970 }
        )
    }
}
