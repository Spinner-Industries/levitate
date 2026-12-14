import SwiftUI
import AuthKit

struct InjuryDetailView: View {
    @Environment(\.dismiss) private var dismiss

    let injury: Injury
    var onDeleted: () -> Void

    @State private var currentInjury: Injury
    @State private var painHistory = LoadState<[ExercisePainLogWithExercise]>()
    @State private var showDeleteConfirm = false
    @State private var showEdit = false
    @State private var deleteError: Error?
    private let fetchPainHistory: ((_ injuryId: String) async throws -> [ExercisePainLogWithExercise])?

    /// `fetchPainHistory` nil reads the injury's pain history from the API.
    init(
        injury: Injury,
        fetchPainHistory: ((_ injuryId: String) async throws -> [ExercisePainLogWithExercise])? = nil,
        onDeleted: @escaping () -> Void
    ) {
        self.injury = injury
        self.onDeleted = onDeleted
        self.fetchPainHistory = fetchPainHistory
        self._currentInjury = State(initialValue: injury)
    }

    var body: some View {
        List {
            Section("Details") {
                HStack {
                    Text("Body Part")
                    Spacer()
                    BodyPartBadge(bodyPart: currentInjury.bodyPart)
                }
                LabeledContent("Injury Type", value: InjuryLabel.text(currentInjury.injuryType))
                if !currentInjury.notes.isEmpty {
                    VStack(alignment: .leading, spacing: 4) {
                        Text("Notes")
                            .font(.caption)
                            .foregroundStyle(.secondary)
                        Text(currentInjury.notes)
                    }
                }
            }

            Section("Pain History") {
                LoadStateView(painHistory, failedTitle: "Couldn't Load Pain History", retry: loadHistory) { history in
                    ForEach(history) { log in
                        PainLogRow(log: log)
                    }
                } empty: {
                    Text("No pain logs yet.")
                        .foregroundStyle(.secondary)
                }
            }

            Section {
                Button(role: .destructive) {
                    showDeleteConfirm = true
                } label: {
                    Label("Delete Injury", systemImage: "trash")
                }
            }
        }
        .navigationTitle(currentInjury.name)
        .bugReportToolbarItem()
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            ToolbarItem(placement: .topBarTrailing) {
                Button("Edit") { showEdit = true }
            }
        }
        .sheet(isPresented: $showEdit) {
            EditInjurySheet(injury: currentInjury) { updated in
                currentInjury = updated
            }
        }
        .confirmationDialog(
            "Delete \"\(currentInjury.name)\"?",
            isPresented: $showDeleteConfirm,
            titleVisibility: .visible
        ) {
            Button("Delete", role: .destructive) { deleteInjury() }
        } message: {
            Text("This will also delete all associated pain logs and cannot be undone.")
        }
        .errorAlert("Couldn't Delete Injury", error: $deleteError)
        .task { await loadHistory() }
        .refreshable {
            await loadHistory()
        }
    }

    private func loadHistory() async {
        painHistory.begin()
        do {
            if let fetchPainHistory {
                painHistory.finish(.success(try await fetchPainHistory(currentInjury.id)))
            } else {
                painHistory.finish(.success(try await APIClient.shared.injuryPainHistory(id: currentInjury.id)))
            }
        } catch {
            painHistory.finish(.failure(error))
        }
    }

    /// Leaves the list only once the API has deleted it.
    private func deleteInjury() {
        Task {
            do {
                try await APIClient.shared.deleteInjury(id: currentInjury.id)
                await MainActor.run {
                    onDeleted()
                    dismiss()
                }
            } catch {
                await MainActor.run { deleteError = error }
            }
        }
    }
}

// MARK: - Pain log row

private struct PainLogRow: View {
    let log: ExercisePainLogWithExercise

    private var painColor: Color {
        switch log.painLevel {
        case 1...3: return Color.Theme.success
        case 4...6: return Color.Theme.warning
        default:    return Color.Theme.danger
        }
    }

    var body: some View {
        HStack(spacing: 12) {
            ZStack {
                Circle()
                    .fill(painColor.opacity(0.15))
                    .frame(width: 36, height: 36)
                Text("\(log.painLevel)")
                    .font(.subheadline.bold())
                    .foregroundStyle(painColor)
            }

            VStack(alignment: .leading, spacing: 2) {
                Text(log.exerciseName)
                    .font(.body)
                Text(formattedDate(log.loggedAt))
                    .font(.caption)
                    .foregroundStyle(.secondary)
                if !log.notes.isEmpty {
                    Text(log.notes)
                        .font(.caption2)
                        .foregroundStyle(.tertiary)
                }
            }
        }
        .padding(.vertical, 2)
    }

    private func formattedDate(_ iso: String) -> String {
        let formatter = ISO8601DateFormatter()
        formatter.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
        if let date = formatter.date(from: iso) {
            return date.formatted(date: .abbreviated, time: .shortened)
        }
        formatter.formatOptions = [.withInternetDateTime]
        if let date = formatter.date(from: iso) {
            return date.formatted(date: .abbreviated, time: .shortened)
        }
        return iso
    }
}

// MARK: - Edit injury sheet

struct EditInjurySheet: View {
    let injury: Injury
    let onSaved: (Injury) -> Void

    @Environment(\.dismiss) private var dismiss
    @State private var name: String
    @State private var bodyParts: [String] = []
    @State private var injuryTypes: [String] = []
    @State private var selectedBodyPart: String
    @State private var selectedInjuryType: String
    @State private var notes: String
    @State private var isLoadingRef = false
    @State private var isSaving = false
    @State private var errorMessage: String?

    init(injury: Injury, onSaved: @escaping (Injury) -> Void) {
        self.injury = injury
        self.onSaved = onSaved
        self._name = State(initialValue: injury.name)
        self._selectedBodyPart = State(initialValue: injury.bodyPart)
        self._selectedInjuryType = State(initialValue: injury.injuryType)
        self._notes = State(initialValue: injury.notes)
    }

    private var isValid: Bool {
        !name.trimmingCharacters(in: .whitespaces).isEmpty &&
        !selectedBodyPart.isEmpty &&
        !selectedInjuryType.isEmpty
    }

    var body: some View {
        NavigationStack {
            Form {
                Section("Injury Details") {
                    TextField("Name", text: $name)

                    if isLoadingRef {
                        HStack {
                            Text("Body Part")
                            Spacer()
                            ProgressView()
                        }
                    } else {
                        Picker("Body Part", selection: $selectedBodyPart) {
                            ForEach(bodyParts, id: \.self) { part in
                                Text(InjuryLabel.text(part)).tag(part)
                            }
                        }

                        Picker("Injury Type", selection: $selectedInjuryType) {
                            ForEach(injuryTypes, id: \.self) { type in
                                Text(InjuryLabel.text(type)).tag(type)
                            }
                        }
                    }
                }

                Section("Notes (optional)") {
                    TextEditor(text: $notes)
                        .frame(minHeight: 80)
                }

                if let errorMessage {
                    Section { Text(errorMessage).foregroundStyle(Color.Theme.danger) }
                }
            }
            .navigationTitle("Edit Injury")
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarLeading) {
                    Button("Cancel") { dismiss() }
                }
                ToolbarItem(placement: .topBarTrailing) {
                    Button("Save") { save() }
                        .disabled(!isValid || isSaving || isLoadingRef)
                }
            }
            .task { await loadReferenceData() }
        }
    }

    /// Without these the pickers are empty and Save stays disabled, so a
    /// failure has to say why.
    private func loadReferenceData() async {
        isLoadingRef = true
        defer { isLoadingRef = false }
        async let fetchBodyParts = APIClient.shared.listBodyParts()
        async let fetchInjuryTypes = APIClient.shared.listInjuryTypes()
        let loaded: (parts: [String], types: [String])
        do {
            loaded = try await (fetchBodyParts, fetchInjuryTypes)
        } catch {
            errorMessage = "Couldn't load body parts and injury types. \(LoadFailure.message(for: error))"
            return
        }
        let (parts, types) = loaded
        errorMessage = nil
        bodyParts = parts
        injuryTypes = types
    }

    private func save() {
        isSaving = true
        errorMessage = nil
        let trimmedName = name.trimmingCharacters(in: .whitespaces)
        let trimmedNotes = notes.trimmingCharacters(in: .whitespaces)

        Task {
            do {
                let updated = try await APIClient.shared.updateInjury(
                    id: injury.id,
                    name: trimmedName,
                    bodyPart: selectedBodyPart,
                    injuryType: selectedInjuryType,
                    notes: trimmedNotes.isEmpty ? nil : trimmedNotes
                )
                await MainActor.run {
                    onSaved(updated)
                    dismiss()
                }
            } catch {
                await MainActor.run {
                    errorMessage = "Failed to save changes. Please try again."
                    isSaving = false
                }
            }
        }
    }
}
