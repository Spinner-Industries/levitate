import SwiftUI
import AuthKit

// MARK: - List

struct CatalogMachineAdminView: View {
    @State private var machines: [MachineType] = []
    @State private var isLoading = false
    @State private var loadError: String?
    @State private var searchText = ""
    @State private var showAddMachine = false
    @State private var editingMachine: MachineType? = nil
    @State private var softDeleteError: String?

    private var filtered: [MachineType] {
        guard !searchText.isEmpty else { return machines }
        return machines.filter { $0.name.localizedCaseInsensitiveContains(searchText) }
    }

    var body: some View {
        contentArea
            .searchable(text: $searchText, prompt: "Search machines")
            .navigationTitle("Catalog Machines")
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarTrailing) {
                    Button { showAddMachine = true } label: {
                        Image(systemName: "plus")
                    }
                }
            }
            .sheet(isPresented: $showAddMachine) {
                AddMachineTypeAdminView { newMachine in
                    machines.append(newMachine)
                    machines.sort { $0.name < $1.name }
                }
            }
            .sheet(item: $editingMachine) { machine in
                EditMachineTypeAdminView(machine: machine) { updated in
                    if let idx = machines.firstIndex(where: { $0.id == updated.id }) {
                        machines[idx] = updated
                    }
                }
            }
            .task { await load() }
            .refreshable { await load() }
    }

    @ViewBuilder
    private var contentArea: some View {
        if isLoading && machines.isEmpty {
            ProgressView()
                .frame(maxWidth: .infinity, maxHeight: .infinity)
        } else if let msg = loadError {
            ContentUnavailableView(
                "Couldn't Load",
                systemImage: "exclamationmark.triangle",
                description: Text(msg)
            )
        } else if filtered.isEmpty {
            ContentUnavailableView(
                "No Machines",
                systemImage: AppIcon.machine.systemImage,
                description: Text(searchText.isEmpty
                    ? "No catalog machine types yet."
                    : "No results for \"\(searchText)\".")
            )
        } else {
            if let msg = softDeleteError {
                Text(msg)
                    .foregroundStyle(Color.Theme.danger)
                    .font(.subheadline)
                    .padding(.horizontal)
                    .padding(.top, 8)
            }
            List {
                ForEach(filtered) { machine in
                    Button {
                        editingMachine = machine
                    } label: {
                        CatalogMachineRow(machine: machine)
                    }
                    .buttonStyle(.plain)
                }
                .onDelete { offsets in
                    softDelete(at: offsets)
                }
            }
            .listStyle(.plain)
        }
    }

    private func load() async {
        isLoading = true
        loadError = nil
        defer { isLoading = false }
        do {
            machines = try await APIClient.shared.adminFetchCatalogMachineTypes()
        } catch {
            loadError = "Failed to load machine types."
        }
    }

    private func softDelete(at offsets: IndexSet) {
        let toDelete = offsets.map { filtered[$0] }
        softDeleteError = nil
        Task {
            for machine in toDelete {
                do {
                    try await APIClient.shared.adminSoftDeleteMachineType(id: machine.id)
                    await MainActor.run {
                        machines.removeAll { $0.id == machine.id }
                    }
                } catch {
                    await MainActor.run {
                        softDeleteError = "Could not remove \"\(machine.name)\" from catalog."
                    }
                }
            }
        }
    }
}

// MARK: - Row

private struct CatalogMachineRow: View {
    let machine: MachineType

    var body: some View {
        HStack(spacing: 12) {
            Image(systemName: AppIcon.machine.systemImage)
                .font(.title3)
                .foregroundStyle(.secondary)
                .frame(width: 40)

            VStack(alignment: .leading, spacing: 2) {
                Text(machine.name)
                    .font(.body)
                HStack(spacing: 6) {
                    if let brand = machine.brand, !brand.isEmpty {
                        Text(brand)
                            .font(.caption)
                            .foregroundStyle(.secondary)
                    }
                    if let category = machine.machineCategory, !category.isEmpty {
                        Text(category.replacingOccurrences(of: "_", with: " ").capitalized)
                            .font(.caption2)
                            .foregroundStyle(Color.Theme.onTint)
                            .padding(.horizontal, 5)
                            .padding(.vertical, 1)
                            .background(.tint, in: Capsule())
                    }
                }
                if let stack = machine.weightStackKg {
                    Text("Stack: \(stack) kg")
                        .font(.caption2)
                        .foregroundStyle(.secondary)
                } else if let base = machine.baseWeightKg, base > 0 {
                    Text("Base: \(base) kg")
                        .font(.caption2)
                        .foregroundStyle(.secondary)
                }
            }

            Spacer()

            Image(systemName: "chevron.right")
                .font(.caption)
                .foregroundStyle(.tertiary)
        }
        .padding(.vertical, 2)
    }
}

// MARK: - Add sheet

private let machineCategories = ["cardio", "cable", "plate_loaded", "selectorized", "smith", "bodyweight", "other"]

private struct AddMachineTypeAdminView: View {
    @Environment(\.dismiss) private var dismiss

    var onAdded: (MachineType) -> Void

    @State private var name = ""
    @State private var brand = ""
    @State private var baseWeightKgText = ""
    @State private var notes = ""
    @State private var machineCategory = ""
    @State private var weightStackKgText = ""
    @State private var minWeightKgText = ""
    @State private var maxWeightKgText = ""
    @State private var weightIncrementKgText = ""
    @State private var isSubmitting = false
    @State private var errorMessage: String?

    private var baseWeightKg: Int? { Int(baseWeightKgText.trimmingCharacters(in: .whitespaces)) }
    private var weightStackKg: Int? { Int(weightStackKgText.trimmingCharacters(in: .whitespaces)) }
    private var minWeightKg: Int? { Int(minWeightKgText.trimmingCharacters(in: .whitespaces)) }
    private var maxWeightKg: Int? { Int(maxWeightKgText.trimmingCharacters(in: .whitespaces)) }
    private var weightIncrementKg: Double? { Double(weightIncrementKgText.trimmingCharacters(in: .whitespaces)) }

    var body: some View {
        NavigationStack {
            Form {
                Section("Machine") {
                    TextField("Name", text: $name)
                    TextField("Brand (optional)", text: $brand)
                    Picker("Category", selection: $machineCategory) {
                        Text("None").tag("")
                        ForEach(machineCategories, id: \.self) { cat in
                            Text(cat.replacingOccurrences(of: "_", with: " ").capitalized).tag(cat)
                        }
                    }
                }

                Section("Weight Stats") {
                    TextField("Base weight kg (plate-loaded / empty machine)", text: $baseWeightKgText)
                        .keyboardType(.numberPad)
                    TextField("Weight stack kg (selectorized)", text: $weightStackKgText)
                        .keyboardType(.numberPad)
                    TextField("Min weight kg", text: $minWeightKgText)
                        .keyboardType(.numberPad)
                    TextField("Max weight kg", text: $maxWeightKgText)
                        .keyboardType(.numberPad)
                    TextField("Weight increment kg (e.g. 2.5)", text: $weightIncrementKgText)
                        .keyboardType(.decimalPad)
                }

                Section("Notes (optional)") {
                    TextField("Any notes about this machine", text: $notes, axis: .vertical)
                        .lineLimit(3...6)
                }

                if let errorMessage {
                    Section {
                        Text(errorMessage)
                            .foregroundStyle(Color.Theme.danger)
                    }
                }
            }
            .navigationTitle("Add Machine")
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarLeading) {
                    Button("Cancel") { dismiss() }
                }
                ToolbarItem(placement: .topBarTrailing) {
                    Button("Add") { submit() }
                        .disabled(name.trimmingCharacters(in: .whitespaces).isEmpty || isSubmitting)
                }
            }
        }
    }

    private func submit() {
        isSubmitting = true
        errorMessage = nil
        let brandValue = brand.trimmingCharacters(in: .whitespaces)
        let notesValue = notes.trimmingCharacters(in: .whitespaces)
        let categoryValue = machineCategory.isEmpty ? nil : machineCategory

        Task {
            do {
                let machine = try await APIClient.shared.adminCreateMachineType(
                    name: name.trimmingCharacters(in: .whitespaces),
                    brand: brandValue.isEmpty ? nil : brandValue,
                    baseWeightKg: baseWeightKg,
                    notes: notesValue.isEmpty ? nil : notesValue,
                    machineCategory: categoryValue,
                    weightStackKg: weightStackKg,
                    minWeightKg: minWeightKg,
                    maxWeightKg: maxWeightKg,
                    weightIncrementKg: weightIncrementKg
                )
                await MainActor.run {
                    onAdded(machine)
                    dismiss()
                }
            } catch {
                await MainActor.run {
                    errorMessage = "Failed to add machine type. Please try again."
                    isSubmitting = false
                }
            }
        }
    }
}

// MARK: - Edit sheet

private struct EditMachineTypeAdminView: View {
    @Environment(\.dismiss) private var dismiss

    let machine: MachineType
    var onUpdated: (MachineType) -> Void

    @State private var name: String
    @State private var brand: String
    @State private var baseWeightKgText: String
    @State private var notes: String
    @State private var machineCategory: String
    @State private var weightStackKgText: String
    @State private var minWeightKgText: String
    @State private var maxWeightKgText: String
    @State private var weightIncrementKgText: String
    @State private var isSubmitting = false
    @State private var errorMessage: String?

    init(machine: MachineType, onUpdated: @escaping (MachineType) -> Void) {
        self.machine = machine
        self.onUpdated = onUpdated
        _name = State(initialValue: machine.name)
        _brand = State(initialValue: machine.brand ?? "")
        _baseWeightKgText = State(initialValue: machine.baseWeightKg.map(String.init) ?? "")
        _notes = State(initialValue: machine.notes ?? "")
        _machineCategory = State(initialValue: machine.machineCategory ?? "")
        _weightStackKgText = State(initialValue: machine.weightStackKg.map(String.init) ?? "")
        _minWeightKgText = State(initialValue: machine.minWeightKg.map(String.init) ?? "")
        _maxWeightKgText = State(initialValue: machine.maxWeightKg.map(String.init) ?? "")
        _weightIncrementKgText = State(initialValue: machine.weightIncrementKg.map { String($0) } ?? "")
    }

    private var baseWeightKg: Int? { Int(baseWeightKgText.trimmingCharacters(in: .whitespaces)) }
    private var weightStackKg: Int? { Int(weightStackKgText.trimmingCharacters(in: .whitespaces)) }
    private var minWeightKg: Int? { Int(minWeightKgText.trimmingCharacters(in: .whitespaces)) }
    private var maxWeightKg: Int? { Int(maxWeightKgText.trimmingCharacters(in: .whitespaces)) }
    private var weightIncrementKg: Double? { Double(weightIncrementKgText.trimmingCharacters(in: .whitespaces)) }

    var body: some View {
        NavigationStack {
            Form {
                Section("Machine") {
                    TextField("Name", text: $name)
                    TextField("Brand (optional)", text: $brand)
                    Picker("Category", selection: $machineCategory) {
                        Text("None").tag("")
                        ForEach(machineCategories, id: \.self) { cat in
                            Text(cat.replacingOccurrences(of: "_", with: " ").capitalized).tag(cat)
                        }
                    }
                }

                Section("Weight Stats") {
                    TextField("Base weight kg (plate-loaded / empty machine)", text: $baseWeightKgText)
                        .keyboardType(.numberPad)
                    TextField("Weight stack kg (selectorized)", text: $weightStackKgText)
                        .keyboardType(.numberPad)
                    TextField("Min weight kg", text: $minWeightKgText)
                        .keyboardType(.numberPad)
                    TextField("Max weight kg", text: $maxWeightKgText)
                        .keyboardType(.numberPad)
                    TextField("Weight increment kg (e.g. 2.5)", text: $weightIncrementKgText)
                        .keyboardType(.decimalPad)
                }

                Section("Notes (optional)") {
                    TextField("Any notes about this machine", text: $notes, axis: .vertical)
                        .lineLimit(3...6)
                }

                if let errorMessage {
                    Section {
                        Text(errorMessage)
                            .foregroundStyle(Color.Theme.danger)
                    }
                }
            }
            .navigationTitle("Edit Machine")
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
        }
    }

    private func submit() {
        isSubmitting = true
        errorMessage = nil
        let brandValue = brand.trimmingCharacters(in: .whitespaces)
        let notesValue = notes.trimmingCharacters(in: .whitespaces)
        let categoryValue = machineCategory.isEmpty ? nil : machineCategory

        Task {
            do {
                let updated = try await APIClient.shared.adminUpdateMachineType(
                    id: machine.id,
                    name: name.trimmingCharacters(in: .whitespaces),
                    brand: brandValue.isEmpty ? nil : brandValue,
                    baseWeightKg: baseWeightKg,
                    notes: notesValue.isEmpty ? nil : notesValue,
                    machineCategory: categoryValue,
                    weightStackKg: weightStackKg,
                    minWeightKg: minWeightKg,
                    maxWeightKg: maxWeightKg,
                    weightIncrementKg: weightIncrementKg
                )
                await MainActor.run {
                    onUpdated(updated)
                    dismiss()
                }
            } catch {
                await MainActor.run {
                    errorMessage = "Failed to update machine type. Please try again."
                    isSubmitting = false
                }
            }
        }
    }
}
