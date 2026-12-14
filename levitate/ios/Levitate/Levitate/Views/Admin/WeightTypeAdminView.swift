import SwiftUI
import AuthKit

// MARK: - List

struct WeightTypeAdminView: View {
    @State private var weightTypes: [WeightType] = []
    @State private var isLoading = false
    @State private var loadError: String?
    @State private var searchText = ""
    @State private var showAddWeightType = false
    @State private var editingWeightType: WeightType? = nil
    @State private var deleteError: String?

    private var filtered: [WeightType] {
        guard !searchText.isEmpty else { return weightTypes }
        return weightTypes.filter {
            $0.label.localizedCaseInsensitiveContains(searchText) ||
            $0.name.localizedCaseInsensitiveContains(searchText)
        }
    }

    var body: some View {
        contentArea
            .searchable(text: $searchText, prompt: "Search weight types")
            .navigationTitle("Weight Types")
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarTrailing) {
                    Button { showAddWeightType = true } label: {
                        Image(systemName: "plus")
                    }
                }
            }
            .sheet(isPresented: $showAddWeightType) {
                AddWeightTypeAdminView { newItem in
                    weightTypes.append(newItem)
                    weightTypes.sort { $0.sortOrder < $1.sortOrder }
                }
            }
            .sheet(item: $editingWeightType) { item in
                EditWeightTypeAdminView(weightType: item) { updated in
                    if let idx = weightTypes.firstIndex(where: { $0.id == updated.id }) {
                        weightTypes[idx] = updated
                    }
                    weightTypes.sort { $0.sortOrder < $1.sortOrder }
                }
            }
            .task { await load() }
            .refreshable { await load() }
    }

    @ViewBuilder
    private var contentArea: some View {
        if isLoading && weightTypes.isEmpty {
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
                "No Weight Types",
                systemImage: AppIcon.weightType.systemImage,
                description: Text(searchText.isEmpty
                    ? "No weight types yet."
                    : "No results for \"\(searchText)\".")
            )
        } else {
            if let msg = deleteError {
                Text(msg)
                    .foregroundStyle(Color.Theme.danger)
                    .font(.subheadline)
                    .padding(.horizontal)
                    .padding(.top, 8)
            }
            List {
                ForEach(filtered) { item in
                    Button {
                        editingWeightType = item
                    } label: {
                        WeightTypeRow(weightType: item)
                    }
                    .buttonStyle(.plain)
                }
                .onDelete { offsets in
                    hardDelete(at: offsets)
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
            weightTypes = try await APIClient.shared.adminFetchWeightTypes()
        } catch {
            loadError = "Failed to load weight types."
        }
    }

    private func hardDelete(at offsets: IndexSet) {
        let toDelete = offsets.map { filtered[$0] }
        deleteError = nil
        Task {
            for item in toDelete {
                do {
                    try await APIClient.shared.adminDeleteWeightType(id: item.id)
                    await MainActor.run {
                        weightTypes.removeAll { $0.id == item.id }
                    }
                } catch {
                    await MainActor.run {
                        deleteError = "Could not delete \"\(item.label)\"."
                    }
                }
            }
        }
    }
}

// MARK: - Row

private struct WeightTypeRow: View {
    let weightType: WeightType

    var body: some View {
        HStack(spacing: 12) {
            Image(systemName: AppIcon.weightType.systemImage)
                .font(.title3)
                .foregroundStyle(.secondary)
                .frame(width: 40)

            VStack(alignment: .leading, spacing: 2) {
                Text(weightType.label)
                    .font(.body)
                Text(weightType.name)
                    .font(.caption)
                    .foregroundStyle(.secondary)
            }

            Spacer()

            if !weightType.isActive {
                Text("Inactive")
                    .font(.caption2)
                    .padding(.horizontal, 6)
                    .padding(.vertical, 2)
                    .background(.quaternary)
                    .clipShape(Capsule())
            }

            Text("#\(weightType.sortOrder)")
                .font(.caption)
                .foregroundStyle(.tertiary)

            Image(systemName: "chevron.right")
                .font(.caption)
                .foregroundStyle(.tertiary)
        }
        .padding(.vertical, 2)
    }
}

// MARK: - Add sheet

private struct AddWeightTypeAdminView: View {
    @Environment(\.dismiss) private var dismiss

    var onAdded: (WeightType) -> Void

    @State private var name = ""
    @State private var label = ""
    @State private var sortOrderText = ""
    @State private var isSubmitting = false
    @State private var errorMessage: String?

    private var sortOrder: Int {
        Int(sortOrderText.trimmingCharacters(in: .whitespaces)) ?? 0
    }

    var body: some View {
        NavigationStack {
            Form {
                Section("Weight Type") {
                    TextField("Name (e.g. barbell)", text: $name)
                        .autocapitalization(.none)
                        .autocorrectionDisabled()
                    TextField("Label (e.g. Barbell)", text: $label)
                }

                Section("Sort Order") {
                    TextField("0", text: $sortOrderText)
                        .keyboardType(.numberPad)
                }

                if let errorMessage {
                    Section {
                        Text(errorMessage)
                            .foregroundStyle(Color.Theme.danger)
                    }
                }
            }
            .navigationTitle("Add Weight Type")
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarLeading) {
                    Button("Cancel") { dismiss() }
                }
                ToolbarItem(placement: .topBarTrailing) {
                    Button("Add") { submit() }
                        .disabled(
                            name.trimmingCharacters(in: .whitespaces).isEmpty ||
                            label.trimmingCharacters(in: .whitespaces).isEmpty ||
                            isSubmitting
                        )
                }
            }
        }
    }

    private func submit() {
        isSubmitting = true
        errorMessage = nil
        Task {
            do {
                let item = try await APIClient.shared.adminCreateWeightType(
                    name: name.trimmingCharacters(in: .whitespaces),
                    label: label.trimmingCharacters(in: .whitespaces),
                    sortOrder: sortOrder
                )
                await MainActor.run {
                    onAdded(item)
                    dismiss()
                }
            } catch {
                await MainActor.run {
                    errorMessage = "Failed to add weight type. Please try again."
                    isSubmitting = false
                }
            }
        }
    }
}

// MARK: - Edit sheet

private struct EditWeightTypeAdminView: View {
    @Environment(\.dismiss) private var dismiss

    let weightType: WeightType
    var onUpdated: (WeightType) -> Void

    @State private var name: String
    @State private var label: String
    @State private var sortOrderText: String
    @State private var isActive: Bool
    @State private var isSubmitting = false
    @State private var errorMessage: String?

    init(weightType: WeightType, onUpdated: @escaping (WeightType) -> Void) {
        self.weightType = weightType
        self.onUpdated = onUpdated
        _name = State(initialValue: weightType.name)
        _label = State(initialValue: weightType.label)
        _sortOrderText = State(initialValue: String(weightType.sortOrder))
        _isActive = State(initialValue: weightType.isActive)
    }

    private var sortOrder: Int {
        Int(sortOrderText.trimmingCharacters(in: .whitespaces)) ?? 0
    }

    var body: some View {
        NavigationStack {
            Form {
                Section("Weight Type") {
                    TextField("Name (e.g. barbell)", text: $name)
                        .autocapitalization(.none)
                        .autocorrectionDisabled()
                    TextField("Label (e.g. Barbell)", text: $label)
                }

                Section("Sort Order") {
                    TextField("0", text: $sortOrderText)
                        .keyboardType(.numberPad)
                }

                Section {
                    Toggle("Active", isOn: $isActive)
                }

                if let errorMessage {
                    Section {
                        Text(errorMessage)
                            .foregroundStyle(Color.Theme.danger)
                    }
                }
            }
            .navigationTitle("Edit Weight Type")
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarLeading) {
                    Button("Cancel") { dismiss() }
                }
                ToolbarItem(placement: .topBarTrailing) {
                    Button("Save") { submit() }
                        .disabled(
                            name.trimmingCharacters(in: .whitespaces).isEmpty ||
                            label.trimmingCharacters(in: .whitespaces).isEmpty ||
                            isSubmitting
                        )
                }
            }
        }
    }

    private func submit() {
        isSubmitting = true
        errorMessage = nil
        Task {
            do {
                let updated = try await APIClient.shared.adminUpdateWeightType(
                    id: weightType.id,
                    name: name.trimmingCharacters(in: .whitespaces),
                    label: label.trimmingCharacters(in: .whitespaces),
                    sortOrder: sortOrder,
                    isActive: isActive
                )
                await MainActor.run {
                    onUpdated(updated)
                    dismiss()
                }
            } catch {
                await MainActor.run {
                    errorMessage = "Failed to update weight type. Please try again."
                    isSubmitting = false
                }
            }
        }
    }
}
