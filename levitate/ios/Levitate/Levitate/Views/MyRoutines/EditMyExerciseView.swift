import SwiftUI
import AuthKit

struct EditMyExerciseView: View {
    @Environment(\.dismiss) private var dismiss

    let exercise: Exercise
    var onSaved: (Exercise) -> Void

    @State private var name: String
    @State private var movementId: String?
    @State private var movementName: String
    @State private var showMovementPicker = false
    @State private var exerciseType: String
    // Set fields
    @State private var suggestedSetsText: String
    @State private var suggestedRepsText: String
    @State private var resistanceType: String
    @State private var weightType: String
    // Reference data
    @State private var allResistanceTypes: [ResistanceType] = []
    @State private var allWeightTypes: [WeightType] = []
    // Band fields
    @State private var allBandTypes: [BandType] = []
    @State private var selectedBandTypeId: String?
    // Machine fields
    @State private var allMachineTypes: [MachineType] = []
    @State private var selectedMachineTypeId: String?
    // Equipment fields (bodyweight)
    @State private var allEquipment: [Equipment] = []
    @State private var selectedEquipmentId: String?
    @State private var referenceLoading = false
    // Timer fields
    @State private var suggestedDurationText: String
    // Distance fields
    @State private var suggestedDistanceText: String
    @State private var distanceUnit: String
    // Common
    @State private var laterality: Laterality = .bilateral
    @State private var notes: String
    @State private var isSubmitting = false
    @State private var errorMessage: String?

    private let exerciseTypes = [("set", "Sets & Reps"), ("timer", "Timer"), ("distance", "Distance")]
    private let distanceUnits = ["m", "km", "miles"]

    init(exercise: Exercise, onSaved: @escaping (Exercise) -> Void) {
        self.exercise = exercise
        self.onSaved = onSaved
        _name = State(initialValue: exercise.name)
        _movementId = State(initialValue: exercise.movementId)
        _movementName = State(initialValue: exercise.movementName)
        _exerciseType = State(initialValue: exercise.exerciseType)
        _suggestedSetsText = State(initialValue: exercise.suggestedSets.map(String.init) ?? "")
        _suggestedRepsText = State(initialValue: exercise.suggestedReps.map(String.init) ?? "")
        _resistanceType = State(initialValue: exercise.resistanceType ?? "weight")
        _weightType = State(initialValue: exercise.weightType ?? "barbell")
        _selectedBandTypeId = State(initialValue: exercise.bandTypeId)
        _selectedMachineTypeId = State(initialValue: exercise.machineTypeId)
        _selectedEquipmentId = State(initialValue: exercise.equipmentId)
        _suggestedDurationText = State(initialValue: exercise.suggestedDuration.map(String.init) ?? "")
        _suggestedDistanceText = State(initialValue: exercise.suggestedDistance.map { String($0) } ?? "")
        _distanceUnit = State(initialValue: exercise.distanceUnit ?? "km")
        _laterality = State(initialValue: exercise.laterality)
        _notes = State(initialValue: exercise.notes ?? "")
    }

    var body: some View {
        NavigationStack {
            Form {
                Section("Exercise") {
                    TextField("Name", text: $name)
                    Picker("Type", selection: $exerciseType) {
                        ForEach(exerciseTypes, id: \.0) { Text($1).tag($0) }
                    }
                }

                Section {
                    Button {
                        showMovementPicker = true
                    } label: {
                        HStack {
                            Text("Movement")
                                .foregroundStyle(.primary)
                            Spacer()
                            Text(movementName.isEmpty ? "Select…" : movementName)
                                .foregroundStyle(movementName.isEmpty ? .secondary : .primary)
                            Image(systemName: "chevron.right")
                                .font(.caption).foregroundStyle(.tertiary)
                        }
                    }
                    Button {
                        movementId = nil
                        movementName = ""
                    } label: {
                        HStack {
                            Text(ExerciseMovementCopy.none).foregroundStyle(.primary)
                            Spacer()
                            if movementId == nil {
                                Image(systemName: "checkmark").foregroundStyle(Color.Theme.accent)
                            }
                        }
                    }
                } header: {
                    Text("Movement")
                } footer: {
                    Text(ExerciseMovementCopy.footer(hasMovement: movementId != nil))
                }

                if exerciseType == "set" {
                    Section("Sets & Reps") {
                        TextField("Suggested sets", text: $suggestedSetsText)
                            .keyboardType(.numberPad)
                        TextField("Suggested reps", text: $suggestedRepsText)
                            .keyboardType(.numberPad)
                        resistanceAndWeightPickers
                        LateralityRow(laterality: $laterality, allowsSingleSide: false)
                    }
                }

                if exerciseType == "timer" {
                    Section("Timer") {
                        TextField("Suggested sets", text: $suggestedSetsText)
                            .keyboardType(.numberPad)
                        TextField("Duration (seconds)", text: $suggestedDurationText)
                            .keyboardType(.numberPad)
                        resistanceAndWeightPickers
                        LateralityRow(laterality: $laterality, allowsSingleSide: false)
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

                Section("Notes (optional)") {
                    TextField("Any notes about this exercise", text: $notes, axis: .vertical)
                        .lineLimit(3...6)
                }

                if let errorMessage {
                    Section { Text(errorMessage).foregroundStyle(Color.Theme.danger) }
                }
            }
            .sheet(isPresented: $showMovementPicker) {
                MovementPickerView { movement in
                    movementId = movement.id
                    movementName = movement.name
                }
            }
            .navigationTitle("Edit Exercise")
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarLeading) { Button("Cancel") { dismiss() } }
                ToolbarItem(placement: .topBarTrailing) {
                    Button("Save") { submit() }
                        .disabled(name.trimmingCharacters(in: .whitespaces).isEmpty || isSubmitting)
                }
            }
            .task { await loadReferenceData() }
        }
    }

    @ViewBuilder
    private var resistanceAndWeightPickers: some View {
        if allResistanceTypes.isEmpty {
            EmptyView()
        } else {
            Picker("Resistance type", selection: $resistanceType) {
                ForEach(allResistanceTypes) { rt in
                    Text(rt.label).tag(rt.name)
                }
            }
            if resistanceType == "weight" {
                Picker("Weight type", selection: $weightType) {
                    ForEach(allWeightTypes) { wt in
                        Text(wt.label).tag(wt.name)
                    }
                }
            }
            if resistanceType == "band" {
                bandPicker
            }
            if resistanceType == "machine" {
                machinePicker
            }
            if resistanceType == "bodyweight" {
                equipmentPicker
            }
        }
    }

    @ViewBuilder
    private var equipmentPicker: some View {
        if !allEquipment.isEmpty {
            Picker("Equipment (optional)", selection: $selectedEquipmentId) {
                Text("None").tag(String?.none)
                ForEach(allEquipment) { eq in
                    Text(eq.name).tag(Optional(eq.id))
                }
            }
        }
    }

    @ViewBuilder
    private var bandPicker: some View {
        if referenceLoading {
            HStack {
                ProgressView()
                Text("Loading bands…").foregroundStyle(.secondary).font(.subheadline)
            }
        } else if allBandTypes.isEmpty {
            Text("No bands in catalog yet.")
                .foregroundStyle(.secondary)
                .font(.subheadline)
        } else {
            Picker("Band", selection: $selectedBandTypeId) {
                Text("None").tag(String?.none)
                ForEach(allBandTypes) { band in
                    Text("\(band.company) · \(band.color) · \(band.resistanceLevel)")
                        .tag(Optional(band.id))
                }
            }
        }
    }

    @ViewBuilder
    private var machinePicker: some View {
        if referenceLoading {
            HStack {
                ProgressView()
                Text("Loading machines…").foregroundStyle(.secondary).font(.subheadline)
            }
        } else if allMachineTypes.isEmpty {
            Text("No machines in catalog yet.")
                .foregroundStyle(.secondary)
                .font(.subheadline)
        } else {
            MachineTypePickerRow(machines: allMachineTypes, selection: $selectedMachineTypeId)
            MachineProductLink(machine: allMachineTypes.first { $0.id == selectedMachineTypeId })
        }
    }

    private func loadReferenceData() async {
        referenceLoading = true
        defer { referenceLoading = false }
        async let resistanceTypes  = try? APIClient.shared.fetchResistanceTypes()
        async let weightTypes      = try? APIClient.shared.fetchWeightTypes()
        async let bandCatalog      = try? APIClient.shared.fetchBandTypes()
        async let bandMine         = try? APIClient.shared.fetchMyBandTypes()
        async let machineCatalog   = try? APIClient.shared.fetchMachineTypes()
        async let machineMine      = try? APIClient.shared.fetchMyMachineTypes()
        async let equipment        = try? APIClient.shared.fetchEquipment()
        let (rt, wt, bc, bm, mc, mm, eq) = await (resistanceTypes, weightTypes, bandCatalog, bandMine, machineCatalog, machineMine, equipment)
        allResistanceTypes = rt ?? []
        allWeightTypes     = wt ?? []
        allBandTypes       = (bc ?? []) + (bm ?? [])
        allMachineTypes    = (mc ?? []) + (mm ?? [])
        allEquipment       = eq ?? []
    }

    private func submit() {
        isSubmitting = true
        errorMessage = nil

        let trimmedName = name.trimmingCharacters(in: .whitespaces)
        let trimmedNotes = notes.trimmingCharacters(in: .whitespaces)
        let sets = Int(suggestedSetsText)
        let reps = Int(suggestedRepsText)
        let duration = Int(suggestedDurationText)
        let distance = Double(suggestedDistanceText)

        Task {
            do {
                let updated = try await APIClient.shared.updateMyExercise(
                    id: exercise.id,
                    name: trimmedName,
                    movementId: movementId,
                    movementName: movementName,
                    exerciseType: exerciseType,
                    suggestedSets: sets,
                    suggestedReps: exerciseType == "set" ? reps : nil,
                    resistanceType: (exerciseType == "set" || exerciseType == "timer") ? resistanceType : nil,
                    weightType: (exerciseType == "set" || exerciseType == "timer") && resistanceType == "weight" ? weightType : nil,
                    bandTypeId: (exerciseType == "set" || exerciseType == "timer") && resistanceType == "band" ? selectedBandTypeId : nil,
                    machineTypeId: (exerciseType == "set" || exerciseType == "timer") && resistanceType == "machine" ? selectedMachineTypeId : nil,
                    equipmentId: (exerciseType == "set" || exerciseType == "timer") && resistanceType == "bodyweight" ? selectedEquipmentId : nil,
                    laterality: (exerciseType == "set" || exerciseType == "timer") ? laterality : .unilateral,
                    suggestedDuration: exerciseType == "timer" ? duration : nil,
                    suggestedDistance: exerciseType == "distance" ? distance : nil,
                    distanceUnit: exerciseType == "distance" ? distanceUnit : nil,
                    notes: trimmedNotes.isEmpty ? nil : trimmedNotes
                )
                await MainActor.run { onSaved(updated); dismiss() }
            } catch APIError.conflict(let message) {
                await MainActor.run {
                    errorMessage = message
                    isSubmitting = false
                }
            } catch {
                await MainActor.run {
                    errorMessage = "Failed to save. Please try again."
                    isSubmitting = false
                }
            }
        }
    }
}
