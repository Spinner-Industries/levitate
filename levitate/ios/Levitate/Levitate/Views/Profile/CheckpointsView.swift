import SwiftUI
import AuthKit

/// Fixed-load AMRAP checkpoints (ADR 031 Task 13): one lift per slot, tested
/// every 6–8 weeks as reps achieved at the same load. Slots inside six weeks
/// of their last checkpoint are not offered.
struct CheckpointsView: View {
    @State private var slots: [CheckpointSlot] = []
    @State private var isLoading = false
    @State private var loadError: String?
    @State private var actionError: String?
    @State private var slotToSchedule: CheckpointSlot?
    @State private var checkpointToRecord: AMRAPCheckpoint?
    @State private var checkpointToCancel: AMRAPCheckpoint?

    var body: some View {
        Group {
            if isLoading && slots.isEmpty {
                ProgressView()
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
            } else if let msg = loadError {
                ContentUnavailableView(
                    "Couldn't Load",
                    systemImage: "exclamationmark.triangle",
                    description: Text(msg)
                )
            } else {
                List {
                    Section {
                        Text("Every 6–8 weeks, test one lift per slot: as many good reps as you can at a load that never changes. Same exercise and setting, first exercise of the session, the same warm-up, 48 hours since training those muscles, a similar time of day, and 3–5 easier days beforehand.")
                            .font(.subheadline)
                            .foregroundStyle(.secondary)
                    }
                    if let actionError {
                        Text(actionError).foregroundStyle(Color.Theme.danger)
                    }
                    ForEach(slots) { slot in
                        CheckpointSlotSection(
                            slot: slot,
                            onSchedule: { slotToSchedule = slot },
                            onRecord: { checkpointToRecord = $0 },
                            onCancel: { checkpointToCancel = $0 }
                        )
                    }
                }
                .listStyle(.insetGrouped)
            }
        }
        .navigationTitle("Checkpoints")
        .bugReportToolbarItem()
        .navigationBarTitleDisplayMode(.inline)
        .sheet(item: $slotToSchedule) { slot in
            ScheduleCheckpointSheet(slot: slot) { scheduled in
                Task {
                    await CheckpointNotifications.schedule(scheduled)
                    await load()
                }
            }
        }
        .sheet(item: $checkpointToRecord) { checkpoint in
            RecordCheckpointSheet(checkpoint: checkpoint) { _ in
                CheckpointNotifications.clear(checkpointID: checkpoint.id)
                Task { await load() }
            }
        }
        .confirmationDialog(
            "Cancel this checkpoint?",
            isPresented: Binding(
                get: { checkpointToCancel != nil },
                set: { if !$0 { checkpointToCancel = nil } }
            ),
            titleVisibility: .visible
        ) {
            Button("Cancel Checkpoint", role: .destructive) { performCancel() }
        }
        .task { await load() }
        .refreshable { await load() }
    }

    private func load() async {
        isLoading = true
        loadError = nil
        defer { isLoading = false }
        do {
            slots = try await APIClient.shared.listCheckpoints()
        } catch {
            loadError = "Failed to load checkpoints."
        }
    }

    private func performCancel() {
        guard let checkpoint = checkpointToCancel else { return }
        checkpointToCancel = nil
        actionError = nil
        Task {
            do {
                try await APIClient.shared.cancelCheckpoint(id: checkpoint.id)
                CheckpointNotifications.clear(checkpointID: checkpoint.id)
                await load()
            } catch {
                await MainActor.run { actionError = "Failed to cancel the checkpoint." }
            }
        }
    }
}

// MARK: - Slot

private struct CheckpointSlotSection: View {
    let slot: CheckpointSlot
    let onSchedule: () -> Void
    let onRecord: (AMRAPCheckpoint) -> Void
    let onCancel: (AMRAPCheckpoint) -> Void

    var body: some View {
        Section {
            if let scheduled = slot.scheduled {
                VStack(alignment: .leading, spacing: 4) {
                    Text("\(scheduled.movementName) · \(scheduled.loadLabel)")
                        .font(.headline)
                    if let date = scheduled.scheduledDate {
                        Text(date, format: .dateTime.weekday(.wide).month(.abbreviated).day().hour().minute())
                            .font(.subheadline)
                            .foregroundStyle(.secondary)
                    }
                }
                Button("Record Result") { onRecord(scheduled) }
                Button("Cancel Checkpoint", role: .destructive) { onCancel(scheduled) }
            } else if slot.offered {
                Button {
                    onSchedule()
                } label: {
                    Label(slot.history.isEmpty ? "Schedule First Checkpoint" : "Schedule Checkpoint", systemImage: "calendar.badge.plus")
                }
            } else if let next = slot.nextEligibleDate {
                Label {
                    Text("Next checkpoint available from \(next.formatted(.dateTime.month(.abbreviated).day()))")
                } icon: {
                    Image(systemName: "hourglass")
                }
                .font(.subheadline)
                .foregroundStyle(.secondary)
            }

            ForEach(slot.history) { result in
                CheckpointResultRow(result: result)
            }
        } header: {
            Text(Checkpoints.slotTitle(slot.slot))
        } footer: {
            if let source = slot.protocolSource {
                Text(protocolSummary(source))
            } else {
                Text("One lift, \(Checkpoints.slotExample(slot.slot)).")
            }
        }
    }

    private func protocolSummary(_ c: AMRAPCheckpoint) -> String {
        var parts = ["\(c.movementName) at \(c.loadLabel), held constant"]
        if !c.equipmentSetting.isEmpty { parts.append("setting: \(c.equipmentSetting)") }
        if !c.warmup.isEmpty { parts.append("warm-up: \(c.warmup)") }
        return parts.joined(separator: " · ")
    }
}

private struct CheckpointResultRow: View {
    let result: AMRAPCheckpoint

    var body: some View {
        HStack {
            VStack(alignment: .leading, spacing: 2) {
                Text("\(result.reps ?? 0) reps")
                    .font(.body.monospacedDigit())
                if !result.comparable {
                    Text("Not comparable — conditions weren't met")
                        .font(.caption)
                        .foregroundStyle(Color.Theme.warning)
                }
            }
            Spacer()
            if let date = result.performedDate {
                Text(date, format: .dateTime.month(.abbreviated).day().year())
                    .font(.subheadline)
                    .foregroundStyle(.secondary)
            }
        }
    }
}

// MARK: - Schedule

private struct ScheduleCheckpointSheet: View {
    let slot: CheckpointSlot
    let onScheduled: (AMRAPCheckpoint) -> Void

    @Environment(\.dismiss) private var dismiss
    @AppStorage("weightUnit") private var weightUnit = "lb"
    @State private var movementName = ""
    @State private var showMovementPicker = false
    @State private var loadText = ""
    @State private var equipmentSetting = ""
    @State private var warmup = ""
    @State private var date = Date()
    @State private var isSaving = false
    @State private var errorMessage: String?

    private var inherited: AMRAPCheckpoint? { slot.protocolSource }

    private var canSave: Bool {
        guard !isSaving else { return false }
        return inherited != nil || (!movementName.trimmingCharacters(in: .whitespaces).isEmpty && Bodyweight.parse(loadText) != nil)
    }

    var body: some View {
        NavigationStack {
            Form {
                if let inherited {
                    Section {
                        LabeledContent("Exercise", value: inherited.movementName)
                        LabeledContent("Load", value: inherited.loadLabel)
                        if !inherited.equipmentSetting.isEmpty {
                            LabeledContent("Setting", value: inherited.equipmentSetting)
                        }
                        if !inherited.warmup.isEmpty {
                            LabeledContent("Warm-up", value: inherited.warmup)
                        }
                    } header: {
                        Text("Protocol")
                    } footer: {
                        Text("These stay the same at every checkpoint so your results compare directly.")
                    }
                } else {
                    Section {
                        Button {
                            showMovementPicker = true
                        } label: {
                            LabeledContent("Exercise", value: movementName.isEmpty ? "Choose" : movementName)
                        }
                        .foregroundStyle(.primary)
                        HStack {
                            TextField("Load", text: $loadText)
                                .keyboardType(.decimalPad)
                            Text(weightUnit)
                                .foregroundStyle(.secondary)
                        }
                        TextField("Equipment setting (optional)", text: $equipmentSetting)
                        TextField("Warm-up (e.g. bar × 10, 60% × 5)", text: $warmup, axis: .vertical)
                    } header: {
                        Text(Checkpoints.slotTitle(slot.slot))
                    } footer: {
                        Text("Pick a load you can lift for about 8–12 reps. It never changes, so every future checkpoint is directly comparable.")
                    }
                }

                Section {
                    DatePicker("Date", selection: $date, in: Checkpoints.earliestDate(for: slot)...)
                } footer: {
                    Text("Ease off training volume for the \(Checkpoints.taperDays) days before. We'll remind you.")
                }

                if let errorMessage {
                    Section { Text(errorMessage).foregroundStyle(Color.Theme.danger) }
                }
            }
            .navigationTitle("Schedule Checkpoint")
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarLeading) {
                    Button("Cancel") { dismiss() }
                }
                ToolbarItem(placement: .topBarTrailing) {
                    Button("Save") { save() }
                        .disabled(!canSave)
                }
            }
            .sheet(isPresented: $showMovementPicker) {
                MovementPickerView { movement in
                    movementName = movement.name
                }
            }
            .onAppear { date = Checkpoints.defaultDate(for: slot) }
        }
    }

    private func save() {
        let request: CheckpointScheduleRequest
        if inherited != nil {
            request = CheckpointScheduleRequest(slot: slot.slot, movementName: nil, load: nil, loadUnit: nil, equipmentSetting: nil, warmup: nil, scheduledFor: date)
        } else {
            guard let load = Bodyweight.parse(loadText) else { return }
            request = CheckpointScheduleRequest(
                slot: slot.slot, movementName: movementName, load: load, loadUnit: weightUnit,
                equipmentSetting: equipmentSetting, warmup: warmup, scheduledFor: date
            )
        }
        isSaving = true
        errorMessage = nil
        Task {
            do {
                let scheduled = try await APIClient.shared.scheduleCheckpoint(request)
                await MainActor.run {
                    onScheduled(scheduled)
                    dismiss()
                }
            } catch {
                await MainActor.run {
                    errorMessage = error.localizedDescription
                    isSaving = false
                }
            }
        }
    }
}

// MARK: - Record

private struct RecordCheckpointSheet: View {
    let checkpoint: AMRAPCheckpoint
    let onRecorded: (AMRAPCheckpoint) -> Void

    @Environment(\.dismiss) private var dismiss
    @State private var reps = 8
    @State private var performedAt = Date()
    @State private var firstExercise = false
    @State private var sameWarmup = false
    @State private var sameEquipmentSetting = false
    @State private var volumeReduced = false
    @State private var warnings: [String] = []
    @State private var isSaving = false
    @State private var errorMessage: String?

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    Stepper(value: $reps, in: 0...100) {
                        LabeledContent("Reps", value: "\(reps)")
                    }
                    DatePicker("When", selection: $performedAt, in: ...Date())
                } header: {
                    Text("\(checkpoint.movementName) · \(checkpoint.loadLabel)")
                }

                Section {
                    Toggle("First working exercise of the session", isOn: $firstExercise)
                    Toggle(checkpoint.warmup.isEmpty ? "Same warm-up as last time" : "Warm-up: \(checkpoint.warmup)", isOn: $sameWarmup)
                    Toggle(checkpoint.equipmentSetting.isEmpty ? "Same equipment setup" : "Setting: \(checkpoint.equipmentSetting)", isOn: $sameEquipmentSetting)
                    Toggle("Eased off volume for 3–5 days", isOn: $volumeReduced)
                } header: {
                    Text("Protocol")
                } footer: {
                    Text("Rest since you last trained these muscles and the time of day are checked for you.")
                }

                if !warnings.isEmpty {
                    Section {
                        ForEach(warnings, id: \.self) { code in
                            Label(Checkpoints.warningText(code), systemImage: "exclamationmark.triangle")
                                .foregroundStyle(Color.Theme.warning)
                        }
                        Button("Record Anyway") { save(acknowledge: true) }
                            .disabled(isSaving)
                    } header: {
                        Text("This result can't be compared")
                    } footer: {
                        Text("Recorded anyway, it's kept but marked not comparable with your other checkpoints. You can also cancel and retest under the same conditions.")
                    }
                }

                if let errorMessage {
                    Section { Text(errorMessage).foregroundStyle(Color.Theme.danger) }
                }
            }
            .navigationTitle("Record Checkpoint")
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarLeading) {
                    Button("Cancel") { dismiss() }
                }
                ToolbarItem(placement: .topBarTrailing) {
                    Button("Save") { save(acknowledge: false) }
                        .disabled(isSaving)
                }
            }
            // A changed answer must be re-checked before it can be recorded.
            .onChange(of: [firstExercise, sameWarmup, sameEquipmentSetting, volumeReduced]) { warnings = [] }
            .onChange(of: performedAt) { warnings = [] }
        }
    }

    private func save(acknowledge: Bool) {
        isSaving = true
        errorMessage = nil
        let request = CheckpointResultRequest(
            reps: reps, performedAt: performedAt, localMinute: Checkpoints.localMinute(performedAt),
            firstExercise: firstExercise, sameWarmup: sameWarmup, sameEquipmentSetting: sameEquipmentSetting,
            volumeReduced: volumeReduced, acknowledgeWarnings: acknowledge
        )
        Task {
            do {
                let recorded = try await APIClient.shared.recordCheckpoint(id: checkpoint.id, request)
                await MainActor.run {
                    onRecorded(recorded)
                    dismiss()
                }
            } catch let notMet as CheckpointConditionsNotMet {
                await MainActor.run {
                    warnings = notMet.warnings
                    isSaving = false
                }
            } catch {
                await MainActor.run {
                    errorMessage = error.localizedDescription
                    isSaving = false
                }
            }
        }
    }
}
