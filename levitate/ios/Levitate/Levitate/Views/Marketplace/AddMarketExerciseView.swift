import SwiftUI
import AuthKit

struct AddMarketExerciseView: View {
    @Environment(\.dismiss) private var dismiss

    var onAdded: (Exercise) -> Void

    @State private var name = ""
    @State private var selectedMovement: Movement?
    @State private var showMovementPicker = false
    @State private var exerciseType = "set"
    // Set fields
    @State private var suggestedSetsText = ""
    @State private var suggestedRepsText = ""
    @State private var resistanceType = "weight"
    @State private var weightType = "barbell"
    // Reference data
    @State private var lists = LoadState<EquipmentLists>()
    // Band fields
    @State private var selectedBandTypeId: String? = nil
    // Machine fields
    @State private var selectedMachineTypeId: String? = nil
    // Timer fields
    @State private var suggestedDurationText = ""
    // Distance fields
    @State private var suggestedDistanceText = ""
    @State private var distanceUnit = "km"
    // Common
    @State private var laterality: Laterality = .bilateral
    @State private var notes = ""
    @State private var isSubmitting = false
    @State private var errorMessage: String?

    private let exerciseTypes = [("set", "Sets & Reps"), ("timer", "Timer"), ("distance", "Distance")]
    private let distanceUnits = ["m", "km", "miles"]
    private let fetchLists: () async throws -> EquipmentLists

    init(
        fetchLists: @escaping () async throws -> EquipmentLists = { try await EquipmentLists.fetch() },
        onAdded: @escaping (Exercise) -> Void
    ) {
        self.fetchLists = fetchLists
        self.onAdded = onAdded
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
                } header: {
                    Text("Movement")
                } footer: {
                    Text("The movement pattern this exercise belongs to.")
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
                    selectedMovement = movement
                    if name.trimmingCharacters(in: .whitespaces).isEmpty {
                        name = movement.name
                    }
                }
            }
            .navigationTitle("Add Exercise")
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarLeading) {
                    Button("Cancel") { dismiss() }
                }
                ToolbarItem(placement: .topBarTrailing) {
                    Button("Add") { submit() }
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
            lists.finish(.success(try await fetchLists()), isEmpty: { _ in false })
        } catch {
            lists.finish(.failure(error), isEmpty: { _ in false })
        }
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
                let exercise = try await APIClient.shared.adminCreateExercise(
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
                    laterality: (exerciseType == "set" || exerciseType == "timer") ? laterality : .unilateral,
                    suggestedDuration: exerciseType == "timer" ? duration : nil,
                    suggestedDistance: exerciseType == "distance" ? distance : nil,
                    distanceUnit: exerciseType == "distance" ? distanceUnit : nil,
                    notes: trimmedNotes.isEmpty ? nil : trimmedNotes
                )
                await MainActor.run { onAdded(exercise); dismiss() }
            } catch {
                await MainActor.run {
                    errorMessage = "Failed to add exercise. Please try again."
                    isSubmitting = false
                }
            }
        }
    }
}
