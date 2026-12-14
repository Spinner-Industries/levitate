import SwiftUI
import AuthKit

// MARK: - List

struct CatalogFlagReviewView: View {
    @State private var flags: [CatalogFlag] = []
    @State private var isLoading = false
    @State private var loadError: String?

    var body: some View {
        Group {
            if isLoading && flags.isEmpty {
                ProgressView()
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
            } else if let msg = loadError {
                ContentUnavailableView(
                    "Couldn't Load Flags",
                    systemImage: "exclamationmark.triangle",
                    description: Text(msg)
                )
            } else if flags.isEmpty {
                ContentUnavailableView(
                    "No Open Flags",
                    systemImage: "flag.slash",
                    description: Text("There are no open catalog flags to review.")
                )
            } else {
                List {
                    ForEach(flags) { flag in
                        NavigationLink {
                            CatalogFlagDetailView(flag: flag) { resolvedID in
                                flags.removeAll { $0.id == resolvedID }
                            }
                        } label: {
                            FlagRow(flag: flag)
                        }
                    }
                }
            }
        }
        .navigationTitle("Flag Review")
        .bugReportToolbarItem()
        .navigationBarTitleDisplayMode(.inline)
        .task { await load() }
        .refreshable { await load() }
    }

    private func load() async {
        isLoading = true
        loadError = nil
        defer { isLoading = false }
        do {
            flags = try await APIClient.shared.fetchAdminCatalogFlags()
        } catch {
            loadError = "Failed to load flags."
        }
    }
}

// MARK: - Row

private struct FlagRow: View {
    let flag: CatalogFlag

    private var itemTypeName: String {
        switch flag.itemType {
        case "movement":     return "Movement"
        case "band_type":    return "Band"
        case "machine_type": return "Machine"
        default:             return flag.itemType.capitalized
        }
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            HStack {
                Text(flag.itemName ?? flag.itemID)
                    .font(.body)
                Spacer()
                Text(itemTypeName)
                    .font(.caption)
                    .padding(.horizontal, 8)
                    .padding(.vertical, 3)
                    .background(.quaternary)
                    .clipShape(Capsule())
            }
            Text(flag.reason)
                .font(.subheadline)
                .foregroundStyle(.secondary)
                .lineLimit(2)
        }
        .padding(.vertical, 2)
    }
}

// MARK: - Detail

struct CatalogFlagDetailView: View {
    let flag: CatalogFlag
    var onResolved: (String) -> Void

    @State private var isWorking = false
    @State private var errorMessage: String?
    @State private var showRemoveConfirm = false
    @State private var fetchedMovement: Movement?
    @State private var showEditMovement = false
    @State private var shouldResolveAfterEdit = false
    @State private var showUnsupportedAlert = false

    private var itemTypeName: String {
        switch flag.itemType {
        case "movement":     return "movement"
        case "band_type":    return "band type"
        case "machine_type": return "machine type"
        default:             return flag.itemType
        }
    }

    var body: some View {
        List {
            Section("Flagged Item") {
                LabeledContent("Type", value: itemTypeName.capitalized)
                LabeledContent("Name", value: flag.itemName ?? flag.itemID)
            }

            Section("Flag Details") {
                VStack(alignment: .leading, spacing: 4) {
                    Text("Reason")
                        .font(.caption)
                        .foregroundStyle(.secondary)
                    Text(flag.reason)
                }
                .padding(.vertical, 2)
            }

            if let msg = errorMessage {
                Section {
                    Text(msg)
                        .foregroundStyle(Color.Theme.danger)
                        .font(.subheadline)
                }
            }

            Section {
                Button {
                    Task { await resolve(action: "none") }
                } label: {
                    Label("No Action", systemImage: "checkmark.circle")
                }
                .disabled(isWorking)

                Button {
                    Task { await handleEditItem() }
                } label: {
                    if isWorking {
                        HStack(spacing: 8) {
                            ProgressView().controlSize(.small)
                            Text("Loading…")
                        }
                    } else {
                        Label("Edit Item", systemImage: "pencil")
                    }
                }
                .disabled(isWorking)

                Button(role: .destructive) {
                    showRemoveConfirm = true
                } label: {
                    Label("Remove from Catalog", systemImage: "minus.circle")
                }
                .disabled(isWorking)
            } header: {
                Text("Actions")
            } footer: {
                Text("\"No Action\" resolves the flag without changes. \"Remove from Catalog\" marks the item as custom-only, removing it from the public catalog.")
            }
        }
        .navigationTitle("Flag Detail")
        .bugReportToolbarItem()
        .navigationBarTitleDisplayMode(.inline)
        .confirmationDialog(
            "Remove from catalog?",
            isPresented: $showRemoveConfirm,
            titleVisibility: .visible
        ) {
            Button("Remove", role: .destructive) {
                Task { await resolve(action: "remove") }
            }
        } message: {
            Text("This marks the item as custom-only and removes it from the public catalog. This cannot be undone from here.")
        }
        .sheet(isPresented: $showEditMovement, onDismiss: {
            if shouldResolveAfterEdit {
                shouldResolveAfterEdit = false
                Task { await resolve(action: "edit") }
            }
        }) {
            if let movement = fetchedMovement {
                EditMovementView(movement: movement) { _ in
                    shouldResolveAfterEdit = true
                }
            }
        }
        .alert("Not Supported", isPresented: $showUnsupportedAlert) {
            Button("OK") {}
        } message: {
            Text("Editing \(itemTypeName) items directly is not yet supported here. Edit the item through its catalog admin view, then return and use \"No Action\" to resolve this flag.")
        }
    }

    private func resolve(action: String) async {
        isWorking = true
        errorMessage = nil
        do {
            _ = try await APIClient.shared.resolveAdminCatalogFlag(id: flag.id, action: action)
            await MainActor.run { onResolved(flag.id) }
        } catch {
            await MainActor.run {
                errorMessage = "Could not complete action. Please try again."
                isWorking = false
            }
        }
    }

    private func handleEditItem() async {
        guard flag.itemType == "movement" else {
            await MainActor.run { showUnsupportedAlert = true }
            return
        }
        isWorking = true
        errorMessage = nil
        do {
            let movement = try await APIClient.shared.adminFetchMovement(id: flag.itemID)
            await MainActor.run {
                fetchedMovement = movement
                showEditMovement = true
                isWorking = false
            }
        } catch {
            await MainActor.run {
                errorMessage = "Could not load item. Please try again."
                isWorking = false
            }
        }
    }
}
