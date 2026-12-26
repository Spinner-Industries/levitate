import SwiftUI
import AuthKit

struct MyMovementsView: View {
    @EnvironmentObject var userSession: UserSession

    @State private var movementsState = LoadState<[Movement]>()
    @State private var deleteError: Error?
    // Bumped when a delete fails: rebuilds the List, whose swipe already took the row away.
    @State private var listVersion = 0
    @State private var searchText = ""
    @State private var selectedCategory = "All"
    @State private var showAdd = false
    @State private var showCatalog = false

    private let categories = ["All", "Push", "Pull", "Legs", "Core", "Cardio", "Olympic", "Other"]

    private let fetchMovements: () async throws -> [Movement]

    init(fetchMovements: @escaping () async throws -> [Movement] = { try await APIClient.shared.fetchMyMovements() }) {
        self.fetchMovements = fetchMovements
    }

    private var movements: [Movement] { movementsState.value ?? [] }

    var filtered: [Movement] {
        movements.filter { m in
            let matchesCategory = selectedCategory == "All" ||
                m.category.lowercased() == selectedCategory.lowercased()
            let matchesSearch = searchText.isEmpty ||
                m.name.localizedCaseInsensitiveContains(searchText)
            return matchesCategory && matchesSearch
        }
    }

    var body: some View {
        // Stacked, so the pinned bar outlives a change of what contentArea shows.
        VStack(spacing: 0) {
            contentArea
        }
        .safeAreaInset(edge: .top, spacing: 0) {
            VStack(spacing: 0) {
                InlineSearchBar(text: $searchText, prompt: "Search movements")
                    .padding(.horizontal, 8)
                categoryFilter
                Divider()
            }
            .background(.bar)
        }
        .toolbar {
            ToolbarItem(placement: .topBarLeading) {
                Button { showCatalog = true } label: {
                    Label("Browse Catalog", systemImage: AppIcon.library.systemImage)
                }
            }
            ToolbarItem(placement: .topBarTrailing) {
                Button { showAdd = true } label: {
                    Image(systemName: "plus")
                }
            }
        }
        .sheet(isPresented: $showCatalog, onDismiss: { Task { await load() } }) {
            CatalogBrowserSheet(title: "Movement Catalog") {
                MovementsView()
            }
        }
        .sheet(isPresented: $showAdd) {
            AddMyMovementView { newMovement in
                movementsState.edit { $0.insert(newMovement, at: 0) }
            }
        }
        .navigationDestination(for: Movement.self) { movement in
            MyMovementDetailView(
                movement: movement,
                onUpdated: { updated in
                    movementsState.edit { list in
                        if let idx = list.firstIndex(where: { $0.id == updated.id }) {
                            list[idx] = updated
                        }
                    }
                },
                onDeleted: {
                    movementsState.edit { $0.removeAll { $0.id == movement.id } }
                }
            )
        }
        .errorAlert("Couldn't Delete Movement", error: $deleteError)
        .task { await load() }
        .refreshable { await load() }
    }

    private var contentArea: some View {
        LoadStateView(movementsState, failedTitle: "Couldn't Load Movements", retry: load) { _ in
            if filtered.isEmpty {
                noMatches
            } else {
                List {
                    ForEach(filtered) { movement in
                        NavigationLink(value: movement) {
                            MyMovementRow(movement: movement)
                        }
                    }
                    .onDelete { offsets in
                        deleteMovements(at: offsets)
                    }
                }
                .id(listVersion)
                .listStyle(.plain)
            }
        } empty: {
            noMatches
        }
    }

    private var noMatches: some View {
        ContentUnavailableView(
            "No Movements",
            systemImage: AppIcon.movement.systemImage,
            description: Text(searchText.isEmpty
                ? "Tap + to create your first custom movement."
                : "No results for \"\(searchText)\".")
        )
    }

    private var categoryFilter: some View {
        ScrollView(.horizontal, showsIndicators: false) {
            HStack(spacing: 8) {
                ForEach(categories, id: \.self) { cat in
                    Button(cat) { selectedCategory = cat }
                        .buttonStyle(.bordered)
                        .buttonBorderShape(.capsule)
                        .tint(selectedCategory == cat ? .primary : .secondary)
                }
            }
            .padding(.horizontal)
            .padding(.vertical, 8)
        }
    }

    private func load() async {
        movementsState.begin()
        do {
            movementsState.finish(.success(try await fetchMovements()))
        } catch {
            movementsState.finish(.failure(error))
        }
    }

    /// Rows go only once the API has deleted them; a failure leaves the row.
    /// Catalog-approved items can't be deleted and are skipped.
    private func deleteMovements(at offsets: IndexSet) {
        let toDelete = offsets.map { filtered[$0] }.filter { $0.catalogStatus != "approved" }
        Task {
            let result = await ListDeletion.run(toDelete) { try await APIClient.shared.deleteMyMovement(id: $0.id) }
            movementsState.edit { $0.removeAll { result.deleted.contains($0.id) } }
            deleteError = result.error
            if result.error != nil { listVersion += 1 }
        }
    }
}

// MARK: - Row

private struct MyMovementRow: View {
    let movement: Movement

    private var photoURL: URL? {
        guard movement.hasPhoto else { return nil }
        return URL(string: AuthKit.config.apiBaseURL + "/movements/\(movement.id)/photo")
    }

    var body: some View {
        HStack(spacing: 12) {
            if let url = photoURL {
                AsyncImage(url: url) { phase in
                    switch phase {
                    case .success(let image): image.resizable().scaledToFill()
                    default: iconPlaceholder
                    }
                }
                .frame(width: 40, height: 40)
                .clipShape(RoundedRectangle(cornerRadius: 6))
            } else {
                iconPlaceholder.frame(width: 40)
            }

            VStack(alignment: .leading, spacing: 2) {
                Text(movement.name).font(.body)
                if !movement.muscleTargeted.isEmpty {
                    Text(movement.muscleTargeted.joined(separator: ", "))
                        .font(.caption).foregroundStyle(.secondary)
                }
            }

            Spacer()
            CatalogStatusBadge(status: movement.catalogStatus)
        }
        .padding(.vertical, 2)
    }

    private var iconPlaceholder: some View {
        MovementIconView(icon: movement.icon, pose: movement.pose)
    }
}
