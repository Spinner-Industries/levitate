import SwiftUI
import AuthKit

struct AddMyExerciseView: View {
    /// The movement the exercise belongs to. Just the two fields the form
    /// shows and sends, so a caller that only knows a movement's id and name
    /// (the add flow's Movement step) can preset it without a full `Movement`.
    struct MovementChoice: Equatable {
        let id: String
        let name: String
    }

    @Environment(\.dismiss) private var dismiss

    var onAdded: (Exercise) -> Void

    @State private var name = ""
    @State private var selectedMovement: MovementChoice?
    @State private var showMovementPicker = false
    @State private var exerciseType = "set"
    // Set fields
    @State private var suggestedSetsText = ""
    @State private var suggestedRepsText = ""
    @State private var resistanceType = "weight"
    @State private var weightType = "barbell"
    // Reference data
    @State private var allResistanceTypes: [ResistanceType] = []
    @State private var allWeightTypes: [WeightType] = []
    // Band fields
    @State private var allBandTypes: [BandType] = []
    @State private var selectedBandTypeId: String? = nil
    // Machine fields
    @State private var allMachineTypes: [MachineType] = []
    @State private var selectedMachineTypeId: String? = nil
    // Equipment fields (bodyweight)
    @State private var allEquipment: [Equipment] = []
    @State private var selectedEquipmentId: String? = nil
    @State private var referenceLoading = false
    // Timer fields
    @State private var suggestedDurationText = ""
    // Distance fields
    @State private var suggestedDistanceText = ""
    @State private var distanceUnit = "km"
    // Common — bilateral by default; the user turns it off for unilateral work.
    @State private var laterality: Laterality = .bilateral
    @State private var notes = ""
    @State private var isSubmitting = false
    @State private var errorMessage: String?

    private let exerciseTypes = [("set", "Sets & Reps"), ("timer", "Timer"), ("distance", "Distance")]
    private let distanceUnits = ["m", "km", "miles"]

    init(onAdded: @escaping (Exercise) -> Void) {
        self.onAdded = onAdded
    }

    /// Opens with the movement already chosen, as when creating an exercise
    /// from inside that movement in the add flow. The name is left blank: the
    /// form's Save stays disabled until the user types one.
    init(movement: MovementChoice, onAdded: @escaping (Exercise) -> Void) {
        self.onAdded = onAdded
        _selectedMovement = State(initialValue: movement)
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
                            Text(selectedMovement?.name ?? "Select…")
                                .foregroundStyle(selectedMovement == nil ? .secondary : .primary)
                            Image(systemName: "chevron.right")
                                .font(.caption).foregroundStyle(.tertiary)
                        }
                    }
                    Button {
                        selectedMovement = nil
                    } label: {
                        HStack {
                            Text(ExerciseMovementCopy.none).foregroundStyle(.primary)
                            Spacer()
                            if selectedMovement == nil {
                                Image(systemName: "checkmark").foregroundStyle(Color.Theme.accent)
                            }
                        }
                    }
                } header: {
                    Text("Movement")
                } footer: {
                    Text(ExerciseMovementCopy.footer(hasMovement: selectedMovement != nil))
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
                    Section {
                        Text(errorMessage).foregroundStyle(Color.Theme.danger)
                    }
                }
            }
            .sheet(isPresented: $showMovementPicker) {
                MovementPickerView { movement in
                    selectedMovement = MovementChoice(id: movement.id, name: movement.name)
                    if name.trimmingCharacters(in: .whitespaces).isEmpty {
                        name = movement.name
                    }
                }
            }
            .navigationTitle("New Exercise")
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarLeading) {
                    Button("Cancel") { dismiss() }
                }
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
                let exercise = try await APIClient.shared.createExercise(
                    name: trimmedName,
                    movementId: selectedMovement?.id,
                    movementName: selectedMovement?.name ?? "",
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
                await MainActor.run { onAdded(exercise); dismiss() }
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
