import SwiftUI
import AuthKit

// MARK: - List

struct CatalogBandAdminView: View {
    @State private var bands: [BandType] = []
    @State private var isLoading = false
    @State private var loadError: String?
    @State private var searchText = ""
    @State private var showAddBand = false
    @State private var editingBand: BandType? = nil
    @State private var softDeleteError: String?

    private var filtered: [BandType] {
        guard !searchText.isEmpty else { return bands }
        return bands.filter {
            $0.company.localizedCaseInsensitiveContains(searchText) ||
            $0.color.localizedCaseInsensitiveContains(searchText) ||
            $0.resistanceLevel.localizedCaseInsensitiveContains(searchText)
        }
    }

    var body: some View {
        contentArea
            .searchable(text: $searchText, prompt: "Search bands")
            .navigationTitle("Catalog Bands")
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarTrailing) {
                    Button { showAddBand = true } label: {
                        Image(systemName: "plus")
                    }
                }
            }
            .sheet(isPresented: $showAddBand) {
                AddBandTypeAdminView { newBand in
                    bands.append(newBand)
                    bands.sort { "\($0.company) \($0.color)" < "\($1.company) \($1.color)" }
                }
            }
            .sheet(item: $editingBand) { band in
                EditBandTypeAdminView(band: band) { updated in
                    if let idx = bands.firstIndex(where: { $0.id == updated.id }) {
                        bands[idx] = updated
                    }
                }
            }
            .task { await load() }
            .refreshable { await load() }
    }

    @ViewBuilder
    private var contentArea: some View {
        if isLoading && bands.isEmpty {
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
                "No Bands",
                systemImage: AppIcon.band.systemImage,
                description: Text(searchText.isEmpty
                    ? "No catalog band types yet."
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
                ForEach(filtered) { band in
                    Button {
                        editingBand = band
                    } label: {
                        CatalogBandRow(band: band)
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
            bands = try await APIClient.shared.adminFetchCatalogBandTypes()
        } catch {
            loadError = "Failed to load band types."
        }
    }

    private func softDelete(at offsets: IndexSet) {
        let toDelete = offsets.map { filtered[$0] }
        softDeleteError = nil
        Task {
            for band in toDelete {
                do {
                    try await APIClient.shared.adminSoftDeleteBandType(id: band.id)
                    await MainActor.run {
                        bands.removeAll { $0.id == band.id }
                    }
                } catch {
                    await MainActor.run {
                        softDeleteError = "Could not remove \"\(band.company) \(band.color)\" from catalog."
                    }
                }
            }
        }
    }
}

// MARK: - Row

private struct CatalogBandRow: View {
    let band: BandType

    private var swatchColor: Color {
        if let hex = band.swatchHex {
            return Color(adminBandHex: hex) ?? .secondary
        }
        return bandSwatchColor(brand: band.company, color: band.color)
    }

    var body: some View {
        HStack(spacing: 12) {
            Circle()
                .fill(swatchColor)
                .frame(width: 28, height: 28)
                .overlay(Circle().stroke(Color.primary.opacity(0.1), lineWidth: 1))

            VStack(alignment: .leading, spacing: 2) {
                Text("\(band.company) \(band.color)")
                    .font(.body)
                Text(band.resistanceLevel)
                    .font(.caption)
                    .foregroundStyle(.secondary)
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

private struct AddBandTypeAdminView: View {
    @Environment(\.dismiss) private var dismiss

    var onAdded: (BandType) -> Void

    @State private var company = ""
    @State private var color = ""
    @State private var resistanceLevel = ""
    @State private var swatchHex = ""
    @State private var isSubmitting = false
    @State private var errorMessage: String?

    var body: some View {
        NavigationStack {
            Form {
                Section("Band") {
                    TextField("Company", text: $company)
                    TextField("Color", text: $color)
                    TextField("Resistance level", text: $resistanceLevel)
                }

                Section("Swatch (optional)") {
                    TextField("Hex color (e.g. FF0000)", text: $swatchHex)
                        .autocapitalization(.allCharacters)
                        .autocorrectionDisabled()
                }

                if let errorMessage {
                    Section {
                        Text(errorMessage)
                            .foregroundStyle(Color.Theme.danger)
                    }
                }
            }
            .navigationTitle("Add Band")
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarLeading) {
                    Button("Cancel") { dismiss() }
                }
                ToolbarItem(placement: .topBarTrailing) {
                    Button("Add") { submit() }
                        .disabled(
                            company.trimmingCharacters(in: .whitespaces).isEmpty ||
                            color.trimmingCharacters(in: .whitespaces).isEmpty ||
                            resistanceLevel.trimmingCharacters(in: .whitespaces).isEmpty ||
                            isSubmitting
                        )
                }
            }
        }
    }

    private func submit() {
        isSubmitting = true
        errorMessage = nil
        let hexValue = swatchHex.trimmingCharacters(in: .whitespaces)

        Task {
            do {
                let band = try await APIClient.shared.adminCreateBandType(
                    company: company.trimmingCharacters(in: .whitespaces),
                    color: color.trimmingCharacters(in: .whitespaces),
                    resistanceLevel: resistanceLevel.trimmingCharacters(in: .whitespaces),
                    swatchHex: hexValue.isEmpty ? nil : hexValue
                )
                await MainActor.run {
                    onAdded(band)
                    dismiss()
                }
            } catch {
                await MainActor.run {
                    errorMessage = "Failed to add band type. Please try again."
                    isSubmitting = false
                }
            }
        }
    }
}

// MARK: - Edit sheet

private struct EditBandTypeAdminView: View {
    @Environment(\.dismiss) private var dismiss

    let band: BandType
    var onUpdated: (BandType) -> Void

    @State private var company: String
    @State private var color: String
    @State private var resistanceLevel: String
    @State private var swatchHex: String
    @State private var isSubmitting = false
    @State private var errorMessage: String?

    init(band: BandType, onUpdated: @escaping (BandType) -> Void) {
        self.band = band
        self.onUpdated = onUpdated
        _company = State(initialValue: band.company)
        _color = State(initialValue: band.color)
        _resistanceLevel = State(initialValue: band.resistanceLevel)
        _swatchHex = State(initialValue: band.swatchHex ?? "")
    }

    var body: some View {
        NavigationStack {
            Form {
                Section("Band") {
                    TextField("Company", text: $company)
                    TextField("Color", text: $color)
                    TextField("Resistance level", text: $resistanceLevel)
                }

                Section("Swatch (optional)") {
                    TextField("Hex color (e.g. FF0000)", text: $swatchHex)
                        .autocapitalization(.allCharacters)
                        .autocorrectionDisabled()
                }

                if let errorMessage {
                    Section {
                        Text(errorMessage)
                            .foregroundStyle(Color.Theme.danger)
                    }
                }
            }
            .navigationTitle("Edit Band")
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarLeading) {
                    Button("Cancel") { dismiss() }
                }
                ToolbarItem(placement: .topBarTrailing) {
                    Button("Save") { submit() }
                        .disabled(
                            company.trimmingCharacters(in: .whitespaces).isEmpty ||
                            color.trimmingCharacters(in: .whitespaces).isEmpty ||
                            resistanceLevel.trimmingCharacters(in: .whitespaces).isEmpty ||
                            isSubmitting
                        )
                }
            }
        }
    }

    private func submit() {
        isSubmitting = true
        errorMessage = nil
        let hexValue = swatchHex.trimmingCharacters(in: .whitespaces)

        Task {
            do {
                let updated = try await APIClient.shared.adminUpdateBandType(
                    id: band.id,
                    company: company.trimmingCharacters(in: .whitespaces),
                    color: color.trimmingCharacters(in: .whitespaces),
                    resistanceLevel: resistanceLevel.trimmingCharacters(in: .whitespaces),
                    swatchHex: hexValue.isEmpty ? nil : hexValue
                )
                await MainActor.run {
                    onUpdated(updated)
                    dismiss()
                }
            } catch {
                await MainActor.run {
                    errorMessage = "Failed to update band type. Please try again."
                    isSubmitting = false
                }
            }
        }
    }
}

// MARK: - Color hex helper

private extension Color {
    init?(adminBandHex hex: String) {
        let hex = hex.trimmingCharacters(in: .init(charactersIn: "#"))
        guard hex.count == 6, let value = UInt64(hex, radix: 16) else { return nil }
        self.init(
            red:   Double((value >> 16) & 0xFF) / 255,
            green: Double((value >> 8)  & 0xFF) / 255,
            blue:  Double( value        & 0xFF) / 255
        )
    }
}
