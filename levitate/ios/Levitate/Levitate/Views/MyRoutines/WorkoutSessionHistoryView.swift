import SwiftUI
import AuthKit

/// Per-workout history view: shows every completed session for a specific workout
/// (across all versions), with the workout version and exercise lineup used each time.
struct WorkoutSessionHistoryView: View {
    let workoutId: String
    let workoutName: String

    @State private var sessions = LoadState<[WorkoutHistorySummary]>()
    @State private var selectedSession: WorkoutHistorySummary?
    private let fetch: () async throws -> [WorkoutHistorySummary]

    init(
        workoutId: String,
        workoutName: String,
        fetch: (() async throws -> [WorkoutHistorySummary])? = nil
    ) {
        self.workoutId = workoutId
        self.workoutName = workoutName
        if let fetch {
            self.fetch = fetch
        } else {
            self.fetch = { try await APIClient.shared.fetchWorkoutHistory(workoutId: workoutId) }
        }
    }

    private static let dateFormatter: DateFormatter = {
        let f = DateFormatter()
        f.dateStyle = .medium
        f.timeStyle = .short
        return f
    }()

    var body: some View {
        LoadStateView(sessions, failedTitle: "Couldn't Load History", retry: load) { sessions in
            List(sessions) { session in
                Button { selectedSession = session } label: {
                    sessionRow(session)
                }
                .buttonStyle(.plain)
            }
            .listStyle(.insetGrouped)
        } empty: {
            ContentUnavailableView(
                "No Sessions Yet",
                systemImage: "clock.arrow.circlepath",
                description: Text("Completed sessions will appear here.")
            )
        }
        .navigationTitle("History")
        .bugReportToolbarItem()
        .navigationBarTitleDisplayMode(.inline)
        .task { await load() }
        .refreshable { await load() }
        .sheet(item: $selectedSession) { session in
            WorkoutLogDetailView(logID: session.id, title: session.workoutName)
        }
    }

    private func sessionRow(_ session: WorkoutHistorySummary) -> some View {
        VStack(alignment: .leading, spacing: 5) {
            HStack {
                if let date = session.parsedDate {
                    Text(Self.dateFormatter.string(from: date))
                        .font(.body.weight(.semibold))
                } else {
                    Text("Session")
                        .font(.body.weight(.semibold))
                }
                Spacer()
                Text(formatDuration(session.durationSeconds))
                    .font(.caption)
                    .foregroundStyle(.secondary)
            }

            HStack(spacing: 6) {
                PillBadge(text: "v\(session.workoutVersion)", color: Color.Theme.accent)

                if !session.exerciseNames.isEmpty {
                    Text(session.exerciseNames.joined(separator: ", "))
                        .font(.caption)
                        .foregroundStyle(.secondary)
                        .lineLimit(1)
                }
            }

            HStack(spacing: 12) {
                Label("\(session.setCount) sets", systemImage: "dumbbell")
                Label(session.sessionMode == "youLead" ? "You Lead" : "App Leads",
                      systemImage: "figure.run")
                if let notes = session.notes, !notes.isEmpty {
                    Label(notes, systemImage: "note.text")
                        .lineLimit(1)
                }
            }
            .font(.caption)
            .foregroundStyle(.tertiary)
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

    private func load() async {
        sessions.begin()
        do {
            sessions.finish(.success(try await fetch()))
        } catch {
            sessions.finish(.failure(error))
        }
    }
}
