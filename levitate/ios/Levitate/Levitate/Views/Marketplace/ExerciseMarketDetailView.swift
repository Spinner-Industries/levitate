import SwiftUI
import AuthKit

struct ExerciseMarketDetailView: View {
    @EnvironmentObject var userSession: UserSession
    @Environment(\.dismiss) private var dismiss

    var onUpdated: (Exercise) -> Void = { _ in }
    var onDeleted: () -> Void = {}
    var onVersionAdded: (Exercise) -> Void = { _ in }

    @State private var current: Exercise
    @State private var showEdit = false
    @State private var showDeleteConfirm = false
    @State private var deleteError: Error?
    @State private var isCloning = false
    @State private var cloneSuccess = false
    @State private var cloneError: String?
    @State private var showAddVersion = false
    @State private var versionMessage: String?
    @State private var movement: Movement?
    @State private var showFlag = false

    init(exercise: Exercise, onUpdated: @escaping (Exercise) -> Void = { _ in }, onDeleted: @escaping () -> Void = {},
         onVersionAdded: @escaping (Exercise) -> Void = { _ in }) {
        _current = State(initialValue: exercise)
        self.onUpdated = onUpdated
        self.onDeleted = onDeleted
        self.onVersionAdded = onVersionAdded
    }

    var body: some View {
        List {
            PoseFigureSection(pose: current.pose, name: current.displayName)

            MuscleDiagramSection(movement: movement)

            Section("Details") {
                LabeledContent("Type", value: current.exerciseTypeLabel)
                if !current.aliases.isEmpty {
                    LabeledContent(ExerciseAliasCopy.alsoCalledLabel, value: ExerciseAliasCopy.alsoCalledList(current.aliases))
                }
                if !current.movementName.isEmpty {
                    LabeledContent("Movement", value: current.movementName)
                }
                if let label = current.equipmentLabel {
                    LabeledContent("Equipment", value: label)
                }
            }

            if current.exerciseType == "set" {
                Section("Sets & Reps") {
                    if let sets = current.suggestedSets {
                        LabeledContent("Suggested Sets", value: "\(sets)")
                    }
                    if let reps = current.suggestedReps {
                        LabeledContent("Suggested Reps", value: "\(reps)")
                    }
                }
            }

            if current.exerciseType == "timer" {
                Section("Timer") {
                    if let sets = current.suggestedSets {
                        LabeledContent("Suggested Sets", value: "\(sets)")
                    }
                    if let dur = current.suggestedDuration {
                        LabeledContent("Duration", value: formatDuration(dur))
                    }
                }
            }

            if current.exerciseType == "distance" {
                Section("Distance") {
                    if let sets = current.suggestedSets {
                        LabeledContent("Suggested Sets", value: "\(sets)")
                    }
                    if let dist = current.suggestedDistance, let unit = current.distanceUnit {
                        LabeledContent("Distance", value: "\(dist) \(unit)")
                    }
                }
            }

            if let notes = current.notes, !notes.isEmpty {
                Section("Notes") {
                    Text(notes).foregroundStyle(.secondary)
                }
            }

            if let url = current.youtubeSearchURL {
                Section("Video") {
                    Link(destination: url) {
                        Label("Search on YouTube", systemImage: "play.rectangle")
                    }
                }
            }

            Section {
                Button {
                    showAddVersion = true
                } label: {
                    Label(FamilySlotCopy.addVersionRow, systemImage: "plus.circle")
                }
            }

            if userSession.isAdmin {
                Section {
                    Button(role: .destructive) {
                        showDeleteConfirm = true
                    } label: {
                        Label("Delete Exercise", systemImage: "trash")
                    }
                }
            }
        }
        .task(id: current.movementId) { movement = await MovementCache.shared.movement(for: current) }
        .navigationTitle(current.name)
        .bugReportToolbarItem()
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            ToolbarItem(placement: .topBarTrailing) {
                HStack {
                    Button {
                        clone()
                    } label: {
                        if isCloning {
                            ProgressView()
                        } else {
                            Label("Clone", systemImage: "doc.on.doc")
                        }
                    }
                    .disabled(isCloning)

                    if userSession.isAdmin {
                        Button("Edit") { showEdit = true }
                    }
                }
            }
            if ExerciseFlagging.canFlag(current) {
                ToolbarItem(placement: .topBarTrailing) {
                    Button {
                        showFlag = true
                    } label: {
                        Label("Flag", systemImage: "flag")
                    }
                }
            }
        }
        .sheet(isPresented: $showFlag) {
            FlagCatalogItemSheet(itemName: current.displayName, categories: CatalogFlagCategory.allCases) { category, reason in
                try await APIClient.shared.flagExercise(id: current.id, category: category, reason: reason)
            }
        }
        .alert("Cloned to My Exercises", isPresented: $cloneSuccess) {
            Button("OK", role: .cancel) {}
        } message: {
            Text("A copy of \"\(current.name)\" has been added to your exercises.")
        }
        .alert("Could Not Clone", isPresented: Binding(
            get: { cloneError != nil },
            set: { if !$0 { cloneError = nil } }
        )) {
            Button("OK", role: .cancel) {}
        } message: {
            Text(cloneError ?? "")
        }
        .sheet(isPresented: $showAddVersion) {
            AddEquipmentVersionView(sourceExerciseId: current.id, exerciseName: current.familyName ?? current.name,
                                    movementName: current.movementName) { outcome in
                if case .created(let added) = outcome { onVersionAdded(added) }
                versionMessage = outcome.message
            }
        }
        .alert(FamilySlotCopy.addVersionTitle, isPresented: Binding(
            get: { versionMessage != nil },
            set: { if !$0 { versionMessage = nil } }
        )) {
            Button("OK", role: .cancel) {}
        } message: {
            Text(versionMessage ?? "")
        }
        .sheet(isPresented: $showEdit) {
            EditMarketExerciseView(exercise: current) { updated in
                current = updated
                onUpdated(updated)
            }
        }
        .confirmationDialog(
            "Delete \"\(current.name)\"?",
            isPresented: $showDeleteConfirm,
            titleVisibility: .visible
        ) {
            Button("Delete", role: .destructive) { deleteExercise() }
        } message: {
            Text("This cannot be undone.")
        }
        .errorAlert("Couldn't Delete Exercise", error: $deleteError)
    }

    private func clone() {
        isCloning = true
        Task {
            do {
                _ = try await APIClient.shared.cloneExercise(id: current.id, fromCatalog: true)
                await MainActor.run { cloneSuccess = true }
            } catch APIError.conflict(let msg) {
                await MainActor.run { cloneError = msg }
            } catch {
                await MainActor.run { cloneError = "Failed to clone. Please try again." }
            }
            await MainActor.run { isCloning = false }
        }
    }

    private func deleteExercise() {
        Task {
            deleteError = await ItemDeletion.run {
                try await APIClient.shared.adminDeleteExercise(id: current.id)
            } onDeleted: {
                onDeleted()
                dismiss()
            }
        }
    }

    private func formatDuration(_ seconds: Int) -> String {
        if seconds >= 60 {
            let m = seconds / 60
            let s = seconds % 60
            return s == 0 ? "\(m)m" : "\(m)m \(s)s"
        }
        return "\(seconds)s"
    }
}
