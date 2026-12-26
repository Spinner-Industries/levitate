import SwiftUI
import Charts
import TipKit

/// The Progress tab: this week's sessions and volume against the last
/// twelve, the newest records, the bodyweight trend, and the detailed screens
/// that used to sit under Profile. Everyone also gets a Friends segment,
/// the feed of workouts the people they follow have shared.
struct ProgressOverviewView: View {
    enum Segment: String, CaseIterable, Hashable {
        case you, friends

        var title: String {
            switch self {
            case .you: return "You"
            case .friends: return "Friends"
            }
        }
    }

    @AppStorage("weightUnit") private var weightUnit = "lb"
    @AppStorage("report.weekStart") private var weekStart: ReportWeekStart = .monday
    @Environment(AppNavigation.self) private var navigation: AppNavigation?
    @State private var state = LoadState<ProgressOverviewData>()
    @State private var segment: Segment = .you
    @StateObject private var feedModel = FriendsFeedModel()
    @StateObject private var boardModel = WeeklyBoardModel()
    /// This visit's tip, decided once the You segment has loaded; nil when it may not show.
    @State private var strengthTip: ProgressStrengthTip?

    private static let strengthRowID = "strength"

    private let fetch: (String, ReportWeekStart) async throws -> ProgressOverviewData

    init(fetch: @escaping (String, ReportWeekStart) async throws -> ProgressOverviewData = {
        try await ProgressOverview.fetch(weightUnit: $0, weekStart: $1)
    }) {
        self.fetch = fetch
    }

    var body: some View {
        Group {
            if segment == .friends {
                FriendsFeedView(model: feedModel, board: boardModel)
            } else {
                overview
            }
        }
        .safeAreaInset(edge: .top, spacing: 0) {
            Picker("Show", selection: $segment) {
                ForEach(Segment.allCases, id: \.self) { segment in
                    Text(segment.title).tag(segment)
                }
            }
            .pickerStyle(.segmented)
            .padding(.horizontal)
            .padding(.vertical, 8)
            .pinnedBarBackground()
            .accessibilityIdentifier("progressSegment")
        }
        .navigationTitle("Progress")
        .bugReportToolbarItem()
        .navigationBarTitleDisplayMode(Theme.TypeScale.screenTitle)
        .onChange(of: navigation?.progressSegment, initial: true) { _, requested in
            guard let requested else { return }
            segment = requested
            navigation?.progressSegment = nil
        }
    }

    private var overview: some View {
        ScrollViewReader { proxy in
            List {
                switch state {
                case .loading:
                    Section {
                        ProgressView()
                            .frame(maxWidth: .infinity)
                    }
                case .failed(let error):
                    Section {
                        ContentUnavailableView {
                            Label("Couldn't Load Progress", systemImage: "exclamationmark.triangle")
                        } description: {
                            Text(LoadFailure.message(for: error))
                        } actions: {
                            Button("Retry") { Task { await load() } }
                                .buttonStyle(.borderedProminent)
                                .accessibilityIdentifier("loadStateRetry")
                        }
                    }
                case .empty:
                    Section { emptyState }
                case .loaded(let data):
                    thisWeekSection(data)
                    recordsSection(data)
                    bodyweightSection(data)
                }

                Section {
                    NavigationLink {
                        StrengthProgressView()
                            .onAppear(perform: ProgressStrengthTip.used)
                    } label: {
                        // On the label: on the link, setting the tip would replace
                        // the list's row, whose onDisappear would clear it again.
                        // Above the row: Checkpoints, which the tip names, is below it.
                        Label("Strength", systemImage: AppIcon.strength.systemImage)
                            .screenTip(strengthTip, arrowEdge: .bottom)
                    }
                    .accessibilityIdentifier("progressLink.strength")
                    // Put away and scrolled off, it stays away for this visit.
                    .onDisappear { strengthTip = nil }
                    .id(Self.strengthRowID)
                    NavigationLink {
                        RecordsAndBadgesView()
                    } label: {
                        Label("Records & Badges", systemImage: AppIcon.records.systemImage)
                    }
                    .accessibilityIdentifier("progressLink.records")
                    // Reports are free, so not tier-gated.
                    NavigationLink {
                        ReportsView()
                    } label: {
                        Label("Reports", systemImage: AppIcon.reports.systemImage)
                    }
                    .accessibilityIdentifier("progressLink.reports")
                    NavigationLink {
                        CheckpointsView()
                            .onAppear(perform: ProgressStrengthTip.used)
                    } label: {
                        Label("Checkpoints", systemImage: AppIcon.checkpoints.systemImage)
                    }
                    .accessibilityIdentifier("progressLink.checkpoints")
                    NavigationLink {
                        BodyweightView()
                    } label: {
                        Label("Bodyweight", systemImage: AppIcon.bodyweight.systemImage)
                    }
                    .accessibilityIdentifier("progressLink.bodyweight")
                } header: {
                    SectionHeader("Details", systemImage: "list.bullet")
                }
            }
            .listStyle(.insetGrouped)
            .onDisappear { strengthTip = nil }
            .task(id: "\(weightUnit)|\(weekStart.rawValue)") {
                await load()
                await beginTipVisit(proxy)
            }
            .refreshable { await load() }
        }
    }

    /// Progress's tip may show for this visit. Its row is below what the load
    /// brings, so it waits for that, and the list scrolls to the row first:
    /// a tip on a row off screen is cut off at the screen's edge.
    private func beginTipVisit(_ proxy: ScrollViewProxy) async {
        guard !Task.isCancelled, ScreenTips.mayShow(tourOnScreen: false) else { return }
        let tip = ProgressStrengthTip()
        // Once TipKit would show it: after a launch `status` does not yet say
        // that a tip was closed or used, and Progress never scrolls for one that was.
        for await shows in tip.shouldDisplayUpdates where shows {
            await show(tip, scrolling: proxy)
            return
        }
    }

    private func show(_ tip: ProgressStrengthTip, scrolling proxy: ScrollViewProxy) async {
        // The list lays out what was loaded, then settles on the row.
        try? await Task.sleep(for: .milliseconds(100))
        guard !Task.isCancelled else { return }
        proxy.scrollTo(Self.strengthRowID, anchor: .center)
        try? await Task.sleep(for: .milliseconds(300))
        guard !Task.isCancelled else { return }
        strengthTip = tip
    }

    private func load() async {
        state.begin()
        do {
            state.finish(.success(try await fetch(weightUnit, weekStart)), isEmpty: \.isEmpty)
        } catch {
            state.finish(.failure(error), isEmpty: \.isEmpty)
        }
    }

    // MARK: - Empty

    private var emptyState: some View {
        ContentUnavailableView {
            Label("Your Progress Starts Here", systemImage: AppIcon.progress.systemImage)
        } description: {
            Text("Finish a workout and this week's sessions and volume, your newest records and your bodyweight trend show up here.")
        } actions: {
            Button("Go to Train") { navigation?.selectedTab = .train }
                .buttonStyle(.borderedProminent)
                .accessibilityIdentifier("progressEmptyTrain")
            Button("Browse programs") { navigation?.browseLibrary(.progressions) }
                .buttonStyle(.bordered)
                .accessibilityIdentifier("progressEmptyLibrary")
        }
    }

    // MARK: - This week

    @ViewBuilder
    private func thisWeekSection(_ data: ProgressOverviewData) -> some View {
        if let week = data.thisWeek {
            Section {
                ViewThatFits(in: .horizontal) {
                    HStack(alignment: .firstTextBaseline, spacing: 24) {
                        stat("Sessions", value: "\(week.sessions)")
                        stat("Volume", value: ProgressOverview.volumeText(week.volume, unit: data.volumeUnit))
                        Spacer(minLength: 0)
                    }
                    VStack(alignment: .leading, spacing: 8) {
                        stat("Sessions", value: "\(week.sessions)")
                        stat("Volume", value: ProgressOverview.volumeText(week.volume, unit: data.volumeUnit))
                    }
                }
                .accessibilityElement(children: .combine)
                .accessibilityIdentifier("progressThisWeek")

                if let last = data.lastWeek,
                   let change = ProgressOverview.volumeChange(this: week.volume, last: last.volume) {
                    Text("\(change >= 0 ? "+" : "−")\(abs(change).formatted(.percent.precision(.fractionLength(0)))) volume vs last week")
                        .font(.subheadline)
                        .foregroundStyle(.secondary)
                }

                VolumeSparkline(weeks: data.weeks, unit: data.volumeUnit)
            } header: {
                SectionHeader("This Week", systemImage: "calendar")
            } footer: {
                Text("Weekly volume over the last \(ProgressOverview.windowWeeks) weeks and this one.")
            }
        }
    }

    private func stat(_ title: String, value: String) -> some View {
        VStack(alignment: .leading, spacing: 2) {
            Text(title)
                .font(.subheadline)
                .foregroundStyle(.secondary)
            Text(value)
                .font(.title2.bold().monospacedDigit())
        }
    }

    // MARK: - Records

    private func recordsSection(_ data: ProgressOverviewData) -> some View {
        Section {
            if data.records.isEmpty {
                Text("Log working sets and your personal records will appear here.")
                    .foregroundStyle(.secondary)
            } else {
                ForEach(data.records) { record in
                    VStack(alignment: .leading, spacing: 2) {
                        Text(record.exercise)
                            .font(.headline)
                        ViewThatFits(in: .horizontal) {
                            HStack(alignment: .firstTextBaseline) {
                                recordDetail(record)
                                Spacer()
                                recordDate(record)
                            }
                            VStack(alignment: .leading, spacing: 2) {
                                recordDetail(record)
                                recordDate(record)
                            }
                        }
                    }
                    .accessibilityElement(children: .combine)
                }
            }
        } header: {
            SectionHeader("Recent Records", systemImage: AppIcon.records.systemImage)
        }
    }

    private func recordDetail(_ record: RecentRecord) -> some View {
        Text("\(record.label): \(record.value)")
            .font(.subheadline.monospacedDigit())
    }

    private func recordDate(_ record: RecentRecord) -> some View {
        Text(RecordsAndBadgesModel.dateText(record.achievedAt))
            .font(.caption)
            .foregroundStyle(.secondary)
    }

    // MARK: - Bodyweight

    private func bodyweightSection(_ data: ProgressOverviewData) -> some View {
        Section {
            if let latest = data.bodyweight.last {
                VStack(alignment: .leading, spacing: 2) {
                    Text("\(Bodyweight.formatted(latest.weight)) \(weightUnit)")
                        .font(.title2.bold().monospacedDigit())
                    if let change = ProgressOverview.bodyweightChange(data.bodyweight) {
                        Text("\(ProgressOverview.bodyweightChangeText(change, unit: weightUnit)) over \(ProgressOverview.windowWeeks) weeks")
                            .font(.subheadline)
                            .foregroundStyle(.secondary)
                    }
                }
                .accessibilityElement(children: .combine)
                .accessibilityIdentifier("progressBodyweight")
                if data.bodyweight.count > 1 {
                    BodyweightSparkline(points: data.bodyweight)
                }
            } else {
                Text("No weigh-ins in the last \(ProgressOverview.windowWeeks) weeks.")
                    .foregroundStyle(.secondary)
            }
        } header: {
            SectionHeader("Bodyweight", systemImage: AppIcon.bodyweight.systemImage)
        }
    }
}

// MARK: - Sparklines

private struct VolumeSparkline: View {
    let weeks: [ProgressWeek]
    let unit: String
    @ScaledMetric(relativeTo: .body) private var height: CGFloat = 56

    var body: some View {
        Chart(weeks) { week in
            BarMark(
                x: .value("Week", week.start, unit: .weekOfYear),
                y: .value("Volume", week.volume)
            )
            .foregroundStyle(week.id == weeks.last?.id ? Color.Theme.accent : Color.Theme.accent.opacity(0.35))
            .accessibilityHidden(true)
        }
        .chartXAxis(.hidden)
        .chartYAxis(.hidden)
        .frame(height: height)
        // .accessibilityElement() alone still let Swift Charts expose one
        // element per range of bars; a representation replaces them.
        .accessibilityRepresentation {
            Text("Weekly volume")
                .accessibilityValue(summary)
                .accessibilityIdentifier("progressVolumeChart")
        }
    }

    private var summary: String {
        let peak = weeks.map(\.volume).max() ?? 0
        return "\(weeks.count) weeks, highest \(ProgressOverview.volumeText(peak, unit: unit))"
    }
}

private struct BodyweightSparkline: View {
    let points: [BodyweightPoint]
    @ScaledMetric(relativeTo: .body) private var height: CGFloat = 56

    var body: some View {
        Chart(points) { point in
            LineMark(x: .value("Date", point.date), y: .value("Weight", point.weight))
                .foregroundStyle(Color.Theme.accent)
                .interpolationMethod(.monotone)
            PointMark(x: .value("Date", point.date), y: .value("Weight", point.weight))
                .foregroundStyle(Color.Theme.accent)
                .symbolSize(16)
        }
        .chartYScale(domain: domain)
        .chartXAxis(.hidden)
        .chartYAxis(.hidden)
        .frame(height: height)
        .accessibilityHidden(true)
    }

    /// The readings' range with a little room, so a flat trend isn't a line
    /// along the chart's floor.
    private var domain: ClosedRange<Double> {
        let weights = points.map(\.weight)
        let low = weights.min() ?? 0, high = weights.max() ?? 1
        let pad = max((high - low) * 0.2, 1)
        return (low - pad)...(high + pad)
    }
}
