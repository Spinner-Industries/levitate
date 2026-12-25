import SwiftUI
import AuthKit

struct EditWorkoutExerciseView: View {
    @Environment(\.dismiss) private var dismiss
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    let workoutId: String
    let exercise: WorkoutExercise
    let sections: [WorkoutSection]
    let groupKind: SupersetGroupKind?
    /// Called with the newest version when the save hit a version that was
    /// replaced while this screen was open; the screen then closes.
    var onWorkoutReplaced: (String) -> Void
    var onSaved: (WorkoutExercise) -> Void
    /// Takes the exercise out of its group; nil where that isn't offered. The
    /// same action as the long-press menu on a group member, which nothing on
    /// screen points to.
    var onRemoveFromGroup: (() -> Void)?

    private enum ActiveSheet: Identifiable, Hashable {
        case movementPicker, camera
        /// Adds an alternative, or links the unlinked one `replacing`.
        case alternativePicker(replacing: AlternativesEditing.Row.ID?)
        var id: Self { self }
    }
    @State private var activeSheet: ActiveSheet?

    @State private var movementId: String?
    @State private var movementName: String
    @State private var exerciseType: String
    @State private var sectionId: String
    @State private var suggestedSetsText: String
    @State private var suggestedRepsText: String
    @State private var resistanceType: String
    @State private var weightType: String
    @State private var suggestedDurationText: String
    @State private var suggestedDistanceText: String
    @State private var distanceUnit: String
    @State private var laterality: Laterality
    @State private var isOptional: Bool
    @State private var restDurationText: String
    @State private var interSideRestSecText: String
    @State private var notes: String
    @State private var videoURLText: String
    @State private var alternatives: AlternativesEditing
    /// Why the last pick wasn't added as an alternative.
    @State private var alternativeRefusal: String?
    @State private var newPhotoData: Data?
    @State private var removeExistingPhoto = false
    @State private var isSubmitting = false
    @State private var errorMessage: String?
    @State private var showError = false

    private var photoURL: URL? {
        guard exercise.hasPhoto, newPhotoData == nil, !removeExistingPhoto else { return nil }
        return URL(string: AuthKit.config.apiBaseURL + "/workout-exercises/\(exercise.id)/photo")
    }

    @State private var modality: String

    private let exerciseTypes = [("set", "Sets & Reps"), ("timer", "Timer"), ("distance", "Distance"), ("cardio", "Cardio")]
    private let resistanceTypes = ["weight", "machine", "band", "bodyweight"]
    private let weightTypes = ["barbell", "dumbbell", "kettlebell", "landmine", "ezBar", "cablePulley"]
    private let distanceUnits = ["m", "km", "miles"]
    private let cardioModalities: [(String, String)] = [
        ("any",       "Any (athlete's choice)"),
        ("run",       "Run"),
        ("bike",      "Bike"),
        ("row",       "Row"),
        ("ski",       "Ski Erg"),
        ("jump_rope", "Jump Rope"),
    ]

    init(workoutId: String, exercise: WorkoutExercise, sections: [WorkoutSection], groupKind: SupersetGroupKind? = nil,
         onRemoveFromGroup: (() -> Void)? = nil,
         onWorkoutReplaced: @escaping (String) -> Void = { _ in },
         onSaved: @escaping (WorkoutExercise) -> Void) {
        self.workoutId = workoutId
        self.exercise = exercise
        self.onRemoveFromGroup = onRemoveFromGroup
        self.sections = WorkoutSection.ordered(sections)
        self.groupKind = groupKind
        self.onWorkoutReplaced = onWorkoutReplaced
        self.onSaved = onSaved
        _movementId = State(initialValue: exercise.movementId)
        _movementName = State(initialValue: exercise.movementName.isEmpty ? exercise.exerciseName : exercise.movementName)
        _exerciseType = State(initialValue: exercise.exerciseType)
        _sectionId = State(initialValue: WorkoutSection.selectedID(
            in: sections, sectionId: exercise.sectionId, legacyName: exercise.section) ?? "")
        _suggestedSetsText = State(initialValue: exercise.suggestedSets.map(String.init) ?? "")
        _suggestedRepsText = State(initialValue: exercise.suggestedReps.map(String.init) ?? "")
        _resistanceType = State(initialValue: exercise.resistanceType ?? "weight")
        _weightType = State(initialValue: exercise.weightType ?? "barbell")
        _suggestedDurationText = State(initialValue: exercise.suggestedDuration.map(String.init) ?? "")
        _suggestedDistanceText = State(initialValue: exercise.suggestedDistance.map { String($0) } ?? "")
        _distanceUnit = State(initialValue: exercise.distanceUnit ?? "km")
        _laterality = State(initialValue: exercise.laterality)
        _isOptional = State(initialValue: exercise.isOptional)
        _restDurationText = State(initialValue: exercise.restDuration.map(String.init) ?? "")
        _interSideRestSecText = State(initialValue: exercise.interSideRestSec.map(String.init) ?? "")
        _notes = State(initialValue: exercise.notes ?? "")
        _videoURLText = State(initialValue: exercise.videoURL ?? "")
        _alternatives = State(initialValue: AlternativesEditing(exercise: exercise))
        _modality = State(initialValue: exercise.cardio?.modality ?? "any")
    }

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    Button {
                        activeSheet = .movementPicker
                    } label: {
                        // At accessibility sizes the movement name takes its own
                        // line rather than wrapping mid-word beside the label.
                        if WorkoutDetailView.stacksRowParts(at: dynamicTypeSize) {
                            HStack {
                                VStack(alignment: .leading, spacing: 4) {
                                    Text("Movement").foregroundStyle(.primary)
                                    movementValue
                                }
                                Spacer()
                                movementChevron
                            }
                        } else {
                            HStack {
                                Text("Movement").foregroundStyle(.primary)
                                Spacer()
                                movementValue
                                movementChevron
                            }
                        }
                    }
                } header: {
                    Text("Movement")
                }

                Section("Exercise") {
                    Picker("Type", selection: $exerciseType) {
                        ForEach(exerciseTypes, id: \.0) { Text($1).tag($0) }
                    }
                    Picker("Section", selection: $sectionId) {
                        ForEach(sections) { section in
                            Text(section.name).tag(section.id)
                        }
                    }
                }

                Section {
                    Toggle("Optional", isOn: $isOptional)
                        .disabled(!WorkoutGroupAuthoring.canEditExerciseOptional(groupKind: groupKind))
                } footer: {
                    if groupKind == .choice {
                        Text("Choice options cannot be individually optional. Make the choice group optional instead.")
                    } else {
                        Text("Allow this exercise to be skipped during a guided workout.")
                    }
                }

                if exerciseType == "set" {
                    Section("Sets & Reps") {
                        TextField("Suggested sets", text: $suggestedSetsText)
                            .keyboardType(.numberPad)
                        TextField("Suggested reps", text: $suggestedRepsText)
                            .keyboardType(.numberPad)
                        Picker("Resistance type", selection: $resistanceType) {
                            ForEach(resistanceTypes, id: \.self) { Text($0.capitalized) }
                        }
                        if resistanceType == "weight" {
                            Picker("Weight type", selection: $weightType) {
                                ForEach(weightTypes, id: \.self) { Text($0) }
                            }
                        }
                        LateralityRow(laterality: $laterality, allowsSingleSide: true)
                    }
                }

                if exerciseType == "timer" {
                    Section("Timer") {
                        TextField("Suggested sets", text: $suggestedSetsText)
                            .keyboardType(.numberPad)
                        TextField("Duration (seconds)", text: $suggestedDurationText)
                            .keyboardType(.numberPad)
                        LateralityRow(laterality: $laterality, allowsSingleSide: true)
                    }
                }

                if exerciseType == "distance" {
                    Section("Distance") {
                        TextField("Suggested sets", text: $suggestedSetsText)
                            .keyboardType(.numberPad)
                        TextField("Distance", text: $suggestedDistanceText)
                            .keyboardType(.decimalPad)
                        Picker("Unit", selection: $distanceUnit) {
                            ForEach(distanceUnits, id: \.self) { Text($0) }
                        }
                    }
                }

                if exerciseType == "cardio" {
                    Section("Cardio of Choice") {
                        TextField("Duration (seconds)", text: $suggestedDurationText)
                            .keyboardType(.numberPad)
                        Picker("Modality", selection: $modality) {
                            ForEach(cardioModalities, id: \.0) { Text($1).tag($0) }
                        }
                    }
                }

                if AlternativesEditing.isOffered(for: exercise) {
                    alternativesSection
                }

                Section {
                    TextField("Rest (seconds)", text: $restDurationText)
                        .keyboardType(.numberPad)
                } header: {
                    Text("Rest Override")
                } footer: {
                    Text("Leave blank to use the workout's default rest duration.")
                }

                if exerciseType == "timer" && laterality.isBilateral {
                    Section {
                        TextField("Between-sides rest (seconds)", text: $interSideRestSecText)
                            .keyboardType(.numberPad)
                    } header: {
                        Text("Between-Sides Rest Override")
                    } footer: {
                        Text("Rest between Left and Right sides. Leave blank to use the regular rest duration.")
                    }
                }

                Section("Notes (optional)") {
                    TextField("Any notes about this exercise", text: $notes, axis: .vertical)
                        .lineLimit(3...6)
                }

                Section("Photo (optional)") {
                    // Show existing photo from server
                    if let url = photoURL {
                        HStack {
                            AuthenticatedAsyncImage(url: url) { image in
                                image.resizable().scaledToFill()
                            } placeholder: {
                                Color.secondary.opacity(0.15)
                            }
                            .frame(width: 80, height: 80)
                            .clipShape(RoundedRectangle(cornerRadius: 8))
                            Spacer()
                            Button(role: .destructive) { removeExistingPhoto = true } label: {
                                Label("Remove", systemImage: "trash").labelStyle(.iconOnly)
                            }
                        }
                    }
                    PhotoPickerView(photoData: $newPhotoData, onRequestCamera: { activeSheet = .camera })
                }

                Section {
                    TextField("YouTube, Vimeo, or direct URL", text: $videoURLText)
                        .keyboardType(.URL)
                        .textInputAutocapitalization(.never)
                        .autocorrectionDisabled()
                } header: {
                    Text("Video URL (optional)")
                }

                if WorkoutGroupAuthoring.offersRemoveFromGroup(supersetId: exercise.supersetId), let onRemoveFromGroup {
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
            .navigationTitle("Edit Exercise")
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarLeading) { Button("Cancel") { dismiss() } }
                ToolbarItem(placement: .topBarTrailing) {
                    if isSubmitting {
                        ProgressView()
                    } else {
                        Button("Save") { submit() }
                            .disabled(movementName.isEmpty)
                    }
                }
            }
            .alert("Save Failed", isPresented: $showError) {
                Button("OK", role: .cancel) {}
            } message: {
                Text(errorMessage ?? "An error occurred. Please try again.")
            }
        }
        // Sheet is on the NavigationStack (not the Form) so it doesn't conflict with
        // PhotosPicker's internal sheet or WorkoutDetailView's sheet stack.
        .sheet(item: $activeSheet) { sheet in
            switch sheet {
            case .camera:
                CameraPickerView { image in
                    newPhotoData = image.resizedForUpload()
                }
            case .movementPicker:
                MovementPickerView { movement in
                    movementId = movement.id
                    movementName = movement.name
                }
            case .alternativePicker(let replacing):
                ExercisePickerView { pick in
                    alternativeRefusal = alternatives.add(pick, exerciseType: exerciseType, replacing: replacing)
                }
            }
        }
    }

    private var alternativesSection: some View {
        Section {
            ForEach($alternatives.rows) { $row in
                alternativeRow($row)
            }
            .onMove { alternatives.move(fromOffsets: $0, toOffset: $1) }
            .onDelete { alternatives.remove(atOffsets: $0) }
            if let alternativeRefusal {
                Text(alternativeRefusal)
                    .foregroundStyle(Color.Theme.danger)
                    .accessibilityIdentifier("alternative-refusal")
            }
            Button {
                activeSheet = .alternativePicker(replacing: nil)
            } label: {
                Label("Add Alternative", systemImage: "plus.circle")
            }
            .accessibilityIdentifier("add-alternative")
        } header: {
            Text("Alternatives")
        } footer: {
            Text("Switch to one during a workout. It is logged the same way as this exercise and shares its planned sets.")
        }
    }

    private func alternativeRow(_ row: Binding<AlternativesEditing.Row>) -> some View {
        let id = row.wrappedValue.id
        let name = row.wrappedValue.name
        return VStack(alignment: .leading, spacing: 6) {
            Text(name)
                .fixedSize(horizontal: false, vertical: true)
                .accessibilityIdentifier("alternative-name")
                .accessibilityActions {
                    if alternatives.canMove(id, by: -1) {
                        Button("Move Up") { alternatives.move(id, by: -1) }
                    }
                    if alternatives.canMove(id, by: 1) {
                        Button("Move Down") { alternatives.move(id, by: 1) }
                    }
                }
            if !row.wrappedValue.isLinked {
                Text("Not linked to an exercise")
                    .font(.caption)
                    .foregroundStyle(.secondary)
                    .fixedSize(horizontal: false, vertical: true)
                Button("Replace with an Exercise") {
                    activeSheet = .alternativePicker(replacing: id)
                }
                .buttonStyle(.borderless)
                .accessibilityLabel("Replace \(name) with an exercise")
                .accessibilityIdentifier("alternative-replace")
            }
            TextField("Note (optional)", text: row.notes, axis: .vertical)
                .lineLimit(1...4)
                .font(.subheadline)
                .accessibilityLabel("Note for \(name)")
                .accessibilityIdentifier("alternative-note")
        }
        .padding(.vertical, 2)
    }

    private var movementValue: some View {
        Text(movementName.isEmpty ? "Select…" : movementName)
            .foregroundStyle(movementName.isEmpty ? .secondary : .primary)
    }

    private var movementChevron: some View {
        Image(systemName: "chevron.right")
            .font(.caption).foregroundStyle(.tertiary)
    }

    private func submit() {
        if let mismatch = alternatives.mismatch(exerciseType: exerciseType) {
            errorMessage = mismatch
            showError = true
            return
        }
        isSubmitting = true
        errorMessage = nil

        let sets = Int(suggestedSetsText)
        let reps = Int(suggestedRepsText)
        let duration = Int(suggestedDurationText)
        let distance = Double(suggestedDistanceText)
        let restOverride = Int(restDurationText)
        let interSideRestOverride = Int(interSideRestSecText)
        let trimmedNotes = notes.trimmingCharacters(in: .whitespaces)
        let selectedSection = sections.first { $0.id == sectionId }
        let alternativesBody = alternatives.body

        Task {
            do {
                let trimmedVideoURL = videoURLText.trimmingCharacters(in: .whitespaces)
                var updated = try await APIClient.shared.updateWorkoutExercise(
                    workoutId: workoutId,
                    exerciseId: exercise.id,
                    movementId: movementId,
                    movementName: movementName,
                    exerciseName: exercise.exerciseName,
                    exerciseType: exerciseType,
                    section: selectedSection?.name ?? exercise.section,
                    sectionId: sectionId,
                    suggestedSets: sets,
                    suggestedReps: exerciseType == "set" ? reps : nil,
                    resistanceType: exerciseType == "set" ? resistanceType : nil,
                    weightType: (exerciseType == "set" && resistanceType == "weight") ? weightType : nil,
                    laterality: (exerciseType == "set" || exerciseType == "timer") ? laterality : laterality.settingIsBilateral(false),
                    suggestedDuration: (exerciseType == "timer" || exerciseType == "cardio") ? duration : nil,
                    suggestedDistance: exerciseType == "distance" ? distance : nil,
                    distanceUnit: exerciseType == "distance" ? distanceUnit : nil,
                    restDuration: restOverride,
                    interSideRestSec: (exerciseType == "timer" && laterality.isBilateral) ? interSideRestOverride : nil,
                    notes: trimmedNotes.isEmpty ? nil : trimmedNotes,
                    supersetId: exercise.supersetId,
                    photoData: newPhotoData,
                    clearPhoto: removeExistingPhoto,
                    videoURL: trimmedVideoURL.isEmpty ? nil : trimmedVideoURL,
                    isOptional: groupKind == .choice ? false : isOptional,
                    alternatives: alternativesBody
                )
                // The response lists none when they weren't sent; they are
                // still the ones this screen opened with.
                if alternativesBody == nil { updated.alternatives = exercise.alternatives }
                if exerciseType == "cardio" {
                    if let cardioResult = try? await APIClient.shared.setExerciseCardio(
                        workoutId: workoutId,
                        exerciseId: updated.id,
                        body: WorkoutExerciseCardioBody(modality: modality, notes: nil)
                    ) {
                        updated = WorkoutExercise(
                            id: updated.id, workoutId: updated.workoutId,
                            movementId: updated.movementId, movementName: updated.movementName,
                            exerciseName: updated.exerciseName, exerciseType: updated.exerciseType,
                            section: updated.section, sectionId: updated.sectionId,
                            sortOrder: updated.sortOrder,
                            suggestedSets: updated.suggestedSets, suggestedReps: updated.suggestedReps,
                            resistanceType: updated.resistanceType, weightType: updated.weightType,
                            laterality: updated.laterality,
                            suggestedDuration: updated.suggestedDuration,
                            suggestedDistance: updated.suggestedDistance,
                            distanceUnit: updated.distanceUnit, restDuration: updated.restDuration,
                            interSideRestSec: updated.interSideRestSec,
                            notes: updated.notes, supersetId: updated.supersetId,
                            isOptional: updated.isOptional,
                            movementNotes: updated.movementNotes, videoURL: updated.videoURL,
                            hasPhoto: updated.hasPhoto,
                            movementInstructions: updated.movementInstructions,
                            exerciseCatalogId: updated.exerciseCatalogId,
                            sets: updated.sets, alternatives: updated.alternatives,
                            interval: updated.interval, cardio: cardioResult, pose: updated.pose
                        )
                    }
                }
                await MainActor.run {
                    if updated.laterality != exercise.laterality {
                        ExerciseSidesStore.shared.planEdited(to: updated.laterality, for: updated)
                    }
                    onSaved(updated)
                    dismiss()
                }
            } catch {
                if let latest = await APIClient.shared.replacedWorkoutVersion(of: workoutId, after: error) {
                    await MainActor.run { onWorkoutReplaced(latest); dismiss() }
                    return
                }
                await MainActor.run {
                    errorMessage = error.localizedDescription
                    isSubmitting = false
                    showError = true
                }
            }
        }
    }
}
