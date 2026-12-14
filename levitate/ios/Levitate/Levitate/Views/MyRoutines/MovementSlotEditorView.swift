import SwiftUI
import AuthKit

/// What a new slot is for, when the drill-down add flow already picked it.
enum MovementSlotTarget {
    case movement(id: String, name: String)
    case family(id: String, name: String, movementId: String?, movementName: String)
    case bodyArea([String])
}

/// Creates or edits a movement slot — "Any <movement>" (ADR 039): the shared
/// set ramp, which exercises to offer, and the default. Also a family slot —
/// "<Exercise> — any equipment" (ADR 040) — over the exercise's equipment
/// versions, with a weight per set for each equipment; and a body-area slot —
/// "Any <groups>" (ADR 041) — over the exercises that train those groups.
/// Tiers 1–2 (body area, movement) take no author weights: a movement slot
/// shows Loads only to keep or clear ones it already has.
struct MovementSlotEditorView: View {
    @Environment(\.dismiss) private var dismiss

    let workoutId: String
    /// The slot being edited; nil to add a new one.
    let existing: WorkoutExercise?
    let sections: [WorkoutSection]
    var onWorkoutReplaced: (String) -> Void
    var onSaved: (WorkoutExercise) -> Void
    /// Takes the slot out of its group; nil where that isn't offered.
    var onRemoveFromGroup: (() -> Void)?

    /// The group a new slot is added into, whose section it must keep.
    private let supersetId: String?
    private let lockedSection: String?
    private let lockedSectionId: String?
    @State private var movementId: String?
    /// Set for a family slot; its family is fixed.
    private let familyId: String?
    private let familyName: String?
    /// Set for a body-area slot; its groups are fixed.
    private let muscleGroups: [String]?
    @State private var movementName: String
    @State private var sectionId: String
    @State private var isOptional: Bool
    @State private var restDurationText: String
    @State private var notes: String
    @State private var draft: MovementSlotDraft
    /// Decided once, so clearing the last weight doesn't hide the fields.
    @State private var showsLoads: Bool
    @State private var exercises: [MovementSlotExercise] = []
    @State private var isLoadingExercises = false
    @State private var showMovementPicker = false
    @State private var isSubmitting = false
    @State private var errorMessage: String?

    private let setTypes = [("warmup", "Warm-up"), ("working", "Working")]

    init(workoutId: String, existing: WorkoutExercise? = nil, target: MovementSlotTarget? = nil,
         sections: [WorkoutSection], supersetId: String? = nil,
         lockedSection: String? = nil, lockedSectionId: String? = nil,
         onRemoveFromGroup: (() -> Void)? = nil,
         onWorkoutReplaced: @escaping (String) -> Void = { _ in },
         onSaved: @escaping (WorkoutExercise) -> Void) {
        self.workoutId = workoutId
        self.existing = existing
        self.onRemoveFromGroup = onRemoveFromGroup
        self.sections = WorkoutSection.ordered(sections)
        self.onWorkoutReplaced = onWorkoutReplaced
        self.onSaved = onSaved
        self.supersetId = existing?.supersetId ?? supersetId
        self.lockedSection = lockedSection
        self.lockedSectionId = lockedSectionId
        var movementId = existing?.movementId
        var movementName = existing?.movementName ?? ""
        var familyId = existing?.isFamilySlot == true ? existing?.familyId : nil
        var familyName = familyId == nil ? nil : existing?.exerciseName
        var muscleGroups = existing?.isBodyAreaSlot == true ? existing?.muscleGroups : nil
        switch target {
        case .movement(let id, let name):
            movementId = id
            movementName = name
        case .family(let id, let name, let familyMovementId, let familyMovementName):
            familyId = id
            familyName = name
            movementId = familyMovementId
            movementName = familyMovementName
        case .bodyArea(let groups):
            muscleGroups = groups
        case nil:
            break
        }
        self.familyId = familyId
        self.familyName = familyName
        self.muscleGroups = muscleGroups
        _movementId = State(initialValue: movementId)
        _movementName = State(initialValue: movementName)
        _sectionId = State(initialValue: lockedSectionId ?? WorkoutSection.selectedID(
            in: sections, sectionId: existing?.sectionId, legacyName: existing?.section ?? "main") ?? "")
        _isOptional = State(initialValue: existing?.isOptional ?? false)
        _restDurationText = State(initialValue: existing?.restDuration.map(String.init) ?? "")
        _notes = State(initialValue: existing?.notes ?? "")
        var draft = existing.map(MovementSlotDraft.init(exercise:)) ?? MovementSlotDraft()
        // Inside a group each set row is one round, so a new slot there starts with one.
        if existing == nil, supersetId != nil { draft.sets = Array(draft.sets.prefix(1)) }
        _draft = State(initialValue: draft)
        let slotKind = muscleGroups != nil ? "body_area" : familyId != nil ? "family" : "movement"
        _showsLoads = State(initialValue: draft.showsLoads(slotKind: slotKind))
    }

    private var isFamily: Bool { familyId != nil }

    private var isBodyArea: Bool { muscleGroups != nil }

    private var hasTarget: Bool { movementId != nil || isFamily || isBodyArea }

    private var title: String {
        if isBodyArea { return existing == nil ? SlotDrillDownCopy.newBodyAreaTitle : SlotDrillDownCopy.bodyAreaEditTitle }
        if isFamily { return FamilySlotCopy.editTitle }
        return existing == nil ? MovementSlotCopy.newTitle : MovementSlotCopy.editTitle
    }

    private var targetFooter: String {
        if isBodyArea { return SlotDrillDownCopy.bodyAreaPickerFooter }
        return isFamily ? FamilySlotCopy.pickerFooter : "The trainee picks which exercise of this movement to do."
    }

    private var visibleExercises: [MovementSlotExercise] {
        exercises.filter { !draft.hiddenExerciseIds.contains($0.id) }
    }

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    if let muscleGroups {
                        LabeledContent(SlotDrillDownCopy.bodyAreaTitle, value: MovementSlotCopy.bodyAreaTitle(muscleGroups))
                    } else if isFamily {
                        LabeledContent("Exercise", value: FamilySlotCopy.title(familyName ?? ""))
                    } else {
                        Button { showMovementPicker = true } label: {
                            HStack {
                                Text("Movement").foregroundStyle(.primary)
                                Spacer()
                                Text(movementName.isEmpty ? "Select…" : MovementSlotCopy.title(movementName))
                                    .foregroundStyle(movementName.isEmpty ? .secondary : .primary)
                                Image(systemName: "chevron.right")
                                    .font(.caption).foregroundStyle(.tertiary)
                            }
                        }
                    }
                    if lockedSection == nil {
                        Picker("Section", selection: $sectionId) {
                            ForEach(sections) { section in
                                Text(section.name).tag(section.id)
                            }
                        }
                    } else {
                        LabeledContent("Section", value: sections.first { $0.id == lockedSectionId }?.name
                                       ?? lockedSection?.capitalized ?? "")
                    }
                    Toggle("Optional", isOn: $isOptional)
                } footer: {
                    Text(targetFooter)
                }

                setsSection

                if hasTarget {
                    if showsLoads {
                        loadsSections
                    }
                    exercisesSection
                    defaultSection
                }

                Section {
                    TextField("Rest (seconds)", text: $restDurationText)
                        .keyboardType(.numberPad)
                } header: {
                    Text("Rest Override")
                } footer: {
                    Text("Leave blank to use the workout's default rest duration.")
                }

                Section("Notes (optional)") {
                    TextField("Any notes about this movement", text: $notes, axis: .vertical)
                        .lineLimit(3...6)
                }

                if WorkoutGroupAuthoring.offersRemoveFromGroup(supersetId: existing?.supersetId), let onRemoveFromGroup {
                    Section {
                        Button {
                            onRemoveFromGroup()
                            dismiss()
                        } label: {
                            Label(WorkoutGroupAuthoring.removeFromGroupTitle, systemImage: "rectangle.stack.badge.minus")
                        }
                        .accessibilityIdentifier("remove-from-group")
                    } footer: {
                        Text(WorkoutGroupAuthoring.removeFromGroupFooter)
                    }
                }
            }
            .navigationTitle(title)
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarLeading) { Button("Cancel") { dismiss() } }
                ToolbarItem(placement: .topBarTrailing) {
                    if isSubmitting {
                        ProgressView()
                    } else {
                        Button("Save") { submit() }
                            .disabled(!hasTarget || draft.sets.isEmpty)
                    }
                }
            }
            .alert("Save Failed", isPresented: Binding(
                get: { errorMessage != nil },
                set: { if !$0 { errorMessage = nil } }
            )) {
                Button("OK", role: .cancel) {}
            } message: {
                Text(errorMessage ?? "")
            }
            .task(id: movementId) { await loadExercises() }
            .onAppear {
                if !hasTarget { showMovementPicker = true }
            }
        }
        .sheet(isPresented: $showMovementPicker) {
            MovementPickerView { movement in
                if movement.id != movementId { draft.resetForNewMovement() }
                movementId = movement.id
                movementName = movement.name
            }
        }
    }

    // MARK: Sections

    private var setsSection: some View {
        Section {
            ForEach(Array(draft.sets.enumerated()), id: \.element.id) { index, _ in
                setRow(index)
            }
            .onDelete { draft.removeSets(at: $0) }
            Button {
                draft.addSet()
            } label: {
                Label("Add Set", systemImage: "plus")
            }
        } header: {
            Text("Sets")
        } footer: {
            Text(isBodyArea ? SlotDrillDownCopy.bodyAreaSetsFooter
                 : isFamily ? FamilySlotCopy.setsFooter : "Reps and reps in reserve are the same whichever exercise is picked.")
        }
    }

    private func setRow(_ index: Int) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack {
                Text("Set \(index + 1)").font(.subheadline.weight(.semibold))
                Spacer()
                Picker("Type", selection: $draft.sets[index].setType) {
                    ForEach(setTypes, id: \.0) { Text($1).tag($0) }
                }
                .labelsHidden()
            }
            HStack(spacing: 6) {
                Text("Reps").foregroundStyle(.secondary)
                numberField("8", text: $draft.sets[index].repsLo)
                Text("–")
                numberField("10", text: $draft.sets[index].repsHi)
                Spacer()
                Text("RIR").foregroundStyle(.secondary)
                numberField("1", text: $draft.sets[index].rirLo)
                Text("–")
                numberField("3", text: $draft.sets[index].rirHi)
            }
            .font(.subheadline)
        }
    }

    private func numberField(_ placeholder: String, text: Binding<String>) -> some View {
        TextField(placeholder, text: text)
            .keyboardType(.numberPad)
            .multilineTextAlignment(.center)
            .frame(width: 40)
            .textFieldStyle(.roundedBorder)
    }

    @ViewBuilder
    private var loadsSections: some View {
        let types = draft.equipmentTypes(exercises: exercises)
        if types.isEmpty && !isLoadingExercises {
            Section("Loads") {
                Text(isFamily ? FamilySlotCopy.noLoads : "None of this movement's exercises take a weight.")
                    .foregroundStyle(.secondary)
            }
        }
        ForEach(types, id: \.self) { equipment in
            Section {
                Picker("Unit", selection: Binding(
                    get: { draft.unit(for: equipment) },
                    set: { draft.setUnit($0, for: equipment) }
                )) {
                    Text("lb").tag("lb")
                    Text("kg").tag("kg")
                }
                .pickerStyle(.segmented)
                ForEach(Array(draft.sets.enumerated()), id: \.element.id) { index, row in
                    HStack {
                        Text("Set \(index + 1)")
                        Spacer()
                        TextField("—", text: Binding(
                            get: { draft.weightText(equipment: equipment, setID: row.id) },
                            set: { draft.setWeightText($0, equipment: equipment, setID: row.id) }
                        ))
                        .keyboardType(.decimalPad)
                        .multilineTextAlignment(.trailing)
                        .frame(width: 80)
                        Text(draft.unit(for: equipment)).foregroundStyle(.secondary)
                    }
                }
            } header: {
                Text("Loads · \(MovementSlotEquipment.label(equipment))")
            } footer: {
                if equipment == types.last {
                    Text(MovementSlotCopy.loadsFooter)
                }
            }
        }
    }

    private var exercisesSection: some View {
        Section {
            if isLoadingExercises {
                ProgressView()
            } else if exercises.isEmpty {
                Text(isBodyArea ? SlotDrillDownCopy.noBodyAreaExercises
                     : isFamily ? FamilySlotCopy.noVersions : "This movement has no exercises yet.").foregroundStyle(.secondary)
            }
            ForEach(exercises) { exercise in
                Toggle(isOn: Binding(
                    get: { !draft.hiddenExerciseIds.contains(exercise.id) },
                    set: { _ in draft.toggleHidden(exercise.id) }
                )) {
                    HStack(spacing: 12) {
                        PoseFigureIcon(pose: exercise.pose)
                        VStack(alignment: .leading, spacing: 2) {
                            Text(exercise.name)
                            // A family's versions are already named by their equipment.
                            let detail = [exercise.equipmentType.isEmpty || isFamily ? nil : MovementSlotEquipment.label(exercise.equipmentType),
                                          exercise.isCustom ? "Yours" : nil].compactMap { $0 }.joined(separator: " · ")
                            if !detail.isEmpty {
                                Text(detail).font(.caption).foregroundStyle(.secondary)
                            }
                        }
                    }
                }
            }
        } header: {
            Text(isFamily ? FamilySlotCopy.versionsHeader : "Exercises")
        } footer: {
            Text(isBodyArea ? SlotDrillDownCopy.bodyAreaExercisesFooter
                 : isFamily ? FamilySlotCopy.versionsFooter : MovementSlotCopy.exercisesFooter)
        }
    }

    private var defaultSection: some View {
        Section {
            Picker("Default", selection: $draft.defaultExerciseId) {
                Text(isFamily ? FamilySlotCopy.noDefault : MovementSlotCopy.noDefault).tag(String?.none)
                ForEach(visibleExercises) { exercise in
                    Text(exercise.name).tag(Optional(exercise.id))
                }
            }
        } footer: {
            Text(isFamily ? FamilySlotCopy.defaultFooter : MovementSlotCopy.defaultFooter)
        }
    }

    // MARK: Actions

    private func loadExercises() async {
        guard hasTarget else { exercises = []; return }
        isLoadingExercises = true
        async let catalog = try? APIClient.shared.fetchExercises()
        async let mine = try? APIClient.shared.fetchMyExercises()
        let (c, m) = await (catalog, mine)
        if let muscleGroups {
            async let movements = try? APIClient.shared.fetchMovements()
            async let muscles = try? APIClient.shared.fetchMuscles()
            let (mv, mu) = await (movements, muscles)
            exercises = SlotDrillDown.bodyAreaExercises(groups: muscleGroups, movements: mv ?? [], muscles: mu ?? [],
                                                        catalog: c ?? [], mine: m ?? [])
        } else if let familyId {
            exercises = MovementSlotExercise.of(familyId: familyId, catalog: c ?? [], mine: m ?? [])
        } else if let movementId {
            exercises = MovementSlotExercise.of(movementId: movementId, catalog: c ?? [], mine: m ?? [])
        }
        isLoadingExercises = false
    }

    private func submit() {
        guard hasTarget else { return }
        isSubmitting = true
        let trimmedNotes = notes.trimmingCharacters(in: .whitespaces)
        let selectedSection = sections.first { $0.id == sectionId }
        let section = lockedSection ?? selectedSection?.name ?? existing?.section ?? "main"
        let body: MovementSlotBody
        if let muscleGroups {
            body = MovementSlotBody(
                bodyArea: muscleGroups, section: section, sectionId: sectionId.isEmpty ? nil : sectionId,
                supersetId: supersetId, isOptional: isOptional, restDuration: Int(restDurationText),
                notes: trimmedNotes.isEmpty ? nil : trimmedNotes, videoURL: existing?.videoURL, draft: draft)
        } else {
            body = MovementSlotBody(
                movementId: movementId,
                movementName: movementName,
                familyId: familyId,
                familyName: familyName,
                section: section,
                sectionId: sectionId.isEmpty ? nil : sectionId,
                supersetId: supersetId,
                isOptional: isOptional,
                restDuration: Int(restDurationText),
                notes: trimmedNotes.isEmpty ? nil : trimmedNotes,
                videoURL: existing?.videoURL,
                draft: draft
            )
        }
        Task {
            do {
                let saved: WorkoutExercise
                if let existing {
                    saved = try await APIClient.shared.updateMovementSlot(workoutId: workoutId, exerciseId: existing.id, body: body)
                } else {
                    saved = try await APIClient.shared.addMovementSlot(workoutId: workoutId, body: body)
                }
                await MainActor.run { onSaved(saved); dismiss() }
            } catch {
                if let latest = await APIClient.shared.replacedWorkoutVersion(of: workoutId, after: error) {
                    await MainActor.run { onWorkoutReplaced(latest); dismiss() }
                    return
                }
                await MainActor.run {
                    errorMessage = error.localizedDescription
                    isSubmitting = false
                }
            }
        }
    }
}
