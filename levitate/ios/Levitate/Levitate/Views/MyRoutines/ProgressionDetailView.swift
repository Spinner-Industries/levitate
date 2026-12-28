import SwiftUI
import AuthKit

struct ProgressionDetailView: View {
    @Environment(\.dismiss) private var dismiss

    var progression: Progression
    var onUpdated: (Progression) -> Void
    var onDeleted: (String) -> Void
    var onEnrolled: (EnrolledItem) -> Void
    var reportContext: ContentReportContext?

    @State private var current: Progression
    @State private var showEdit = false
    @State private var showDeleteConfirm = false
    @State private var deleteError: Error?
    @State private var weekToAddWorkout: WeekSelection?
    /// The picker's choice, saved once its sheet has gone so a failure's alert
    /// isn't lost to the dismissal.
    @State private var pickedWorkout: (workout: Workout, weekNumber: Int)?
    @State private var isSavingStructure = false
    @State private var saveError: Error?
    // Bumped when a save fails: rebuilds the List, whose swipe already took the row away.
    @State private var listVersion = 0
    @State private var showStartProgression = false

    init(progression: Progression, reportContext: ContentReportContext? = nil, onUpdated: @escaping (Progression) -> Void, onDeleted: @escaping (String) -> Void, onEnrolled: @escaping (EnrolledItem) -> Void) {
        self.progression = progression
        self.onUpdated = onUpdated
        self.onDeleted = onDeleted
        self.onEnrolled = onEnrolled
        self.reportContext = reportContext
        _current = State(initialValue: progression)
    }

    var body: some View {
        screenContent.diagnosticsScreen("ProgressionDetail")
    }

    @ViewBuilder private var screenContent: some View {
        List {
            headerSection
            weeksSection
            deleteSection
        }
        .id(listVersion)
        .listStyle(.insetGrouped)
        .navigationTitle(current.name)
        .bugReportToolbarItem()
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            ToolbarItem(placement: .topBarTrailing) {
                Menu {
                    Button { showEdit = true } label: {
                        Label("Edit", systemImage: "pencil")
                    }
                    Button { showStartProgression = true } label: {
                        Label("Start Program", systemImage: "play.fill")
                    }
                    if let reportContext {
                        ContentReportAction(context: reportContext)
                    }
                } label: {
                    Image(systemName: "ellipsis.circle")
                }
            }
        }
        .sheet(isPresented: $showStartProgression) {
            StartProgressionSheet(progression: current) { enrollment in
                onEnrolled(EnrolledItem(progression: current, enrollment: enrollment))
            }
        }
        .sheet(isPresented: $showEdit) {
            EditProgressionView(progression: current) { updated in
                current = updated
                onUpdated(updated)
            }
        }
        .sheet(item: $weekToAddWorkout, onDismiss: addPickedWorkout) { selection in
            WorkoutPickerSheet { workout in
                pickedWorkout = (workout, selection.weekNumber)
            }
        }
        .confirmationDialog(
            "Delete \"\(current.name)\"?",
            isPresented: $showDeleteConfirm,
            titleVisibility: .visible
        ) {
            Button("Delete", role: .destructive) { deleteProgression() }
        } message: {
            Text("This cannot be undone.")
        }
        .errorAlert("Couldn't Delete Progression", error: $deleteError)
        .errorAlert("Couldn't Save Progression", error: $saveError)
    }

    // MARK: - Sections

    private var headerSection: some View {
        Section("Details") {
            LabeledContent("Category", value: current.categoryLabel)
            LabeledContent("Difficulty", value: current.difficulty)
            LabeledContent("Duration", value: "\(current.totalWeeks) weeks · \(current.workoutsPerWeek) workouts/week")
            if let goal = current.goal, !goal.isEmpty {
                VStack(alignment: .leading, spacing: 4) {
                    Text("Goal").font(.caption).foregroundStyle(.secondary)
                    Text(goal)
                }
            }
            if let desc = current.description, !desc.isEmpty {
                VStack(alignment: .leading, spacing: 4) {
                    Text("Description").font(.caption).foregroundStyle(.secondary)
                    Text(desc).foregroundStyle(.secondary)
                }
            }
        }
    }

    @ViewBuilder
    private var weeksSection: some View {
        let total = max(1, current.totalWeeks)
        ForEach(1...total, id: \.self) { weekNumber in
            weekSection(weekNumber)
        }
    }

    private func weekSection(_ weekNumber: Int) -> some View {
        let entries = current.entriesForWeek(weekNumber)
        return Section {
            if entries.isEmpty {
                Button {
                    weekToAddWorkout = WeekSelection(weekNumber: weekNumber)
                } label: {
                    Label("Add Workout", systemImage: "plus")
                        .foregroundStyle(Color.Theme.accent)
                }
            } else {
                ForEach(entries) { entry in
                    HStack {
                        Image(systemName: AppIcon.workout.systemImage).foregroundStyle(.secondary)
                        Text(entry.name)
                        Spacer()
                    }
                }
                .onDelete { offsets in
                    removeWorkouts(from: weekNumber, at: offsets)
                }
                Button {
                    weekToAddWorkout = WeekSelection(weekNumber: weekNumber)
                } label: {
                    Label("Add Workout", systemImage: "plus")
                        .font(.subheadline)
                        .foregroundStyle(Color.Theme.accent)
                }
            }
        } header: {
            Text("Week \(weekNumber)")
        }
    }

    private var deleteSection: some View {
        Section {
            Button(role: .destructive) {
                showDeleteConfirm = true
            } label: {
                Label("Delete Progression", systemImage: "trash")
            }
        }
    }

    // MARK: - Actions

    private func addPickedWorkout() {
        guard let picked = pickedWorkout else { return }
        pickedWorkout = nil
        addWorkout(picked.workout, toWeek: picked.weekNumber)
    }

    private func addWorkout(_ workout: Workout, toWeek weekNumber: Int) {
        var structure = current.weeklyWorkouts
        let entry = ProgressionWorkoutEntry(
            workoutRootId: workout.rootId,
            version: workout.version,
            name: workout.name
        )
        var weekEntries = structure["week\(weekNumber)"] ?? []
        weekEntries.append(entry)
        structure["week\(weekNumber)"] = weekEntries
        saveStructure(structure)
    }

    private func removeWorkouts(from weekNumber: Int, at offsets: IndexSet) {
        var structure = current.weeklyWorkouts
        var weekEntries = structure["week\(weekNumber)"] ?? []
        weekEntries.remove(atOffsets: offsets)
        structure["week\(weekNumber)"] = weekEntries
        saveStructure(structure)
    }

    private func saveStructure(_ structure: [String: [ProgressionWorkoutEntry]]) {
        let newStructureJson = encodeProgressionStructure(structure)
        isSavingStructure = true
        Task {
            do {
                let updated = try await APIClient.shared.updateProgression(
                    id: current.id,
                    name: current.name,
                    description: current.description,
                    goal: current.goal,
                    category: current.category,
                    difficulty: current.difficulty,
                    totalWeeks: current.totalWeeks,
                    workoutsPerWeek: current.workoutsPerWeek,
                    structure: newStructureJson,
                    icon: current.icon
                )
                await MainActor.run {
                    current = updated
                    onUpdated(updated)
                    isSavingStructure = false
                }
            } catch {
                await MainActor.run {
                    isSavingStructure = false
                    saveError = error
                    listVersion += 1
                }
            }
        }
    }

    private func deleteProgression() {
        Task {
            deleteError = await ItemDeletion.run {
                try await APIClient.shared.deleteProgression(id: current.id)
            } onDeleted: {
                onDeleted(current.rootId)
                dismiss()
            }
        }
    }
}

// MARK: - Week selection wrapper (for sheet(item:))

private struct WeekSelection: Identifiable {
    let weekNumber: Int
    var id: Int { weekNumber }
}

// MARK: - Workout picker sheet

private struct WorkoutPickerSheet: View {
    @Environment(\.dismiss) private var dismiss
    var onSelected: (Workout) -> Void

    @State private var workouts: [Workout] = []
    @State private var searchText = ""
    @State private var isLoading = false

    var filtered: [Workout] {
        searchText.isEmpty ? workouts : workouts.filter {
            $0.name.localizedCaseInsensitiveContains(searchText)
        }
    }

    var body: some View {
        NavigationStack {
            Group {
                if isLoading {
                    ProgressView().frame(maxWidth: .infinity, maxHeight: .infinity)
                } else if filtered.isEmpty {
                    ContentUnavailableView(
                        "No Workouts",
                        systemImage: AppIcon.workout.systemImage,
                        description: Text(searchText.isEmpty ? "Create a workout first." : "No results for \"\(searchText)\".")
                    )
                } else {
                    List(filtered) { workout in
                        Button {
                            onSelected(workout)
                            dismiss()
                        } label: {
                            VStack(alignment: .leading, spacing: 2) {
                                Text(workout.name).foregroundStyle(.primary)
                                Text("\(workout.exerciseCount) exercise\(workout.exerciseCount == 1 ? "" : "s")")
                                    .font(.caption).foregroundStyle(.secondary)
                            }
                        }
                    }
                }
            }
            .navigationTitle("Select Workout")
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .searchable(text: $searchText, prompt: "Search workouts")
            .toolbar {
                ToolbarItem(placement: .topBarLeading) {
                    Button("Cancel") { dismiss() }
                }
            }
        }
        .task { await load() }
    }

    private func load() async {
        isLoading = true
        workouts = (try? await APIClient.shared.fetchMyWorkouts()) ?? []
        isLoading = false
    }
}
