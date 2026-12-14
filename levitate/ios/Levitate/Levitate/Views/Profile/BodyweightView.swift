import SwiftUI
import AuthKit

/// Bodyweight history (ADR 031 Task 8): see, add, edit and delete scale
/// readings, always shown in the current weight-unit preference.
struct BodyweightView: View {
    @AppStorage("weightUnit") private var weightUnit = "lb"
    @State private var entries: [BodyweightEntry] = []
    @State private var isLoading = false
    @State private var loadError: String?
    @State private var showAdd = false
    @State private var entryToEdit: BodyweightEntry?
    @State private var entryToDelete: BodyweightEntry?
    @State private var deleteError: String?

    var body: some View {
        Group {
            if isLoading && entries.isEmpty {
                ProgressView()
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
            } else if let msg = loadError {
                ContentUnavailableView(
                    "Couldn't Load",
                    systemImage: "exclamationmark.triangle",
                    description: Text(msg)
                )
            } else if entries.isEmpty {
                ContentUnavailableView(
                    "No Bodyweight Logged",
                    systemImage: AppIcon.bodyweight.systemImage,
                    description: Text("Tap + to log your weight.")
                )
            } else {
                List {
                    if let deleteError {
                        Text(deleteError).foregroundStyle(Color.Theme.danger)
                    }
                    ForEach(entries) { entry in
                        Button { entryToEdit = entry } label: {
                            BodyweightRow(entry: entry, unit: weightUnit)
                        }
                        .foregroundStyle(.primary)
                    }
                    .onDelete { offsets in
                        if let first = offsets.first {
                            entryToDelete = entries[first]
                        }
                    }
                }
                .listStyle(.insetGrouped)
            }
        }
        .navigationTitle("Bodyweight")
        .bugReportToolbarItem()
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            ToolbarItem(placement: .topBarTrailing) {
                Button { showAdd = true } label: {
                    Image(systemName: "plus")
                }
                .accessibilityLabel("Log Bodyweight")
            }
        }
        .sheet(isPresented: $showAdd) {
            BodyweightEntrySheet(entry: nil) { saved in
                upsert(saved)
            }
        }
        .sheet(item: $entryToEdit) { entry in
            BodyweightEntrySheet(entry: entry) { saved in
                upsert(saved)
            }
        }
        .confirmationDialog(
            "Delete this entry?",
            isPresented: Binding(
                get: { entryToDelete != nil },
                set: { if !$0 { entryToDelete = nil } }
            ),
            titleVisibility: .visible
        ) {
            Button("Delete", role: .destructive) { performDelete() }
        } message: {
            Text("This cannot be undone.")
        }
        .task { await load() }
        .refreshable { await load() }
    }

    private func upsert(_ entry: BodyweightEntry) {
        entries.removeAll { $0.id == entry.id }
        entries.append(entry)
        entries.sort { ($0.measuredDate ?? .distantPast) > ($1.measuredDate ?? .distantPast) }
    }

    private func load() async {
        isLoading = true
        loadError = nil
        defer { isLoading = false }
        do {
            entries = try await APIClient.shared.listBodyweight()
        } catch {
            loadError = "Failed to load bodyweight."
        }
    }

    private func performDelete() {
        guard let entry = entryToDelete else { return }
        entryToDelete = nil
        deleteError = nil
        Task {
            do {
                try await APIClient.shared.deleteBodyweight(id: entry.id)
                await MainActor.run {
                    entries.removeAll { $0.id == entry.id }
                }
            } catch {
                await MainActor.run { deleteError = "Failed to delete entry." }
            }
        }
    }
}

// MARK: - Row

private struct BodyweightRow: View {
    let entry: BodyweightEntry
    let unit: String

    var body: some View {
        HStack {
            Text(Bodyweight.label(entry, unit: unit))
                .font(.body.monospacedDigit())
            Spacer()
            if let date = entry.measuredDate {
                Text(date, format: .dateTime.month(.abbreviated).day().year())
                    .font(.subheadline)
                    .foregroundStyle(.secondary)
            }
        }
        .padding(.vertical, 2)
    }
}

// MARK: - Add / edit sheet

/// Logs a new reading (`entry` nil) or edits one. The weight is entered and
/// saved in the current weight-unit preference.
struct BodyweightEntrySheet: View {
    let entry: BodyweightEntry?
    let onSaved: (BodyweightEntry) -> Void

    @Environment(\.dismiss) private var dismiss
    @AppStorage("weightUnit") private var weightUnit = "lb"
    @State private var weightText = ""
    @State private var measuredAt = Date()
    @State private var isSaving = false
    @State private var errorMessage: String?
    @FocusState private var weightFocused: Bool

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    HStack {
                        TextField("Weight", text: $weightText)
                            .keyboardType(.decimalPad)
                            .focused($weightFocused)
                        Text(weightUnit)
                            .foregroundStyle(.secondary)
                    }
                    DatePicker("Date", selection: $measuredAt, in: ...Date())
                }

                if let errorMessage {
                    Section { Text(errorMessage).foregroundStyle(Color.Theme.danger) }
                }
            }
            .navigationTitle(entry == nil ? "Log Bodyweight" : "Edit Bodyweight")
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarLeading) {
                    Button("Cancel") { dismiss() }
                }
                ToolbarItem(placement: .topBarTrailing) {
                    Button("Save") { save() }
                        .disabled(Bodyweight.parse(weightText) == nil || isSaving)
                }
            }
            .onAppear {
                if let entry {
                    weightText = Bodyweight.formatted(Bodyweight.value(entry, unit: weightUnit))
                    measuredAt = entry.measuredDate ?? Date()
                } else {
                    weightFocused = true
                }
            }
        }
        .presentationDetents([.medium])
    }

    private func save() {
        guard let weight = Bodyweight.parse(weightText) else { return }
        isSaving = true
        errorMessage = nil
        let unit = weightUnit
        Task {
            do {
                let saved: BodyweightEntry
                if let entry {
                    saved = try await APIClient.shared.updateBodyweight(id: entry.id, weight: weight, unit: unit, measuredAt: measuredAt)
                } else {
                    saved = try await APIClient.shared.createBodyweight(weight: weight, unit: unit, measuredAt: measuredAt)
                }
                await MainActor.run {
                    onSaved(saved)
                    dismiss()
                }
            } catch {
                await MainActor.run {
                    errorMessage = "Failed to save. Please try again."
                    isSaving = false
                }
            }
        }
    }
}
