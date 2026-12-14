import SwiftUI
import AuthKit

struct SupersetBuilderSelection {
    private(set) var exerciseIds: Set<String> = []
    private(set) var activeSectionId: String?

    init(exerciseId: String? = nil, sectionId: String? = nil) {
        if let exerciseId, let sectionId {
            exerciseIds = [exerciseId]
            activeSectionId = sectionId
        }
    }

    func canSelect(sectionId: String) -> Bool {
        activeSectionId == nil || activeSectionId == sectionId
    }

    mutating func toggle(exerciseId: String, sectionId: String) {
        if exerciseIds.contains(exerciseId) {
            exerciseIds.remove(exerciseId)
            if exerciseIds.isEmpty {
                activeSectionId = nil
            }
        } else if canSelect(sectionId: sectionId) {
            exerciseIds.insert(exerciseId)
            activeSectionId = sectionId
        }
    }
}

enum SupersetContextActions {
    static func sameSectionSupersets(
        sectionId: String,
        supersets: [Superset],
        sections: [WorkoutSection]
    ) -> [Superset] {
        supersets.filter {
            WorkoutSection.selectedID(
                in: sections,
                sectionId: $0.sectionId,
                legacyName: $0.section
            ) == sectionId
        }
    }

    static let newExerciseItem = "New Exercise…"
    static let existingHeader = "Already in This Workout"

    /// The workout's exercises a group's "+" offers to bring in: those in the
    /// group's section that are in no group yet, in workout order. A Choose
    /// one group takes no optional exercise.
    static func joinableExercises(
        for superset: Superset,
        exercises: [WorkoutExercise],
        sections: [WorkoutSection]
    ) -> [WorkoutExercise] {
        let sectionId = WorkoutSection.selectedID(in: sections, sectionId: superset.sectionId, legacyName: superset.section)
        return exercises
            .filter { exercise in
                exercise.supersetId == nil
                    && WorkoutSection.selectedID(in: sections, sectionId: exercise.sectionId,
                                                 legacyName: exercise.section) == sectionId
                    && !(superset.groupKind == .choice && exercise.isOptional)
                    && WorkoutGroupAuthoring.canJoin(superset, exercise: exercise)
            }
            .sorted { $0.sortOrder < $1.sortOrder }
    }
}

struct SupersetBuilderSheet: View {
    let workoutId: String
    let sections: [WorkoutSection]
    let exercises: [WorkoutExercise]
    /// Called with the newest version when creating the superset hit a version
    /// that was replaced while this sheet was open; the sheet then closes.
    var onWorkoutReplaced: (String) -> Void
    var onCreated: (WorkoutDetail) -> Void

    @Environment(\.dismiss) private var dismiss
    @State private var selection = SupersetBuilderSelection()
    @State private var groupKind: SupersetGroupKind = .superset
    @State private var setupText = "0"
    @State private var isSubmitting = false
    @State private var errorMessage: String?

    init(
        workoutId: String,
        sections: [WorkoutSection],
        exercises: [WorkoutExercise],
        initialSelection: SupersetBuilderSelection = SupersetBuilderSelection(),
        onWorkoutReplaced: @escaping (String) -> Void = { _ in },
        onCreated: @escaping (WorkoutDetail) -> Void
    ) {
        self.workoutId = workoutId
        self.sections = sections
        self.exercises = exercises
        self.onWorkoutReplaced = onWorkoutReplaced
        self.onCreated = onCreated
        _selection = State(initialValue: initialSelection)
    }

    /// The full title must fit between Cancel + bug report and Create. Shrinking
    /// it (#2302) and breaking it onto two lines (#2315) both still truncated
    /// "New Choose One Group", because the principal item gets one line of the
    /// width left by the widest side — so Cancel is an icon, narrowing that side.
    static func title(for kind: SupersetGroupKind) -> String {
        kind == .choice ? "New Choose One Group" : "New Superset"
    }

    private var selectableExercises: [WorkoutExercise] {
        exercises.filter { $0.supersetId == nil }
    }

    private var selectedExercises: [WorkoutExercise] {
        selectableExercises.filter { selection.exerciseIds.contains($0.id) }
    }

    private var canCreate: Bool {
        selection.exerciseIds.count >= 2 && WorkoutGroupAuthoring.canCreate(
            kind: groupKind,
            selectedCount: selection.exerciseIds.count,
            containsOptionalExercise: selectedExercises.contains(where: \.isOptional)
        ) && Superset.isValidSetupSec(Int(setupText))
    }

    var body: some View {
        NavigationStack {
            Group {
                if selectableExercises.isEmpty {
                    ContentUnavailableView(
                        "No Exercises Available",
                        systemImage: AppIcon.exercise.systemImage,
                        description: Text("Add exercises to this workout before creating a group.")
                    )
                } else {
                    List {
                        Section {
                            Picker("Kind", selection: $groupKind) {
                                Text(SupersetGroupKind.superset.defaultName).tag(SupersetGroupKind.superset)
                                Text(SupersetGroupKind.choice.defaultName).tag(SupersetGroupKind.choice)
                            }
                            .pickerStyle(.segmented)
                        } footer: {
                            if groupKind == .choice && selectedExercises.contains(where: \.isOptional) {
                                Text("Clear Optional on each exercise before grouping it as Choose one.")
                                    .foregroundStyle(Color.Theme.danger)
                            }
                        }
                        Section {
                            HStack {
                                Text("Setup time (seconds)")
                                Spacer()
                                TextField("0", text: $setupText)
                                    .keyboardType(.numberPad)
                                    .multilineTextAlignment(.trailing)
                                    .frame(width: 60)
                                    .accessibilityIdentifier("groupSetupTimeField")
                            }
                        } footer: {
                            Text(Superset.setupFooter)
                        }
                        ForEach(WorkoutSection.ordered(sections)) { section in
                            let sectionExercises = selectableExercises.filter {
                                WorkoutSection.selectedID(
                                    in: sections,
                                    sectionId: $0.sectionId,
                                    legacyName: $0.section
                                ) == section.id
                            }
                            if !sectionExercises.isEmpty {
                                Section(section.name) {
                                    ForEach(sectionExercises) { exercise in
                                        exerciseButton(exercise, sectionId: section.id)
                                    }
                                }
                            }
                        }
                    }
                }
            }
            .navigationTitle(Self.title(for: groupKind))
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .principal) {
                    Text(Self.title(for: groupKind))
                        .font(.headline)
                        .lineLimit(1)
                        .minimumScaleFactor(0.7)
                        .allowsTightening(true)
                        .accessibilityAddTraits(.isHeader)
                }
                ToolbarItem(placement: .topBarLeading) {
                    Button("Cancel", systemImage: "xmark") { dismiss() }
                        .labelStyle(.iconOnly)
                }
                ToolbarItem(placement: .topBarTrailing) {
                    Button("Create") { createSuperset() }
                        .disabled(!canCreate || isSubmitting)
                }
            }
            .alert("Could Not Create Group", isPresented: Binding(
                get: { errorMessage != nil },
                set: { if !$0 { errorMessage = nil } }
            )) {
                Button("OK", role: .cancel) {}
            } message: {
                Text(errorMessage ?? "")
            }
        }
    }

    private func exerciseButton(_ exercise: WorkoutExercise, sectionId: String) -> some View {
        let isSelected = selection.exerciseIds.contains(exercise.id)
        let canSelect = selection.canSelect(sectionId: sectionId)

        return Button {
            selection.toggle(exerciseId: exercise.id, sectionId: sectionId)
        } label: {
            HStack {
                VStack(alignment: .leading, spacing: 3) {
                    Text(exercise.exerciseName)
                        .foregroundStyle(.primary)
                    if !exercise.summaryLine.isEmpty {
                        Text(exercise.summaryLine)
                            .font(.caption)
                            .foregroundStyle(.secondary)
                    }
                }
                Spacer()
                Image(systemName: isSelected ? "checkmark.circle.fill" : "circle")
                    .foregroundStyle(isSelected ? Color.Theme.accent : Color.secondary)
                    .font(.title3)
            }
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .disabled(!canSelect)
        .opacity(canSelect ? 1 : 0.35)
    }

    private func createSuperset() {
        guard let sectionId = selection.activeSectionId,
              let section = sections.first(where: { $0.id == sectionId }) else { return }
        let exerciseIds = selectedExercises.map(\.id)
        let groupKind = groupKind
        let setupSec = Int(setupText) ?? 0

        isSubmitting = true
        Task {
            do {
                let updated = try await APIClient.shared.createSupersetWithExercises(
                    workoutId: workoutId,
                    name: "",
                    section: section.name,
                    sectionId: section.id,
                    groupKind: groupKind,
                    setupSec: setupSec,
                    exerciseIds: exerciseIds
                )
                await MainActor.run {
                    onCreated(updated)
                    dismiss()
                }
            } catch {
                if let latest = await APIClient.shared.replacedWorkoutVersion(of: workoutId, after: error) {
                    await MainActor.run { onWorkoutReplaced(latest); dismiss() }
                    return
                }
                await MainActor.run {
                    errorMessage = "Failed to create group. Please try again."
                    isSubmitting = false
                }
            }
        }
    }
}
