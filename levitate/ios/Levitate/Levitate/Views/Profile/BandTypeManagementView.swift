import SwiftUI
import AuthKit

/// The user's custom bands and the shared catalog. Both must load: a
/// silently missing catalog would read as an empty one.
struct BandTypeLibrary {
    var mine: [BandType]
    var catalog: [BandType]

    static func fetch() async throws -> BandTypeLibrary {
        async let mine = APIClient.shared.fetchMyBandTypes()
        async let all = APIClient.shared.fetchBandTypes()
        let (m, a) = try await (mine, all)
        return BandTypeLibrary(mine: m, catalog: a.filter { !$0.isCustom })
    }
}

struct BandTypeManagementView: View {
    @State private var library = LoadState<BandTypeLibrary>()
    @State private var showAdd = false
    private let fetchLibrary: () async throws -> BandTypeLibrary

    init(fetchLibrary: @escaping () async throws -> BandTypeLibrary = BandTypeLibrary.fetch) {
        self.fetchLibrary = fetchLibrary
    }

    private var bands: [BandType] { library.value?.mine ?? [] }
    private var catalog: [BandType] { library.value?.catalog ?? [] }

    var body: some View {
        LoadStateView(library, failedTitle: "Couldn't Load Band Types", retry: load) { _ in
            List {
                Section {
                    if bands.isEmpty {
                        Text("Tap + to add a band that isn't in the catalog.")
                            .foregroundStyle(.secondary)
                    }
                    ForEach(bands) { band in
                        NavigationLink {
                            BandTypeDetailView(band: band) { updated in
                                library.update { library in
                                    if let idx = library.mine.firstIndex(where: { $0.id == updated.id }) {
                                        library.mine[idx] = updated
                                    }
                                }
                            }
                        } label: {
                            BandTypeRow(band: band)
                        }
                    }
                } header: {
                    Text("My Custom Bands")
                }

                if !catalog.isEmpty {
                    Section {
                        ForEach(catalog) { band in
                            BandTypeRow(band: band, showsStatus: false)
                        }
                    } header: {
                        Text("Catalog")
                    } footer: {
                        Text("Catalog bands are available to everyone when you add an exercise.")
                    }
                }
            }
        } empty: {
            EmptyView()
        }
        .navigationTitle("My Band Types")
        .bugReportToolbarItem()
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            ToolbarItem(placement: .topBarTrailing) {
                Button { showAdd = true } label: { Image(systemName: "plus") }
                    .accessibilityLabel("Add Band")
            }
        }
        .sheet(isPresented: $showAdd) {
            AddBandTypeView { created in library.update { $0.mine.append(created) } }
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

private struct AddBandTypeView: View {
    var onCreated: (BandType) -> Void

    @Environment(\.dismiss) private var dismiss
    @State private var company = ""
    @State private var color = ""
    @State private var resistanceLevel = ""
    @State private var isSaving = false
    @State private var errorMessage: String?

    private func trimmed(_ s: String) -> String { s.trimmingCharacters(in: .whitespacesAndNewlines) }

    private var canSave: Bool {
        !trimmed(company).isEmpty && !trimmed(color).isEmpty && !trimmed(resistanceLevel).isEmpty && !isSaving
    }

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    TextField("Brand (e.g. Rogue)", text: $company)
                    TextField("Color (e.g. Purple)", text: $color)
                    TextField("Resistance (e.g. 25–65 lbs)", text: $resistanceLevel)
                } footer: {
                    Text("Only you can use a custom band until you submit it for catalog review.")
                }
                if let errorMessage {
                    Section { Text(errorMessage).foregroundStyle(Color.Theme.danger) }
                }
            }
            .navigationTitle("New Band")
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Cancel") { dismiss() }
                }
                ToolbarItem(placement: .confirmationAction) {
                    Button("Save") { save() }.disabled(!canSave)
                }
            }
        }
    }

    private func save() {
        isSaving = true
        errorMessage = nil
        Task {
            do {
                let created = try await APIClient.shared.createMyBandType(
                    company: trimmed(company),
                    color: trimmed(color),
                    resistanceLevel: trimmed(resistanceLevel),
                    swatchHex: nil
                )
                onCreated(created)
                dismiss()
            } catch {
                errorMessage = "Couldn't save the band. Please try again."
                isSaving = false
            }
        }
    }
}

// MARK: - Row

private struct BandTypeRow: View {
    let band: BandType
    var showsStatus = true

    private var swatchColor: Color {
        if let hex = band.swatchHex {
            return Color(hex: hex) ?? .secondary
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
            if showsStatus {
                CatalogStatusBadge(status: band.catalogStatus)
            }
        }
        .padding(.vertical, 2)
    }
}

// MARK: - Detail

struct BandTypeDetailView: View {
    let band: BandType
    var onUpdated: (BandType) -> Void

    @State private var current: BandType
    @State private var showSubmitConfirm = false
    @State private var isSubmitting = false
    @State private var submitError: Error?

    init(band: BandType, onUpdated: @escaping (BandType) -> Void) {
        self.band = band
        self.onUpdated = onUpdated
        _current = State(initialValue: band)
    }

    private var swatchColor: Color {
        if let hex = current.swatchHex {
            return Color(hex: hex) ?? .secondary
        }
        return bandSwatchColor(brand: current.company, color: current.color)
    }

    private var canSubmit: Bool {
        current.catalogStatus == "private" || current.catalogStatus == "rejected"
    }

    var body: some View {
        List {
            Section("Band") {
                HStack(spacing: 12) {
                    Circle()
                        .fill(swatchColor)
                        .frame(width: 36, height: 36)
                        .overlay(Circle().stroke(Color.primary.opacity(0.1), lineWidth: 1))
                    VStack(alignment: .leading, spacing: 2) {
                        Text("\(current.company) \(current.color)")
                            .font(.headline)
                        Text(current.resistanceLevel)
                            .font(.subheadline)
                            .foregroundStyle(.secondary)
                    }
                }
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
                    Text("Once submitted, an admin will review your band type for inclusion in the public catalog.")
                }
            }

            if current.catalogStatus == "pending" {
                Section {
                    Label("Pending review by an admin.", systemImage: "clock")
                        .foregroundStyle(.secondary)
                }
            }
        }
        .navigationTitle("\(current.company) \(current.color)")
        .bugReportToolbarItem()
        .navigationBarTitleDisplayMode(.inline)
        .confirmationDialog(
            "Submit \"\(current.company) \(current.color)\" for catalog review?",
            isPresented: $showSubmitConfirm,
            titleVisibility: .visible
        ) {
            Button("Submit") { submitForReview() }
        } message: {
            Text("An admin will review your band type. You can still use it while it's pending.")
        }
        .errorAlert("Couldn't Submit Band", error: $submitError)
    }

    private func submitForReview() {
        isSubmitting = true
        Task {
            do {
                let updated = try await APIClient.shared.submitMyBandType(id: current.id)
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

// MARK: - Color hex helper

private extension Color {
    init?(hex: String) {
        let hex = hex.trimmingCharacters(in: .init(charactersIn: "#"))
        guard hex.count == 6, let value = UInt64(hex, radix: 16) else { return nil }
        self.init(
            red:   Double((value >> 16) & 0xFF) / 255,
            green: Double((value >> 8)  & 0xFF) / 255,
            blue:  Double( value        & 0xFF) / 255
        )
    }
}
