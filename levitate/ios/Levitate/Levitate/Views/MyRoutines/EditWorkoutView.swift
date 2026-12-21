import SwiftUI
import AuthKit

struct EditWorkoutView: View {
    @Environment(\.dismiss) private var dismiss

    let workoutId: String
    var onSaved: (Workout) -> Void
    var onSectionsChanged: ([WorkoutSection]) -> Void
    /// Called after a section was deleted along with its exercises, so the
    /// caller's copy of the workout's exercises is out of date.
    var onSectionContentsDeleted: () -> Void
    /// Called with the newest version when an edit hit a version that was
    /// replaced while this screen was open; the screen then closes.
    var onWorkoutReplaced: (String) -> Void
    /// Saves Section Settings; UI tests run it without the API.
    var updateSection: WorkoutSectionUpdate

    @State private var name: String
    @State private var defaultSessionMode: String
    @State private var defaultRestDuration: Int
    @State private var setupDuration: Int
    @State private var selectedSportId: String?
    @State private var notes: String
    @State private var allSports: [Sport] = []
    @State private var isSubmitting = false
    @State private var errorMessage: String?
    @State private var sections: [WorkoutSection]
    @State private var sectionName = ""
    @State private var sectionToRename: WorkoutSection?
    @State private var showAddSection = false
    @State private var sectionAlertMessage: String?
    @State private var editMode: EditMode = .inactive
    @State private var replacedVersionID: String?
    /// Chosen for deletion in Section Settings; deleted once that sheet closes.
    @State private var sectionPendingDelete: WorkoutSection?
    /// Still holds exercises; waits on the confirmation to delete them too.
    @State private var sectionToDeleteWithContents: WorkoutSection?

    private let sessionModes = [("youLead", "You Lead"), ("appLeads", "App Leads")]

    init(workoutId: String, initialName: String, initialSessionMode: String,
         initialRestDuration: Int, initialSetupDuration: Int, initialSportId: String?,
         initialNotes: String?, initialSections: [WorkoutSection],
         onSectionsChanged: @escaping ([WorkoutSection]) -> Void,
         onSectionContentsDeleted: @escaping () -> Void = {},
         onWorkoutReplaced: @escaping (String) -> Void = { _ in },
         updateSection: @escaping WorkoutSectionUpdate = WorkoutSectionSettingsSheet.updateWithAPI,
         onSaved: @escaping (Workout) -> Void) {
        self.workoutId = workoutId
        self.onSaved = onSaved
        self.onSectionsChanged = onSectionsChanged
        self.onSectionContentsDeleted = onSectionContentsDeleted
        self.onWorkoutReplaced = onWorkoutReplaced
        self.updateSection = updateSection
        _name = State(initialValue: initialName)
        _defaultSessionMode = State(initialValue: initialSessionMode)
        _defaultRestDuration = State(initialValue: initialRestDuration)
        _setupDuration = State(initialValue: initialSetupDuration)
        _selectedSportId = State(initialValue: initialSportId)
        _notes = State(initialValue: initialNotes ?? "")
        _sections = State(initialValue: WorkoutSection.ordered(initialSections))
    }

    var body: some View {
        screenContent.diagnosticsScreen("EditWorkout")
    }

    @ViewBuilder private var screenContent: some View {
        NavigationStack {
            Form {
                Section("Workout") {
                    TextField("Name", text: $name)
                    Picker("Default Mode", selection: $defaultSessionMode) {
                        ForEach(sessionModes, id: \.0) { Text($1).tag($0) }
                    }
                }

                Section {
                    ForEach(sections) { section in
                        Button {
                            sectionToRename = section
                        } label: {
                            HStack {
                                Text(section.name).foregroundStyle(.primary)
                                SectionSessionModeChip(mode: section.sessionMode)
                                Spacer()
                                Image(systemName: "pencil").foregroundStyle(.secondary)
                            }
                        }
                    }
                    .onDelete(perform: deleteSections)
                    .onMove(perform: moveSections)

                    Button {
                        sectionName = ""
                        showAddSection = true
                    } label: {
                        Label("Add Section", systemImage: "plus.circle")
                    }
                } header: {
                    HStack {
                        Text("Sections")
                        Spacer()
                        Button(editMode == .active ? "Done" : "Reorder") {
                            withAnimation { editMode = editMode == .active ? .inactive : .active }
                        }
                        .textCase(nil)
                    }
                } footer: {
                    Text("Tap a section to edit or delete it.")
                }

                Section {
                    Stepper("\(defaultRestDuration)s rest between sets",
                            value: $defaultRestDuration, in: 0...300, step: 15)
                } header: {
                    Text("Default Rest Duration")
                }

                Section {
                    Stepper("\(setupDuration)s setup before first exercise",
                            value: $setupDuration, in: 0...120, step: 5)
                } header: {
                    Text("Setup Time")
                } footer: {
                    Text("Gives you time to get in position before the workout begins.")
                }

                if !allSports.isEmpty {
                    Section {
                        Picker("Sport", selection: $selectedSportId) {
                            Text("General / None").tag(String?.none)
                            ForEach(allSports) { sport in
                                Text(sport.label).tag(Optional(sport.id))
                            }
                        }
                    } header: {
                        Text("Target Sport")
                    } footer: {
                        Text("Optionally tag this workout for a specific sport.")
                    }
                }

                Section("Notes (optional)") {
                    TextField("Any notes about this workout", text: $notes, axis: .vertical)
                        .lineLimit(3...6)
                }

                if let errorMessage {
                    Section { Text(errorMessage).foregroundStyle(Color.Theme.danger) }
                }
            }
            .navigationTitle("Edit Workout")
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .environment(\.editMode, $editMode)
            .toolbar {
                ToolbarItem(placement: .topBarLeading) { Button("Cancel") { dismiss() } }
                ToolbarItem(placement: .topBarTrailing) {
                    Button("Save") { submit() }
                        .disabled(name.trimmingCharacters(in: .whitespaces).isEmpty || isSubmitting)
                }
            }
            .task { allSports = (try? await APIClient.shared.fetchSports()) ?? [] }
            .alert("Add Section", isPresented: $showAddSection) {
                TextField("Section name", text: $sectionName)
                Button("Cancel", role: .cancel) {}
                Button("Add") { addSection() }
                    .disabled(sectionName.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
            }
            .sheet(item: $sectionToRename, onDismiss: {
                // The section sheet found the workout replaced; close this one too.
                if let latest = replacedVersionID {
                    workoutReplaced(latest)
                } else if let section = sectionPendingDelete {
                    sectionPendingDelete = nil
                    deleteSection(section)
                }
            }) { section in
                WorkoutSectionSettingsSheet(workoutId: workoutId, section: section,
                                            update: updateSection,
                                            onWorkoutReplaced: { replacedVersionID = $0 },
                                            onDelete: { sectionPendingDelete = section }) { updated in
                    if let index = sections.firstIndex(where: { $0.id == updated.id }) {
                        sections[index] = updated
                    }
                    onSectionsChanged(sections)
                }
            }
            .confirmationDialog(
                "“\(sectionToDeleteWithContents?.name ?? "")” still has exercises. Delete them too?",
                isPresented: Binding(
                    get: { sectionToDeleteWithContents != nil },
                    set: { if !$0 { sectionToDeleteWithContents = nil } }
                ),
                titleVisibility: .visible,
                presenting: sectionToDeleteWithContents
            ) { section in
                Button("Delete Section and Exercises", role: .destructive) {
                    deleteSection(section, deletingContents: true)
                }
            }
            .alert("Could Not Update Sections", isPresented: Binding(
                get: { sectionAlertMessage != nil },
                set: { if !$0 { sectionAlertMessage = nil } }
            )) {
                Button("OK", role: .cancel) {}
            } message: {
                Text(sectionAlertMessage ?? "")
            }
        }
    }

    private func workoutReplaced(_ latest: String) {
        onWorkoutReplaced(latest)
        dismiss()
    }

    /// Hands the newest version to the caller and closes, when `error` is the
    /// 409 for an edit to a replaced version. Returns whether it did.
    private func handledReplacement(_ error: Error) async -> Bool {
        guard let latest = await APIClient.shared.replacedWorkoutVersion(of: workoutId, after: error) else { return false }
        await MainActor.run { workoutReplaced(latest) }
        return true
    }

    private func addSection() {
        let newName = sectionName.trimmingCharacters(in: .whitespacesAndNewlines)
        Task {
            do {
                let section = try await APIClient.shared.createWorkoutSection(workoutId: workoutId, name: newName)
                await MainActor.run {
                    sections.append(section)
                    sections = WorkoutSection.ordered(sections)
                    onSectionsChanged(sections)
                }
            } catch {
                if await handledReplacement(error) { return }
                let duplicate: Bool
                if case .conflict? = error as? APIError { duplicate = true } else { duplicate = false }
                await MainActor.run {
                    sectionAlertMessage = duplicate
                        ? "A section with that name already exists."
                        : "Failed to add the section. Please try again."
                }
            }
        }
    }

    private func deleteSections(at offsets: IndexSet) {
        guard let index = offsets.first else { return }
        deleteSection(sections[index])
    }

    /// Deletes an empty section at once. One that still holds exercises is
    /// refused by the API, and the athlete is asked whether to delete them too.
    private func deleteSection(_ section: WorkoutSection, deletingContents: Bool = false) {
        Task {
            do {
                try await APIClient.shared.deleteWorkoutSection(
                    workoutId: workoutId, sectionId: section.id, deletingContents: deletingContents)
                await MainActor.run {
                    sections.removeAll { $0.id == section.id }
                    onSectionsChanged(sections)
                    if deletingContents { onSectionContentsDeleted() }
                }
            } catch {
                if await handledReplacement(error) { return }
                let notEmpty: Bool
                if case .conflict? = error as? APIError { notEmpty = true } else { notEmpty = false }
                await MainActor.run {
                    if notEmpty && !deletingContents {
                        sectionToDeleteWithContents = section
                    } else {
                        sectionAlertMessage = "Failed to delete the section. Please try again."
                    }
                }
            }
        }
    }

    private func moveSections(from source: IndexSet, to destination: Int) {
        let previous = sections
        sections = WorkoutSection.moving(sections, from: source, to: destination)
        onSectionsChanged(sections)
        let ids = sections.map(\.id)
        Task {
            do {
                let updated = try await APIClient.shared.reorderWorkoutSections(workoutId: workoutId, sectionIds: ids)
                await MainActor.run {
                    sections = WorkoutSection.ordered(updated)
                    onSectionsChanged(sections)
                }
            } catch {
                if await handledReplacement(error) { return }
                await MainActor.run {
                    sections = previous
                    onSectionsChanged(sections)
                    sectionAlertMessage = "Failed to reorder sections. Please try again."
                }
            }
        }
    }

    private func submit() {
        isSubmitting = true
        errorMessage = nil
        let trimmedName = name.trimmingCharacters(in: .whitespaces)
        let trimmedNotes = notes.trimmingCharacters(in: .whitespaces)

        Task {
            do {
                let updated = try await APIClient.shared.updateWorkout(
                    id: workoutId,
                    name: trimmedName,
                    defaultSessionMode: defaultSessionMode,
                    defaultRestDuration: defaultRestDuration,
                    setupDuration: setupDuration,
                    notes: trimmedNotes.isEmpty ? nil : trimmedNotes,
                    sportId: selectedSportId
                )
                await MainActor.run { onSaved(updated); dismiss() }
            } catch {
                if await handledReplacement(error) { return }
                await MainActor.run {
                    if case .conflict(let message)? = error as? APIError {
                        errorMessage = message
                    } else {
                        errorMessage = "Failed to save. Please try again."
                    }
                    isSubmitting = false
                }
            }
        }
    }
}

/// Saves a section's name, Optional and How it runs: workout ID, section ID,
/// name, is optional, session mode.
typealias WorkoutSectionUpdate = (String, String, String, Bool, String?) async throws -> WorkoutSection

struct WorkoutSectionSettingsSheet: View {
    static let updateWithAPI: WorkoutSectionUpdate = { workoutId, sectionId, name, isOptional, sessionMode in
        try await APIClient.shared.updateWorkoutSection(
            workoutId: workoutId, sectionId: sectionId, name: name,
            isOptional: isOptional, sessionMode: sessionMode)
    }

    /// The How it runs choices.
    static let sessionModes: [(mode: String?, label: String)] = [
        (nil, "Athlete's choice"),
        (WorkoutSection.guided, "Guided"),
        (WorkoutSection.selfPaced, "Self-paced"),
    ]

    let workoutId: String
    let section: WorkoutSection
    var update: WorkoutSectionUpdate
    var onWorkoutReplaced: (String) -> Void
    /// The athlete chose Delete Section; the sheet closes and the caller deletes it.
    var onDelete: () -> Void
    var onSaved: (WorkoutSection) -> Void

    @Environment(\.dismiss) private var dismiss
    @State private var name: String
    @State private var isOptional: Bool
    @State private var sessionMode: String?
    @State private var isSubmitting = false
    @State private var errorMessage: String?

    init(workoutId: String, section: WorkoutSection, update: @escaping WorkoutSectionUpdate,
         onWorkoutReplaced: @escaping (String) -> Void,
         onDelete: @escaping () -> Void,
         onSaved: @escaping (WorkoutSection) -> Void) {
        self.workoutId = workoutId
        self.section = section
        self.update = update
        self.onWorkoutReplaced = onWorkoutReplaced
        self.onDelete = onDelete
        self.onSaved = onSaved
        _name = State(initialValue: section.name)
        _isOptional = State(initialValue: section.isOptional)
        _sessionMode = State(initialValue: section.sessionMode)
    }

    var body: some View {
        NavigationStack {
            Form {
                Section("Section") {
                    TextField("Name", text: $name)
                }
                Section {
                    Toggle("Optional", isOn: $isOptional)
                } footer: {
                    Text("Allow the entire section to be skipped during a guided workout.")
                }
                Section {
                    Picker("How it runs", selection: $sessionMode) {
                        ForEach(Self.sessionModes, id: \.label) { choice in
                            Text(choice.label).tag(choice.mode)
                        }
                    }
                    .pickerStyle(.inline)
                    .labelsHidden()
                    .accessibilityIdentifier("sectionSessionModePicker")
                } header: {
                    Text("How it runs")
                } footer: {
                    Text("Guided sections open step by step when the athlete reaches them. Self-paced sections stay in the list.")
                }
                Section {
                    Button("Delete Section", role: .destructive) {
                        onDelete()
                        dismiss()
                    }
                    .disabled(isSubmitting)
                    .accessibilityIdentifier("deleteSectionButton")
                }
                if let errorMessage {
                    Section { Text(errorMessage).foregroundStyle(Color.Theme.danger) }
                }
            }
            .navigationTitle("Section Settings")
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarLeading) { Button("Cancel") { dismiss() } }
                ToolbarItem(placement: .topBarTrailing) {
                    if isSubmitting {
                        ProgressView()
                    } else {
                        Button("Save") { save() }
                            .disabled(name.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
                    }
                }
            }
        }
    }

    private func save() {
        isSubmitting = true
        Task {
            do {
                let updated = try await update(
                    workoutId, section.id, name.trimmingCharacters(in: .whitespacesAndNewlines),
                    isOptional, sessionMode
                )
                await MainActor.run { onSaved(updated); dismiss() }
            } catch {
                if let latest = await APIClient.shared.replacedWorkoutVersion(of: workoutId, after: error) {
                    await MainActor.run { onWorkoutReplaced(latest); dismiss() }
                    return
                }
                let duplicate: Bool
                if case .conflict? = error as? APIError { duplicate = true } else { duplicate = false }
                await MainActor.run {
                    errorMessage = duplicate
                        ? "A section with that name already exists."
                        : "Failed to update the section. Please try again."
                    isSubmitting = false
                }
            }
        }
    }
}
