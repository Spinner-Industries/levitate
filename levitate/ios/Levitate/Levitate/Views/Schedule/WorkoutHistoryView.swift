import SwiftUI
import AuthKit

struct WorkoutHistoryView: View {
    @State private var state: LoadState<[WorkoutLogSummary]>
    @State private var selectedLog: WorkoutLogSummary?
    private let preloaded: Bool
    private let fetch: () async throws -> [WorkoutLogSummary]

    init(
        logs: [WorkoutLogSummary] = [],
        fetch: @escaping () async throws -> [WorkoutLogSummary] = { try await APIClient.shared.fetchWorkoutLogs() }
    ) {
        self._state = State(initialValue: logs.isEmpty ? .loading : .loaded(logs))
        self.preloaded = !logs.isEmpty
        self.fetch = fetch
    }

    private static let dateFormatter: DateFormatter = {
        let f = DateFormatter()
        f.dateStyle = .medium
        f.timeStyle = .short
        return f
    }()

    var body: some View {
        LoadStateView(state, failedTitle: "Couldn't Load History", retry: load) { logs in
            List {
                // Reports live with the history they summarise (ADR 047).
                Section {
                    NavigationLink {
                        ReportsView()
                    } label: {
                        Label("Reports", systemImage: AppIcon.reports.systemImage)
                    }
                    .accessibilityIdentifier("historyReportsRow")
                }
                Section {
                    ForEach(logs) { log in
                        Button { selectedLog = log } label: {
                            logRow(log)
                        }
                        .buttonStyle(.plain)
                    }
                }
            }
            .listStyle(.insetGrouped)
        } empty: {
            ContentUnavailableView(
                "No Workouts Yet",
                systemImage: "clock.arrow.circlepath",
                description: Text("Completed workouts will appear here.")
            )
        }
        .task { await load() }
        .refreshable { await load() }
        .sheet(item: $selectedLog) { log in
            WorkoutLogDetailView(logID: log.id, title: log.workoutName)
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
    }

    private func formatDuration(_ seconds: Int) -> String {
        let h = seconds / 3600
        let m = (seconds % 3600) / 60
        let s = seconds % 60
        if h > 0 { return String(format: "%dh %02dm", h, m) }
        if m > 0 { return String(format: "%dm %02ds", m, s) }
        return "\(s)s"
    }

    private func load() async {
        guard !preloaded else { return }
        state.begin()
        do {
            state.finish(.success(try await fetch()))
        } catch {
            state.finish(.failure(error))
        }
    }
}
