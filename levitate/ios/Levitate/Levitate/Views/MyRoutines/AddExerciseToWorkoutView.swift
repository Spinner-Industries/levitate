import SwiftUI
import AuthKit

struct AddExerciseToWorkoutFlow {
    enum Step: Equatable {
        case selectExercise
        case details
    }

    private(set) var step: Step = .selectExercise
    private(set) var selectedExercise: Exercise?
    /// "Choose equipment during the workout". Every pick resets it
    /// to the default, so re-picking on the details screen keeps the shape the
    /// author started from.
    var chooseEquipmentLater: Bool
    private let chooseEquipmentLaterByDefault: Bool

    init(chooseEquipmentLaterByDefault: Bool = true) {
        self.chooseEquipmentLaterByDefault = chooseEquipmentLaterByDefault
        chooseEquipmentLater = chooseEquipmentLaterByDefault
    }

    mutating func select(_ exercise: Exercise) {
        selectedExercise = exercise
        step = .details
        chooseEquipmentLater = chooseEquipmentLaterByDefault
    }
}

struct AddExerciseToWorkoutView: View {
    @Environment(\.dismiss) private var dismiss

    let workoutId: String
    let sections: [WorkoutSection]
    var supersetId: String?
    var lockedSection: String?
    var lockedSectionId: String?
    /// An exact exercise already picked by the drill-down add flow:
    /// the screen opens on its details, adding that equipment.
    var initialExercise: Exercise?
    /// Called with the newest version when the add hit a version that was
    /// replaced while this screen was open; the screen then closes.
    var onWorkoutReplaced: (String) -> Void
    var onAdded: (WorkoutExercise) -> Void

    @State private var flow: AddExerciseToWorkoutFlow
    @State private var sectionId: String
    @State private var suggestedSetsText = ""
    @State private var suggestedRepsText = ""
    @State private var restDurationText = ""
    @State private var notes = ""
    private enum ActiveSheet: Identifiable {
        case exercisePicker, camera
        var id: Self { self }
    }
    @State private var activeSheet: ActiveSheet?

    @State private var isSubmitting = false
    @State private var errorMessage: String?
    @State private var showPTWarning = false
    @State private var photoData: Data?
    @State private var videoURLText = ""
    /// Families of the selected exercise's movement, to tell whether it has
    /// more than one equipment version.
    @State private var families: [ExerciseFamily] = []
    @State private var appliedInitialExercise = false

    // MARK: - Clinical caution detection

    private static let cautionKeywords = [
        "avoid", "caution", "contraindicated", "consult", "pain", "injury",
        "modification", "warning", "do not", "not recommended", "beware",
        "precaution", "sensitive", "risk"
    ]

    private static func hasClinicalCaution(_ notes: String) -> Bool {
        let lower = notes.lowercased()
        return cautionKeywords.contains { lower.contains($0) }
    }

    private static let ptWarningsDismissedKey = "ptWarningsDismissed"

    private func hasSeenPTWarning(for movementId: String) -> Bool {
        let dismissed = UserDefaults.standard.stringArray(forKey: Self.ptWarningsDismissedKey) ?? []
        return dismissed.contains(movementId)
    }

    private func dismissPTWarning() {
        showPTWarning = false
        if let movementId = selectedExercise?.movementId {
            var dismissed = UserDefaults.standard.stringArray(forKey: Self.ptWarningsDismissedKey) ?? []
            if !dismissed.contains(movementId) {
                dismissed.append(movementId)
                UserDefaults.standard.set(dismissed, forKey: Self.ptWarningsDismissedKey)
            }
        }
    }

    init(workoutId: String, sections: [WorkoutSection], supersetId: String? = nil,
         lockedSection: String? = nil, lockedSectionId: String? = nil,
         initialExercise: Exercise? = nil, chooseEquipmentLaterByDefault: Bool = true,
         onWorkoutReplaced: @escaping (String) -> Void = { _ in },
         onAdded: @escaping (WorkoutExercise) -> Void) {
        self.workoutId = workoutId
        self.sections = WorkoutSection.ordered(sections)
        self.supersetId = supersetId
        self.lockedSection = lockedSection
        self.lockedSectionId = lockedSectionId
        self.initialExercise = initialExercise
        var flow = AddExerciseToWorkoutFlow(chooseEquipmentLaterByDefault: chooseEquipmentLaterByDefault)
        if let initialExercise { flow.select(initialExercise) }
        _flow = State(initialValue: flow)
        self.onWorkoutReplaced = onWorkoutReplaced
        self.onAdded = onAdded
        let defaultSection = sections.first { $0.id == lockedSectionId }
            ?? sections.first { $0.name.lowercased() == "main" }
            ?? WorkoutSection.ordered(sections).first
        _sectionId = State(initialValue: lockedSectionId ?? defaultSection?.id ?? "")
    }

    var body: some View {
        if flow.step == .selectExercise {
            ExercisePickerView(dismissOnSelection: false, onCancel: { dismiss() }) { exercise in
                selectExercise(exercise)
            }
        } else {
            detailsView
        }
    }

    private var detailsView: some View {
        NavigationStack {
            Form {
                Section {
                    Button {
                        activeSheet = .exercisePicker
                    } label: {
                        HStack {
                            Text("Exercise").foregroundStyle(.primary)
                            Spacer()
                            PoseFigureIcon(pose: selectedExercise?.pose) { EmptyView() }
                            Text(selectedExercise?.displayName ?? "Select…")
                                .foregroundStyle(selectedExercise == nil ? .secondary : .primary)
                            Image(systemName: "chevron.right")
                                .font(.caption).foregroundStyle(.tertiary)
                        }
                    }
                    if let exercise = selectedExercise, !exercise.summaryLine.isEmpty {
                        Text(exercise.summaryLine)
                            .font(.caption)
                            .foregroundStyle(.secondary)
                    }
                    if offersEquipmentChoice {
                        Toggle(FamilySlotCopy.chooseEquipmentToggle, isOn: $flow.chooseEquipmentLater)
                    }
                } footer: {
                    if offersEquipmentChoice {
                        Text(FamilySlotCopy.chooseEquipmentFooter)
                    }
                }

                if showPTWarning {
                    Section {
                        HStack(alignment: .top, spacing: 10) {
                            Image(systemName: "person.fill.questionmark")
                                .foregroundStyle(Color.Theme.Palette.indigo)
                                .font(.title3)
                            VStack(alignment: .leading, spacing: 4) {
                                Text("Talk to your PT")
                                    .font(.subheadline.bold())
                                    .foregroundStyle(Color.Theme.Palette.indigo)
                                Text("This movement has clinical notes. Check in with your physical therapist before adding it to your routine.")
                                    .font(.caption)
                                    .foregroundStyle(.secondary)
                            }
                            Spacer()
                            Button {
                                dismissPTWarning()
                            } label: {
                                Image(systemName: "xmark")
                                    .font(.caption.bold())
                                    .foregroundStyle(.secondary)
                            }
                            .buttonStyle(.plain)
                        }
                        .padding(.vertical, 4)
                    }
                    .listRowBackground(Color.Theme.Palette.indigo.opacity(0.08))
                }

                Section {
                    if lockedSection == nil {
                        Picker("Section", selection: $sectionId) {
                            ForEach(sections) { workoutSection in
                                Text(workoutSection.name).tag(workoutSection.id)
                            }
                        }
                    } else {
                        HStack {
                            Text("Section")
                            Spacer()
                            Text(sections.first { $0.id == lockedSectionId }?.name ?? lockedSection!.capitalized)
                                .foregroundStyle(.secondary)
                        }
                    }
                    // Labeled rows: the fields are prefilled from the exercise, which hides
                    // a placeholder and left the numbers with no label.
                    LabeledContent("Sets") {
                        TextField("Sets", text: $suggestedSetsText)
                            .keyboardType(.numberPad)
                            .multilineTextAlignment(.trailing)
                    }
                    if selectedExercise?.exerciseType != "distance" {
                        let isTimer = selectedExercise?.exerciseType == "timer"
                        LabeledContent(isTimer ? "Seconds" : "Reps") {
                            TextField(isTimer ? "Seconds" : "Reps", text: $suggestedRepsText)
                                .keyboardType(.numberPad)
                                .multilineTextAlignment(.trailing)
                        }
                    }
                } header: {
                    Text("Details")
                } footer: {
                    Text("Leave blank to use the exercise defaults.")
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
                    TextField("Any notes for this exercise in this workout", text: $notes, axis: .vertical)
                        .lineLimit(3...6)
                }

                // A family slot is shown with its chosen equipment's media.
                if !addsFamilySlot {
                    Section("Photo (optional)") {
                        PhotoPickerView(photoData: $photoData, onRequestCamera: { activeSheet = .camera })
                    }
                }

                Section {
                    TextField("YouTube, Vimeo, or direct URL", text: $videoURLText)
                        .keyboardType(.URL)
                        .textInputAutocapitalization(.never)
                        .autocorrectionDisabled()
                } header: {
                    Text("Video URL (optional)")
                }

                if let errorMessage {
                    Section { Text(errorMessage).foregroundStyle(Color.Theme.danger) }
                }
            }
            .sheet(item: $activeSheet) { sheet in
                switch sheet {
                case .camera:
                    CameraPickerView { image in
                        photoData = image.jpegData(compressionQuality: 0.7)
                    }
                case .exercisePicker:
                    ExercisePickerView { exercise in
                        selectExercise(exercise)
                    }
                }
            }
            .navigationTitle("Add Exercise")
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .onAppear {
                // Prefill from the drill-down's pick once; the caller's
                // chooseEquipmentLaterByDefault sets the toggle.
                guard let initialExercise, !appliedInitialExercise else { return }
                appliedInitialExercise = true
                selectExercise(initialExercise)
            }
            .toolbar {
                ToolbarItem(placement: .topBarLeading) { Button("Cancel") { dismiss() } }
                ToolbarItem(placement: .topBarTrailing) {
                    Button("Add") { submit() }
                        .disabled(selectedExercise == nil || isSubmitting)
                        .accessibilityIdentifier("addExerciseToWorkoutButton")
                }
            }
        }
    }

    private var selectedExercise: Exercise? {
        flow.selectedExercise
    }

    private var offersEquipmentChoice: Bool {
        guard let exercise = selectedExercise else { return false }
        return FamilySlotAuthoring.offersEquipmentChoice(for: exercise, families: families)
    }

    private var addsFamilySlot: Bool { offersEquipmentChoice && flow.chooseEquipmentLater }

    private func loadFamilies(for exercise: Exercise) {
        guard exercise.familyId != nil else { return }
        Task {
            let loaded = (try? await APIClient.shared.fetchExerciseFamilies(movementId: exercise.movementId)) ?? []
            await MainActor.run {
                if selectedExercise?.id == exercise.id { families = loaded }
            }
        }
    }

    private func selectExercise(_ exercise: Exercise) {
        flow.select(exercise)
        families = []
        loadFamilies(for: exercise)
        // Pre-populate sets from the exercise defaults only for standalone
        // exercises. Inside a superset the set count comes from
        // Superset.rounds (superset contract).
        suggestedSetsText = supersetId == nil
            ? (exercise.suggestedSets.map(String.init) ?? "")
            : ""
        if exercise.exerciseType == "timer" {
            suggestedRepsText = exercise.suggestedDuration.map(String.init) ?? ""
        } else {
            suggestedRepsText = exercise.suggestedReps.map(String.init) ?? ""
        }
        // Show PT warning if the movement has clinical caution language
        // and the user has not dismissed it before for this movement.
        if let movId = exercise.movementId,
           let movNotes = exercise.movementNotes,
           Self.hasClinicalCaution(movNotes),
           !hasSeenPTWarning(for: movId) {
            showPTWarning = true
        } else {
            showPTWarning = false
        }
    }

    private func submit() {
        guard let exercise = selectedExercise else { return }
        isSubmitting = true
        errorMessage = nil

        // Superset contract: exercises inside a superset carry suggested_sets=nil;
        // the set count comes from Superset.rounds.
        let sets: Int? = supersetId != nil ? nil : (Int(suggestedSetsText) ?? exercise.suggestedSets)
        let reps = Int(suggestedRepsText) ?? exercise.suggestedReps
        let duration = Int(suggestedRepsText) ?? exercise.suggestedDuration
        let restOverride = Int(restDurationText)
        let trimmedNotes = notes.trimmingCharacters(in: .whitespaces)
        let effectiveSectionId = lockedSectionId ?? sectionId
        let effectiveSection = lockedSection
            ?? sections.first { $0.id == effectiveSectionId }?.name
            ?? "main"

        let addsSlot = addsFamilySlot

        Task {
            do {
                let trimmedVideoURL = videoURLText.trimmingCharacters(in: .whitespaces)
                if addsSlot {
                    // Inside a group each set row is one round, so one row.
                    let body = FamilySlotAuthoring.body(
                        for: exercise, section: effectiveSection, sectionId: effectiveSectionId, supersetId: supersetId,
                        setCount: supersetId != nil ? 1 : (sets ?? 3), reps: reps, restDuration: restOverride,
                        notes: trimmedNotes.isEmpty ? nil : trimmedNotes,
                        videoURL: trimmedVideoURL.isEmpty ? nil : trimmedVideoURL)
                    let slot = try await APIClient.shared.addMovementSlot(workoutId: workoutId, body: body)
                    await MainActor.run { onAdded(slot); dismiss() }
                    return
                }
                if OnboardingUITestStub.isEnabled {
                    let added = OnboardingUITestStub.shared.addExercise(
                        exercise, to: workoutId, sets: sets, reps: exercise.exerciseType == "set" ? reps : nil,
                        section: effectiveSection, sectionId: effectiveSectionId)
                    await MainActor.run { onAdded(added); dismiss() }
                    return
                }
                let workoutExercise = try await APIClient.shared.addExerciseToWorkout(
                    workoutId: workoutId,
                    movementId: exercise.movementId,
                    movementName: exercise.movementName,
                    exerciseName: exercise.name,
                    exerciseType: exercise.exerciseType,
                    section: effectiveSection,
                    sectionId: effectiveSectionId,
                    suggestedSets: sets,
                    suggestedReps: exercise.exerciseType == "set" ? reps : nil,
                    resistanceType: exercise.resistanceType,
                    weightType: exercise.weightType,
                    laterality: exercise.laterality,
                    suggestedDuration: exercise.exerciseType == "timer" ? duration : nil,
                    suggestedDistance: exercise.exerciseType == "distance" ? exercise.suggestedDistance : nil,
                    distanceUnit: exercise.exerciseType == "distance" ? exercise.distanceUnit : nil,
                    restDuration: restOverride,
                    notes: trimmedNotes.isEmpty ? nil : trimmedNotes,
                    supersetId: supersetId,
                    photoData: photoData,
                    videoURL: trimmedVideoURL.isEmpty ? nil : trimmedVideoURL
                )
                await MainActor.run { onAdded(workoutExercise); dismiss() }
            } catch {
                if let latest = await APIClient.shared.replacedWorkoutVersion(of: workoutId, after: error) {
                    await MainActor.run { onWorkoutReplaced(latest); dismiss() }
                    return
                }
                await MainActor.run {
                    errorMessage = "Failed to add. Please try again."
                    isSubmitting = false
                }
            }
        }
    }
}
