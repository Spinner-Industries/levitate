import SwiftUI
import AuthKit

struct MyInjuriesView: View {
    @State private var injuries = LoadState<[Injury]>()
    @State private var showAdd = false
    @State private var injuryToDelete: Injury?
    @State private var deleteError: Error?
    private let fetchInjuries: () async throws -> [Injury]

    init(fetchInjuries: @escaping () async throws -> [Injury] = { try await APIClient.shared.listInjuries() }) {
        self.fetchInjuries = fetchInjuries
    }

    var body: some View {
        NavigationStack {
            LoadStateView(injuries, failedTitle: "Couldn't Load Injuries", retry: load) { injuries in
                List {
                    ForEach(injuries) { injury in
                        NavigationLink(destination: InjuryDetailView(injury: injury, onDeleted: {
                            self.injuries.edit { $0.removeAll { $0.id == injury.id } }
                        })) {
                            InjuryRow(injury: injury)
                        }
                    }
                    .onDelete { offsets in
                        if let first = offsets.first {
                            injuryToDelete = injuries[first]
                        }
                    }
                }
                .listStyle(.insetGrouped)
            } empty: {
                ContentUnavailableView(
                    "No Injuries",
                    systemImage: AppIcon.injuries.systemImage,
                    description: Text("Tap + to log your first injury.")
                )
            }
            .navigationTitle("My Injuries")
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarTrailing) {
                    Button { showAdd = true } label: {
                        Image(systemName: "plus")
                    }
                }
            }
            .sheet(isPresented: $showAdd) {
                AddInjurySheet { newInjury in
                    injuries.edit { $0.insert(newInjury, at: 0) }
                }
            }
            .confirmationDialog(
                "Delete \"\(injuryToDelete?.name ?? "")\"?",
                isPresented: Binding(
                    get: { injuryToDelete != nil },
                    set: { if !$0 { injuryToDelete = nil } }
                ),
                titleVisibility: .visible
            ) {
                Button("Delete", role: .destructive) { performDelete() }
            } message: {
                Text("This will also delete all associated pain logs and cannot be undone.")
            }
            .errorAlert("Couldn't Delete Injury", error: $deleteError)
            .task { await load() }
            .refreshable { await load() }
        }
    }

    private func load() async {
        injuries.begin()
        do {
            injuries.finish(.success(try await fetchInjuries()))
        } catch {
            injuries.finish(.failure(error))
        }
    }

    private func performDelete() {
        guard let injury = injuryToDelete else { return }
        injuryToDelete = nil
        Task {
            do {
                try await APIClient.shared.deleteInjury(id: injury.id)
                await MainActor.run {
                    injuries.edit { $0.removeAll { $0.id == injury.id } }
                }
            } catch {
                await MainActor.run { deleteError = error }
            }
        }
    }
}

// MARK: - Row

private struct InjuryRow: View {
    let injury: Injury

    var body: some View {
        HStack(spacing: 12) {
            VStack(alignment: .leading, spacing: 4) {
                Text(injury.name)
                    .font(.body)
                HStack(spacing: 6) {
                    BodyPartBadge(bodyPart: injury.bodyPart)
                    Text(InjuryLabel.text(injury.injuryType))
                        .font(.caption)
                        .foregroundStyle(.secondary)
                }
            }
            Spacer()
        }
        .padding(.vertical, 2)
    }
}

// MARK: - Body part badge

struct BodyPartBadge: View {
    let bodyPart: String

    private var color: Color {
        switch bodyPart.lowercased() {
        case let s where s.contains("leg") || s.contains("knee") || s.contains("ankle") || s.contains("quad") || s.contains("hamstring") || s.contains("calf"):
            return Color.Theme.Palette.blue
        case let s where s.contains("hip") || s.contains("glute"):
            return Color.Theme.Palette.indigo
        case let s where s.contains("back"):
            return Color.Theme.Palette.brown
        case let s where s.contains("chest"):
            return Color.Theme.Palette.red
        case let s where s.contains("shoulder"):
            return Color.Theme.Palette.orange
        case let s where s.contains("arm") || s.contains("elbow") || s.contains("wrist") || s.contains("bicep") || s.contains("tricep") || s.contains("forearm"):
            return Color.Theme.Palette.yellow
        case let s where s.contains("hand") || s.contains("finger"):
            return Color.Theme.Palette.mint
        case let s where s.contains("core") || s.contains("abdom"):
            return Color.Theme.Palette.green
        case let s where s.contains("neck"):
            return Color.Theme.Palette.purple
        case let s where s.contains("foot") || s.contains("toe"):
            return Color.Theme.Palette.teal
        default:
            return .secondary
        }
    }

    var body: some View {
        Text(InjuryLabel.text(bodyPart))
            .font(.caption2)
            .fontWeight(.semibold)
            .padding(.horizontal, 7)
            .padding(.vertical, 2)
            .background(color.opacity(0.15))
            .foregroundStyle(color)
            .clipShape(Capsule())
    }
}

// MARK: - Add injury sheet

struct AddInjurySheet: View {
    let onSaved: (Injury) -> Void

    @Environment(\.dismiss) private var dismiss
    @State private var name = ""
    @State private var bodyParts: [String] = []
    @State private var injuryTypes: [String] = []
    @State private var selectedBodyPart = ""
    @State private var selectedInjuryType = ""
    @State private var notes = ""
    @State private var isLoadingRef = false
    @State private var isSaving = false
    @State private var errorMessage: String?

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
                            Text("Select…").tag("")
                            ForEach(bodyParts, id: \.self) { part in
                                Text(InjuryLabel.text(part)).tag(part)
                            }
                        }

                        Picker("Injury Type", selection: $selectedInjuryType) {
                            Text("Select…").tag("")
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
            .navigationTitle("Add Injury")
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
        if selectedBodyPart.isEmpty, let first = parts.first { selectedBodyPart = first }
        if selectedInjuryType.isEmpty, let first = types.first { selectedInjuryType = first }
    }

    private func save() {
        isSaving = true
        errorMessage = nil
        let trimmedName = name.trimmingCharacters(in: .whitespaces)
        let trimmedNotes = notes.trimmingCharacters(in: .whitespaces)

        Task {
            do {
                let injury = try await APIClient.shared.createInjury(
                    name: trimmedName,
                    bodyPart: selectedBodyPart,
                    injuryType: selectedInjuryType,
                    notes: trimmedNotes.isEmpty ? nil : trimmedNotes
                )
                await MainActor.run {
                    onSaved(injury)
                    dismiss()
                }
            } catch {
                await MainActor.run {
                    errorMessage = "Failed to save injury. Please try again."
                    isSaving = false
                }
            }
        }
    }
}
