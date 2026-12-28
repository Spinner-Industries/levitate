import SwiftUI
import AuthKit

/// Logged workouts and, beside them, activities done outside a workout (a
/// ride, a day of climbing), newest first. Activities are cached for offline
/// use, and one added offline waits in `ActivityQueue` until it is sent.
struct WorkoutHistoryView: View {
    @State private var state: LoadState<[HistoryItem]>
    @State private var selectedLog: WorkoutLogSummary?
    @State private var selectedActivity: Activity?
    @State private var showAddActivity = false
    @State private var sports: [Sport] = []
    @State private var notice: String?
    /// Why the workouts are missing when only activities could be shown.
    @State private var loadNotice: String?
    private let preloaded: Bool
    private let fetch: () async throws -> [WorkoutLogSummary]
    private let fetchActivities: () async throws -> [Activity]

    init(
        logs: [WorkoutLogSummary] = [],
        fetch: @escaping () async throws -> [WorkoutLogSummary] = { try await APIClient.shared.fetchWorkoutLogs() },
        fetchActivities: @escaping () async throws -> [Activity] = { try await APIClient.shared.fetchActivities() }
    ) {
        self._state = State(initialValue: logs.isEmpty ? .loading : .loaded(logs.map(HistoryItem.log)))
        self.preloaded = !logs.isEmpty
        self.fetch = fetch
        self.fetchActivities = fetchActivities
    }

    private static let dateFormatter: DateFormatter = {
        let f = DateFormatter()
        f.dateStyle = .medium
        f.timeStyle = .short
        return f
    }()

    var body: some View {
        LoadStateView(state, failedTitle: "Couldn't Load History", retry: load) { items in
            List {
                // Reports live with the history they summarise.
                Section {
                    NavigationLink {
                        ReportsView()
                    } label: {
                        Label("Reports", systemImage: AppIcon.reports.systemImage)
                    }
                    .accessibilityIdentifier("historyReportsRow")
                    addActivityButton
                }
                if let note = loadNotice ?? notice {
                    Section { Text(note).font(.footnote).foregroundStyle(.secondary) }
                }
                Section {
                    ForEach(items) { item in
                        row(item)
                    }
                }
            }
            .listStyle(.insetGrouped)
        } empty: {
            ContentUnavailableView {
                Label("No Workouts Yet", systemImage: "clock.arrow.circlepath")
            } description: {
                Text("Completed workouts and activities will appear here.")
            } actions: {
                addActivityButton
            }
        }
        .task { await load() }
        // The sports list only labels rows, so it never holds up the history.
        .task {
            if let loaded = try? await APIClient.shared.fetchSports() { sports = loaded }
        }
        .refreshable { await load() }
        .sheet(item: $selectedLog) { log in
            WorkoutLogDetailView(logID: log.id, title: log.workoutName)
        }
        .sheet(item: $selectedActivity) { activity in
            ActivityDetailView(activity: activity, sports: sports) {
                Task { await load() }
            }
        }
        .sheet(isPresented: $showAddActivity) {
            ActivityEditorSheet(activity: nil, sports: sports) { outcome in
                if case .queued = outcome {
                    notice = "You're offline, so the activity will be sent when you're back online."
                } else {
                    notice = nil
                }
                Task { await load() }
            }
        }
    }

    private var addActivityButton: some View {
        Button { showAddActivity = true } label: {
            Label("Add Activity", systemImage: "figure.outdoor.cycle")
        }
        .accessibilityIdentifier("historyAddActivityRow")
    }

    @ViewBuilder
    private func row(_ item: HistoryItem) -> some View {
        switch item {
        case .log(let log):
            Button { selectedLog = log } label: {
                logRow(log)
            }
            .buttonStyle(.plain)
        case .activity(let activity):
            VStack(alignment: .leading, spacing: 4) {
                Button { selectedActivity = activity } label: {
                    ActivityHistoryRow(sport: activity.sport, name: activity.name, date: ActivityFormat.day(activity.localDate),
                                       durationSeconds: activity.durationSeconds, distanceMeters: activity.distanceMeters,
                                       sports: sports, climbsSummary: ClimbFormat.summary(activity.climbList))
                }
                .buttonStyle(.plain)
                .accessibilityIdentifier("historyActivityRow")
                // Its own element, apart from the row's button: Strava asks
                // every imported activity to link back, as "View on Strava".
                if let url = activity.sourceURL, let title = activity.sourceLinkTitle {
                    Link(title, destination: url)
                        .font(.caption.bold())
                        .buttonStyle(.borderless)
                        .padding(.leading, 40)
                        .accessibilityIdentifier("historyActivitySourceLink")
                } else if let label = activity.sourceLabel {
                    Text(label)
                        .font(.caption.bold())
                        .foregroundStyle(.secondary)
                        .padding(.leading, 40)
                        .accessibilityIdentifier("historyActivitySource")
                }
            }
        case .queued(let draft):
            ActivityHistoryRow(sport: draft.sport, name: draft.name, date: ActivityFormat.day(draft.localDate),
                               durationSeconds: draft.durationSeconds, distanceMeters: draft.distanceMeters,
                               sports: sports, waiting: true)
                .accessibilityIdentifier("historyQueuedActivityRow")
        }
    }

    private func logRow(_ log: WorkoutLogSummary) -> some View {
        VStack(alignment: .leading, spacing: 5) {
            HStack {
                Text(log.workoutID == nil ? "Free Form" : (log.workoutName.isEmpty ? "Workout" : log.workoutName))
                    .font(.body.weight(.semibold))
                Spacer()
                if let date = log.parsedDate {
                    Text(Self.dateFormatter.string(from: date))
                        .font(.caption)
                        .foregroundStyle(.secondary)
                }
            }
            HStack(spacing: 12) {
                Label(formatDuration(log.durationSeconds), systemImage: "clock")
                Label("\(log.setCount) sets", systemImage: "dumbbell")
            }
            .font(.caption)
            .foregroundStyle(.secondary)
            if let notes = log.notes, !notes.isEmpty {
                Text(notes)
                    .font(.caption)
                    .foregroundStyle(.tertiary)
                    .lineLimit(1)
            }
        }
        .padding(.vertical, 2)
        // A plain button takes taps only where its label draws, not in a Spacer.
        .contentShape(Rectangle())
    }

    private func formatDuration(_ seconds: Int) -> String {
        let h = seconds / 3600
        let m = (seconds % 3600) / 60
        let s = seconds % 60
        if h > 0 { return String(format: "%dh %02dm", h, m) }
        if m > 0 { return String(format: "%dm %02ds", m, s) }
        return "\(s)s"
    }

    /// Workouts must load; activities fall back to the cached list, so going
    /// offline never hides them, and queued ones are sent first when they can be.
    private func load() async {
        guard !preloaded else { return }
        state.begin()
        await ActivityQueue.shared.retryPending()
        let activities: [Activity]
        do {
            activities = try await fetchActivities()
            ActivityCache.shared.save(activities)
        } catch {
            activities = ActivityCache.shared.load() ?? []
        }
        let queued = ActivityQueue.shared.pending
        do {
            let logs = try await fetch()
            loadNotice = nil
            state.finish(.success(HistoryItem.merge(logs: logs, activities: activities, queued: queued)))
        } catch where !LoadFailure.isCancellation(error) && !(activities.isEmpty && queued.isEmpty) {
            // Offline, the activities on hand still show, with why the
            // workouts don't.
            loadNotice = "Your workouts couldn't be loaded. \(LoadFailure.message(for: error))"
            state.finish(.success(HistoryItem.merge(logs: [], activities: activities, queued: queued)))
        } catch {
            state.finish(.failure(error))
        }
    }
}
