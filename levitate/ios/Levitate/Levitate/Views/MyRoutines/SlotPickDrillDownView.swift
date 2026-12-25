import SwiftUI

/// Change, for a tier 1–2 slot: drill down from the slot's tier —
/// a body-area slot's movements, a movement slot's exercises — to equipment,
/// and pick an option. Built from the slot's options, so it needs no requests.
struct SlotPickDrillDownView: View {
    @Environment(\.dismiss) private var dismiss

    let slot: WorkoutExercise
    var onPick: (MovementSlotOption) -> Void

    private var options: [MovementSlotOption] { slot.options ?? [] }

    var body: some View {
        NavigationStack {
            Group {
                if SlotOptionTree.startsAtMovements(slot) {
                    List {
                        Section(SlotSuggestionCopy.movementsHeader) {
                            ForEach(SlotOptionTree.movements(options)) { movement in
                                NavigationLink(value: movement) {
                                    HStack(spacing: 12) {
                                        PoseFigureIcon(pose: movement.pose, placeholder: .movement)
                                        Text(movement.name)
                                    }
                                }
                            }
                        }
                    }
                    .navigationDestination(for: SlotOptionTree.MovementNode.self) { movement in
                        familyList(movement.families).navigationTitle(movement.name).bugReportToolbarItem()
                    }
                } else {
                    familyList(SlotOptionTree.families(options))
                }
            }
            .navigationDestination(for: SlotOptionTree.Family.self) { family in
                equipmentList(family)
            }
            .navigationTitle(slot.slotSubtitle ?? SlotSuggestionCopy.pickTitle)
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarLeading) { Button("Cancel") { dismiss() } }
            }
        }
    }

    private func familyList(_ families: [SlotOptionTree.Family]) -> some View {
        List {
            Section(SlotSuggestionCopy.exercisesHeader) {
                ForEach(families) { family in
                    // An exercise with one version needs no Equipment step.
                    if family.options.count == 1, let only = family.options.first {
                        pickRow(title: family.name, detail: MovementSlotPicker.equipmentLabel(only), option: only)
                    } else {
                        NavigationLink(value: family) {
                            HStack(spacing: 12) {
                                PoseFigureIcon(pose: family.pose, placeholder: .exercise)
                                VStack(alignment: .leading, spacing: 2) {
                                    Text(family.name)
                                    Text(family.options.map(MovementSlotPicker.equipmentLabel).joined(separator: " · "))
                                        .font(.caption).foregroundStyle(.secondary)
                                }
                            }
                        }
                    }
                }
            }
        }
    }

    private func equipmentList(_ family: SlotOptionTree.Family) -> some View {
        List {
            Section(SlotSuggestionCopy.equipmentHeader) {
                ForEach(family.options) { option in
                    pickRow(title: MovementSlotPicker.equipmentLabel(option), detail: option.isCustom ? "Yours" : nil,
                            option: option)
                }
            }
        }
        .navigationTitle(family.name)
        .bugReportToolbarItem()
    }

    private func pickRow(title: String, detail: String?, option: MovementSlotOption) -> some View {
        Button {
            onPick(option)
            dismiss()
        } label: {
            HStack(spacing: 12) {
                PoseFigureIcon(pose: option.pose, placeholder: .exercise)
                VStack(alignment: .leading, spacing: 2) {
                    Text(title).foregroundStyle(.primary)
                    if let detail {
                        Text(detail).font(.caption).foregroundStyle(.secondary)
                    }
                }
                Spacer()
                if option.exerciseId == (slot.chosenExerciseId ?? slot.selectedExerciseId) {
                    Image(systemName: "checkmark").foregroundStyle(Color.Theme.accent)
                }
            }
        }
        .accessibilityIdentifier("slot-pick-\(option.exerciseId)")
    }
}
