import SwiftUI
import AuthKit

struct EditMarketExerciseView: View {
    @Environment(\.dismiss) private var dismiss

    let exercise: Exercise
    var onSaved: (Exercise) -> Void

    @State private var name: String
    @State private var selectedMovementId: String?
    @State private var selectedMovementName: String
    @State private var showMovementPicker = false
    @State private var exerciseType: String
    // Set fields
    @State private var suggestedSetsText: String
    @State private var suggestedRepsText: String
    @State private var resistanceType: String
    @State private var weightType: String
    // Reference data
    @State private var lists = LoadState<EquipmentLists>()
    // Band fields
    @State private var selectedBandTypeId: String?
    // Machine fields
    @State private var selectedMachineTypeId: String?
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
        _selectedMovementId = State(initialValue: exercise.movementId)
        _selectedMovementName = State(initialValue: exercise.movementName)
        _exerciseType = State(initialValue: exercise.exerciseType)
        _resistanceType = State(initialValue: exercise.resistanceType ?? "weight")
        _weightType = State(initialValue: exercise.weightType ?? "barbell")
        _selectedBandTypeId = State(initialValue: exercise.bandTypeId)
        _selectedMachineTypeId = State(initialValue: exercise.machineTypeId)
        _suggestedSetsText = State(initialValue: exercise.suggestedSets.map(String.init) ?? "")
        _suggestedRepsText = State(initialValue: exercise.suggestedReps.map(String.init) ?? "")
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
                            Text(selectedMovementName.isEmpty ? "Select…" : selectedMovementName)
                                .foregroundStyle(selectedMovementName.isEmpty ? .secondary : .primary)
                            Image(systemName: "chevron.right")
                                .font(.caption).foregroundStyle(.tertiary)
                        }
                    }
                } header: {
                    Text("Movement")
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
                        // No pickers here, but saving still waits for the lists.
                        equipmentLists { _ in EmptyView() }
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
                    selectedMovementId = movement.id
                    selectedMovementName = movement.name
                }
            }
            .navigationTitle("Edit Exercise")
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarLeading) {
                    Button("Cancel") { dismiss() }
                }
                ToolbarItem(placement: .topBarTrailing) {
                    Button("Save") { submit() }
                        .disabled(name.trimmingCharacters(in: .whitespaces).isEmpty || isSubmitting || lists.value == nil)
                }
            }
            .task { await loadReferenceData() }
        }
    }

    private var resistanceAndWeightPickers: some View {
        equipmentLists { lists in
            if !lists.resistanceTypes.isEmpty {
                Picker("Resistance type", selection: $resistanceType) {
                    ForEach(lists.resistanceTypes) { rt in
                        Text(rt.label).tag(rt.name)
                    }
                }
                if resistanceType == "weight" {
                    Picker("Weight type", selection: $weightType) {
                        ForEach(lists.weightTypes) { wt in
                            Text(wt.label).tag(wt.name)
                        }
                    }
                }
                if resistanceType == "band" {
                    bandPicker(lists.bandTypes)
                }
                if resistanceType == "machine" {
                    machinePicker(lists.machineTypes)
                }
            }
        }
    }

    private func equipmentLists<Content: View>(@ViewBuilder content: @escaping (EquipmentLists) -> Content) -> some View {
        LoadStateView(lists, failedTitle: "Couldn't Load Equipment Lists", retry: loadReferenceData, content: content) {
            EmptyView()
        }
    }

    @ViewBuilder
    private func bandPicker(_ bands: [BandType]) -> some View {
        if bands.isEmpty {
            Text("No bands in catalog yet.")
                .foregroundStyle(.secondary)
                .font(.subheadline)
        } else {
            Picker("Band", selection: $selectedBandTypeId) {
                Text("None").tag(String?.none)
                ForEach(bands) { band in
                    Text("\(band.company) · \(band.color) · \(band.resistanceLevel)")
                        .tag(Optional(band.id))
                }
            }
        }
    }

    @ViewBuilder
    private func machinePicker(_ machines: [MachineType]) -> some View {
        if machines.isEmpty {
            Text("No machines in catalog yet.")
                .foregroundStyle(.secondary)
                .font(.subheadline)
        } else {
            MachineTypePickerRow(machines: machines, selection: $selectedMachineTypeId)
            MachineProductLink(machine: machines.first { $0.id == selectedMachineTypeId })
        }
    }

    private func loadReferenceData() async {
        lists.begin()
        do {
            lists.finish(.success(try await EquipmentLists.fetch()), isEmpty: { _ in false })
        } catch {
            lists.finish(.failure(error), isEmpty: { _ in false })
        }
    }

    private func submit() {
        isSubmitting = true
        errorMessage = nil

        Task {
            do {
                let updated = try await save(with: .shared)
                await MainActor.run { onSaved(updated); dismiss() }
            } catch {
                await MainActor.run {
                    errorMessage = "Failed to save. Please try again."
                    isSubmitting = false
                }
            }
        }
    }

    func save(with client: APIClient) async throws -> Exercise {
        let trimmedName = name.trimmingCharacters(in: .whitespaces)
        let trimmedNotes = notes.trimmingCharacters(in: .whitespaces)
        let sets = Int(suggestedSetsText)
        let reps = Int(suggestedRepsText)
        let duration = Int(suggestedDurationText)
        let distance = Double(suggestedDistanceText)

        return try await client.adminUpdateExercise(
            id: exercise.id,
            name: trimmedName,
            movementId: selectedMovementId,
            movementName: selectedMovementName,
            exerciseType: exerciseType,
            suggestedSets: sets,
            suggestedReps: exerciseType == "set" ? reps : nil,
            resistanceType: (exerciseType == "set" || exerciseType == "timer") ? resistanceType : nil,
            weightType: (exerciseType == "set" || exerciseType == "timer") && resistanceType == "weight" ? weightType : nil,
            bandTypeId: (exerciseType == "set" || exerciseType == "timer") && resistanceType == "band" ? selectedBandTypeId : nil,
            machineTypeId: (exerciseType == "set" || exerciseType == "timer") && resistanceType == "machine" ? selectedMachineTypeId : nil,
            // Not editable here, and the API clears it when it isn't sent.
            equipmentId: exercise.equipmentId,
            laterality: (exerciseType == "set" || exerciseType == "timer") ? laterality : .unilateral,
            suggestedDuration: exerciseType == "timer" ? duration : nil,
            suggestedDistance: exerciseType == "distance" ? distance : nil,
            distanceUnit: exerciseType == "distance" ? distanceUnit : nil,
            notes: trimmedNotes.isEmpty ? nil : trimmedNotes
        )
    }
}
