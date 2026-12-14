import SwiftUI
import AuthKit

enum CombinedWorkoutPickerModel {
    static func availableWorkouts(
        owned: [Workout],
        assigned: [Workout],
        excludedWorkoutIDs: Set<String>,
        searchText: String
    ) -> [Workout] {
        var seen: Set<String> = []
        return (owned + assigned).filter { workout in
            guard seen.insert(workout.id).inserted,
                  !excludedWorkoutIDs.contains(workout.id) else { return false }
            return searchText.isEmpty || workout.name.localizedCaseInsensitiveContains(searchText)
        }
    }
}

struct CombinedWorkoutPickerSheet: View {
    @Environment(\.dismiss) private var dismiss
    let excludedWorkoutIDs: Set<String>
    let onSelected: (Workout) -> Void

    @State private var ownedWorkouts: [Workout] = []
    @State private var assignedWorkouts: [Workout] = []
    @State private var searchText = ""
    @State private var isLoading = false

    private var filteredWorkouts: [Workout] {
        CombinedWorkoutPickerModel.availableWorkouts(
            owned: ownedWorkouts,
            assigned: assignedWorkouts,
            excludedWorkoutIDs: excludedWorkoutIDs,
            searchText: searchText
        )
    }

    var body: some View {
        NavigationStack {
            Group {
                if isLoading {
                    ProgressView().frame(maxWidth: .infinity, maxHeight: .infinity)
                } else if filteredWorkouts.isEmpty {
                    ContentUnavailableView(
                        "No Workouts",
                        systemImage: AppIcon.workout.systemImage,
                        description: Text(searchText.isEmpty ? "No other workouts are available." : "No matching workouts.")
                    )
                } else {
                    List(filteredWorkouts) { workout in
                        Button {
                            onSelected(workout)
                            dismiss()
                        } label: {
                            VStack(alignment: .leading, spacing: 2) {
                                Text(workout.name).foregroundStyle(.primary)
                                Text("\(workout.exerciseCount) exercise\(workout.exerciseCount == 1 ? "" : "s")")
                                    .font(.caption)
                                    .foregroundStyle(.secondary)
                            }
                        }
                    }
                }
            }
            .navigationTitle("Combine Workouts")
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .searchable(text: $searchText, prompt: "Search workouts")
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Cancel") { dismiss() }
                }
            }
        }
        .task {
            isLoading = true
            async let ownedFetch = APIClient.shared.fetchMyWorkouts()
            async let assignedFetch = APIClient.shared.fetchMyProfessionalWorkouts()
            ownedWorkouts = (try? await ownedFetch) ?? []
            assignedWorkouts = (try? await assignedFetch) ?? []
            isLoading = false
        }
    }
}
