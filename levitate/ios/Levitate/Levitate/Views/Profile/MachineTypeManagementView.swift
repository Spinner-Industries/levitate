import SwiftUI
import AuthKit

/// The user's custom machines and the shared catalog. Both must load: a
/// silently missing catalog would read as an empty one.
struct MachineTypeLibrary {
    var mine: [MachineType]
    var catalog: [MachineType]

    static func fetch() async throws -> MachineTypeLibrary {
        async let mine = APIClient.shared.fetchMyMachineTypes()
        async let all = APIClient.shared.fetchMachineTypes()
        let (m, a) = try await (mine, all)
        return MachineTypeLibrary(mine: m, catalog: a.filter { !$0.isCustom })
    }
}

struct MachineTypeManagementView: View {
    @State private var library = LoadState<MachineTypeLibrary>()
    @State private var showAdd = false
    private let fetchLibrary: () async throws -> MachineTypeLibrary

    init(fetchLibrary: @escaping () async throws -> MachineTypeLibrary = MachineTypeLibrary.fetch) {
        self.fetchLibrary = fetchLibrary
    }

    private var machines: [MachineType] { library.value?.mine ?? [] }
    private var catalog: [MachineType] { library.value?.catalog ?? [] }

    /// Catalog machines grouped by brand, brands and names sorted.
    private var catalogByBrand: [(brand: String, machines: [MachineType])] {
        Dictionary(grouping: catalog) { $0.brand ?? "Other" }
            .map { (brand: $0.key, machines: $0.value.sorted { $0.name < $1.name }) }
            .sorted { $0.brand < $1.brand }
    }

    var body: some View {
        LoadStateView(library, failedTitle: "Couldn't Load Machine Types", retry: load) { _ in
            List {
                Section {
                    if machines.isEmpty {
                        Text("Tap + to add a machine that isn't in the catalog.")
                            .foregroundStyle(.secondary)
                    }
                    ForEach(machines) { machine in
                        NavigationLink {
                            MachineTypeDetailView(machine: machine) { updated in
                                library.update { library in
                                    if let idx = library.mine.firstIndex(where: { $0.id == updated.id }) {
                                        library.mine[idx] = updated
                                    }
                                }
                            }
                        } label: {
                            MachineTypeRow(machine: machine)
                        }
                    }
                } header: {
                    Text("My Custom Machines")
                }

                ForEach(catalogByBrand, id: \.brand) { group in
                    Section {
                        ForEach(group.machines) { machine in
                            MachineTypeRow(machine: machine, showsStatus: false)
                        }
                    } header: {
                        Text("Catalog · \(group.brand)")
                    }
                }
            }
        } empty: {
            EmptyView()
        }
        .navigationTitle("My Machine Types")
        .bugReportToolbarItem()
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            ToolbarItem(placement: .topBarTrailing) {
                Button { showAdd = true } label: { Image(systemName: "plus") }
                    .accessibilityLabel("Add Machine")
            }
        }
        .sheet(isPresented: $showAdd) {
            AddMachineTypeView { created in library.update { $0.mine.append(created) } }
        }
        .task { await load() }
        .refreshable { await load() }
    }

    private func load() async {
        library.begin()
        do {
            library.finish(.success(try await fetchLibrary()), isEmpty: { _ in false })
        } catch {
            library.finish(.failure(error), isEmpty: { _ in false })
        }
    }
}

// MARK: - Add

private let machineCategoryOptions: [(value: String, label: String)] = [
    ("selectorized", "Selectorized (pin stack)"),
    ("plate_loaded", "Plate-Loaded"),
    ("cable", "Cable"),
    ("smith", "Smith Machine"),
    ("cardio", "Cardio"),
    ("bodyweight", "Bodyweight"),
    ("other", "Other"),
]

private struct AddMachineTypeView: View {
    var onCreated: (MachineType) -> Void

    @Environment(\.dismiss) private var dismiss
    @State private var name = ""
    @State private var brand = ""
    @State private var category = "selectorized"
    @State private var notes = ""
    @State private var isSaving = false
    @State private var errorMessage: String?

    private func trimmed(_ s: String) -> String { s.trimmingCharacters(in: .whitespacesAndNewlines) }

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    TextField("Name (e.g. Chest Press)", text: $name)
                    TextField("Brand (optional)", text: $brand)
                    Picker("Type", selection: $category) {
                        ForEach(machineCategoryOptions, id: \.value) { option in
                            Text(option.label).tag(option.value)
                        }
                    }
                }
                Section("Notes (optional)") {
                    TextField("Anything worth remembering", text: $notes, axis: .vertical)
                        .lineLimit(2...4)
                }
                if let errorMessage {
                    Section { Text(errorMessage).foregroundStyle(Color.Theme.danger) }
                }
            }
            .navigationTitle("New Machine")
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Cancel") { dismiss() }
                }
                ToolbarItem(placement: .confirmationAction) {
                    Button("Save") { save() }.disabled(trimmed(name).isEmpty || isSaving)
                }
            }
        }
    }

    private func save() {
        isSaving = true
        errorMessage = nil
        let brandValue = trimmed(brand)
        let notesValue = trimmed(notes)
        Task {
            do {
                let created = try await APIClient.shared.createMyMachineType(
                    name: trimmed(name),
                    brand: brandValue.isEmpty ? nil : brandValue,
                    baseWeightKg: nil,
                    imageURL: nil,
                    notes: notesValue.isEmpty ? nil : notesValue,
                    machineCategory: category
                )
                onCreated(created)
                dismiss()
            } catch {
                errorMessage = "Couldn't save the machine. Please try again."
                isSaving = false
            }
        }
    }
}

// MARK: - Row

private struct MachineTypeRow: View {
    let machine: MachineType
    var showsStatus = true

    var body: some View {
        HStack(spacing: 12) {
            Image(systemName: AppIcon.machine.systemImage)
                .frame(width: 28, height: 28)
                .foregroundStyle(.secondary)

            VStack(alignment: .leading, spacing: 2) {
                Text(machine.name)
                    .font(.body)
                if let brand = machine.brand {
                    Text(brand)
                        .font(.caption)
                        .foregroundStyle(.secondary)
                }
            }

            Spacer()
            if showsStatus {
                CatalogStatusBadge(status: machine.catalogStatus)
            }
        }
        .padding(.vertical, 2)
    }
}

// MARK: - Detail

struct MachineTypeDetailView: View {
    let machine: MachineType
    var onUpdated: (MachineType) -> Void

    @State private var current: MachineType
    @State private var showSubmitConfirm = false
    @State private var isSubmitting = false
    @State private var submitError: Error?

    init(machine: MachineType, onUpdated: @escaping (MachineType) -> Void) {
        self.machine = machine
        self.onUpdated = onUpdated
        _current = State(initialValue: machine)
    }

    private var canSubmit: Bool {
        current.catalogStatus == "private" || current.catalogStatus == "rejected"
    }

    var body: some View {
        List {
            Section("Machine") {
                VStack(alignment: .leading, spacing: 4) {
                    Text(current.name)
                        .font(.headline)
                    if let brand = current.brand {
                        Text(brand)
                            .font(.subheadline)
                            .foregroundStyle(.secondary)
                    }
                }
                if let category = current.machineCategory {
                    LabeledContent("Category", value: category.replacingOccurrences(of: "_", with: " ").capitalized)
                }
                if let baseWeight = current.baseWeightKg, baseWeight > 0 {
                    LabeledContent("Base Weight", value: "\(baseWeight) kg")
                }
                if let stack = current.weightStackKg {
                    LabeledContent("Weight Stack", value: "\(stack) kg")
                }
                if let minW = current.minWeightKg {
                    LabeledContent("Min Weight", value: "\(minW) kg")
                }
                if let maxW = current.maxWeightKg {
                    LabeledContent("Max Weight", value: "\(maxW) kg")
                }
                if let increment = current.weightIncrementKg {
                    LabeledContent("Increment", value: "\(increment) kg")
                }
                if let notes = current.notes, !notes.isEmpty {
                    VStack(alignment: .leading, spacing: 4) {
                        Text("Notes").font(.caption).foregroundStyle(.secondary)
                        Text(notes)
                    }
                }
                MachineProductLink(machine: current)
            }

            Section("Status") {
                HStack {
                    Text("Catalog Status")
                    Spacer()
                    CatalogStatusBadge(status: current.catalogStatus)
                }
                if let note = current.catalogNote, !note.isEmpty {
                    VStack(alignment: .leading, spacing: 4) {
                        Text("Reviewer Note").font(.caption).foregroundStyle(.secondary)
                        Text(note)
                    }
                }
            }

            if canSubmit {
                Section {
                    Button {
                        showSubmitConfirm = true
                    } label: {
                        Label("Submit for Catalog Review", systemImage: "arrow.up.circle")
                    }
                    .disabled(isSubmitting)
                } footer: {
                    Text("Once submitted, an admin will review your machine type for inclusion in the public catalog.")
                }
            }

            if current.catalogStatus == "pending" {
                Section {
                    Label("Pending review by an admin.", systemImage: "clock")
                        .foregroundStyle(.secondary)
                }
            }
        }
        .navigationTitle(current.name)
        .bugReportToolbarItem()
        .navigationBarTitleDisplayMode(.inline)
        .confirmationDialog(
            "Submit \"\(current.name)\" for catalog review?",
            isPresented: $showSubmitConfirm,
            titleVisibility: .visible
        ) {
            Button("Submit") { submitForReview() }
        } message: {
            Text("An admin will review your machine type. You can still use it while it's pending.")
        }
        .errorAlert("Couldn't Submit Machine", error: $submitError)
    }

    private func submitForReview() {
        isSubmitting = true
        Task {
            do {
                let updated = try await APIClient.shared.submitMyMachineType(id: current.id)
                await MainActor.run {
                    current = updated
                    onUpdated(updated)
                    isSubmitting = false
                }
            } catch {
                await MainActor.run {
                    isSubmitting = false
                    submitError = error
                }
            }
        }
    }
}

