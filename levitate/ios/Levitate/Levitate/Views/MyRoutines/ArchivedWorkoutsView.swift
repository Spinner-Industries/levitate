import SwiftUI
import AuthKit

/// The user's archived workouts. Each opens its detail, whose history,
/// logs and records stay reachable, and can be restored to the library.
struct ArchivedWorkoutsView: View {
    @State private var archived = LoadState<[Workout]>()
    @State private var restoreError: Error?
    private let fetchArchived: () async throws -> [Workout]
    private let onRestored: (Workout) -> Void

    init(
        fetchArchived: @escaping () async throws -> [Workout] = { try await APIClient.shared.fetchArchivedWorkouts() },
        onRestored: @escaping (Workout) -> Void = { _ in }
    ) {
        self.fetchArchived = fetchArchived
        self.onRestored = onRestored
    }

    var body: some View {
        LoadStateView(archived, failedTitle: "Couldn't Load Archived Workouts", retry: load) { workouts in
            List {
                ForEach(workouts) { workout in
                    HStack {
                        NavigationLink {
                            WorkoutDetailView(workoutId: workout.id, workoutName: workout.name)
                        } label: {
                            ListRow(workout.name) { ListRowPlaceholder(icon: .workout) }
                        }
                        Button("Restore") { restore(workout) }
                            .buttonStyle(.borderless)
                            .accessibilityLabel("Restore \(workout.name)")
                            .accessibilityIdentifier("restoreWorkoutButton")
                    }
                    .cardListRow()
                }
            }
            .listStyle(.plain)
        } empty: {
            ContentUnavailableView {
                Label("No Archived Workouts", systemImage: "archivebox")
            } description: {
                Text("Archive a workout from your library to put it away without losing its history.")
            }
        }
        .navigationTitle("Archived")
        .bugReportToolbarItem()
        .navigationBarTitleDisplayMode(.inline)
        .errorAlert("Couldn't Restore Workout", error: $restoreError)
        .task { await load() }
    }

    private func restore(_ workout: Workout) {
        Task {
            do {
                let restored = try await APIClient.shared.unarchiveWorkout(id: workout.id)
                archived.edit { $0.removeAll { $0.rootId == restored.rootId } }
                onRestored(restored)
            } catch {
                restoreError = error
            }
        }
    }

    private func load() async {
        archived.begin()
        do {
            archived.finish(.success(try await fetchArchived()))
        } catch {
            archived.finish(.failure(error))
        }
    }
}
