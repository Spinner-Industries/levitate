import SwiftUI
import AuthKit

/// "Add equipment version…" (ADR 040): a new version of an exercise that
/// differs only in equipment. Name and movement come from the source and are
/// shown read-only; the sheet asks only for the equipment.
struct AddEquipmentVersionView: View {
    @Environment(\.dismiss) private var dismiss

    let sourceExerciseId: String
    let exerciseName: String
    let movementName: String
    var onDone: (EquipmentVersionOutcome) -> Void

    @State private var resistanceType = "weight"
    @State private var weightType = "barbell"
    @State private var allResistanceTypes: [ResistanceType] = []
    @State private var allWeightTypes: [WeightType] = []
    @State private var allBandTypes: [BandType] = []
    @State private var selectedBandTypeId: String? = nil
    @State private var allMachineTypes: [MachineType] = []
    @State private var selectedMachineTypeId: String? = nil
    @State private var allEquipment: [Equipment] = []
    @State private var selectedEquipmentId: String? = nil
    @State private var isSubmitting = false
    @State private var errorMessage: String?

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    LabeledContent("Exercise", value: exerciseName)
                    if !movementName.isEmpty {
                        LabeledContent("Movement", value: movementName)
                    }
                }
                Section {
                    if allResistanceTypes.isEmpty {
                        ProgressView()
                    } else {
                        Picker("Resistance type", selection: $resistanceType) {
                            ForEach(allResistanceTypes) { Text($0.label).tag($0.name) }
                        }
                        if resistanceType == "weight" {
                            Picker("Weight type", selection: $weightType) {
                                ForEach(allWeightTypes) { Text($0.label).tag($0.name) }
                            }
                        }
                        if resistanceType == "band" && !allBandTypes.isEmpty {
                            Picker("Band", selection: $selectedBandTypeId) {
                                Text("None").tag(String?.none)
                                ForEach(allBandTypes) { band in
                                    Text("\(band.company) · \(band.color) · \(band.resistanceLevel)").tag(Optional(band.id))
                                }
                            }
                        }
                        if resistanceType == "machine" && !allMachineTypes.isEmpty {
                            Picker("Machine", selection: $selectedMachineTypeId) {
                                Text("None").tag(String?.none)
                                ForEach(allMachineTypes) { machine in
                                    Text(machine.brand.map { "\(machine.name) · \($0)" } ?? machine.name).tag(Optional(machine.id))
                                }
                            }
                        }
                        if resistanceType == "bodyweight" && !allEquipment.isEmpty {
                            Picker("Equipment (optional)", selection: $selectedEquipmentId) {
                                Text("None").tag(String?.none)
                                ForEach(allEquipment) { Text($0.name).tag(Optional($0.id)) }
                            }
                        }
                    }
                } header: {
                    Text("Equipment")
                } footer: {
                    Text(FamilySlotCopy.addVersionFooter)
                }
                if let errorMessage {
                    Section { Text(errorMessage).foregroundStyle(Color.Theme.danger) }
                }
            }
            .navigationTitle(FamilySlotCopy.addVersionTitle)
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarLeading) { Button("Cancel") { dismiss() } }
                ToolbarItem(placement: .topBarTrailing) {
                    if isSubmitting {
                        ProgressView()
                    } else {
                        Button("Add") { submit() }
                            .disabled(allResistanceTypes.isEmpty)
                    }
                }
            }
            .task { await loadReferenceData() }
        }
    }

    private func loadReferenceData() async {
        async let resistanceTypes = try? APIClient.shared.fetchResistanceTypes()
        async let weightTypes     = try? APIClient.shared.fetchWeightTypes()
        async let bandCatalog     = try? APIClient.shared.fetchBandTypes()
        async let bandMine        = try? APIClient.shared.fetchMyBandTypes()
        async let machineCatalog  = try? APIClient.shared.fetchMachineTypes()
        async let machineMine     = try? APIClient.shared.fetchMyMachineTypes()
        async let equipment       = try? APIClient.shared.fetchEquipment()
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
        let resistance = resistanceType
        let weight = EquipmentVersionOutcome.weightType(resistanceType: resistance, weightType: weightType)
        Task {
            do {
                let created = try await APIClient.shared.createExerciseVariant(
                    exerciseId: sourceExerciseId, resistanceType: resistance, weightType: weight,
                    bandTypeId: resistance == "band" ? selectedBandTypeId : nil,
                    machineTypeId: resistance == "machine" ? selectedMachineTypeId : nil,
                    equipmentId: resistance == "bodyweight" ? selectedEquipmentId : nil)
                await MainActor.run { onDone(.created(created)); dismiss() }
            } catch APIError.conflict {
                await MainActor.run { onDone(.exists(resistanceType: resistance, weightType: weight)); dismiss() }
            } catch {
                await MainActor.run {
                    errorMessage = "Failed to add. Please try again."
                    isSubmitting = false
                }
            }
        }
    }
}
