import SwiftUI
import AuthKit

struct MovementsView: View {
    @EnvironmentObject var userSession: UserSession

    @State private var movements: [Movement] = []
    @State private var isLoading = false
    @State private var loadError: String?
    @State private var searchText = ""
    @State private var selectedCategory = "All"
    /// The `body_region` tapped on the map.
    @State private var selectedMuscle: String? = nil
    @State private var showAddMovement = false
    @State private var deleteError: Error?
    // Bumped when a delete fails: rebuilds the List, whose swipe already took the row away.
    @State private var listVersion = 0
    @State private var showMusclePicker = false

    private let categories = ["All", "Push", "Pull", "Legs", "Core", "Cardio", "Olympic", "Other"]

    private let fetchMovements: () async throws -> [Movement]

    init(fetchMovements: @escaping () async throws -> [Movement] = { try await APIClient.shared.fetchMovements() }) {
        self.fetchMovements = fetchMovements
    }

    var filtered: [Movement] {
        let matching = movements.filter { movement in
            let matchesCategory = selectedCategory == "All" ||
                movement.category.lowercased() == selectedCategory.lowercased()
            let matchesSearch = searchText.isEmpty ||
                movement.name.localizedCaseInsensitiveContains(searchText)
            return matchesCategory && matchesSearch
        }
        return SlotDrillDown.movements(matching, workingRegion: selectedMuscle)
    }

    var body: some View {
        contentArea
        .searchable(text: $searchText, prompt: "Search movements")
        .safeAreaInset(edge: .bottom) {
            if userSession.isAdmin {
                Button(action: { showAddMovement = true }) {
                    Label("Add Movement", systemImage: "plus")
                        .frame(maxWidth: .infinity)
                }
                .buttonStyle(.borderedProminent)
                .padding()
                .background(.bar)
            }
        }
        .sheet(isPresented: $showAddMovement) {
            AddMovementView { newMovement in
                movements.append(newMovement)
            }
        }
        .sheet(isPresented: $showMusclePicker) {
            MuscleMapPickerSheet(selected: selectedMuscle) { selectedMuscle = $0 }
        }
        .navigationDestination(for: Movement.self) { movement in
            MovementDetailView(
                movement: movement,
                onUpdated: { updated in
                    if let idx = movements.firstIndex(where: { $0.id == updated.id }) {
                        movements[idx] = updated
                    }
                },
                onDeleted: {
                    movements.removeAll { $0.id == movement.id }
                }
            )
        }
        .errorAlert("Couldn't Delete Movement", error: $deleteError)
        .task { await load() }
        .refreshable { await load() }
    }

    @ViewBuilder
    private var contentArea: some View {
        if isLoading && movements.isEmpty {
            ProgressView()
                .frame(maxWidth: .infinity, maxHeight: .infinity)
        } else if let msg = loadError {
            ContentUnavailableView(
                "Couldn't Load",
                systemImage: "exclamationmark.triangle",
                description: Text(msg)
            )
        } else {
            // The chips are the list's pinned header, not a row above it: as
            // the first view under the catalog sheet's navigation bar, a
            // horizontal ScrollView was drawn behind the bar, out of reach.
            List {
                Section {
                    ForEach(filtered) { movement in
                        NavigationLink(value: movement) {
                            MovementRow(movement: movement)
                        }
                        .cardListRow()
                    }
                    .onDelete { offsets in
                        if userSession.isAdmin { deleteMovements(at: offsets) }
                    }
                } header: {
                    categoryFilter
                        .listRowInsets(EdgeInsets())
                        .textCase(nil)
                }
            }
            .id(listVersion)
            .listStyle(.plain)
            .overlay {
                if filtered.isEmpty {
                    ContentUnavailableView(
                        "No Exercises",
                        systemImage: AppIcon.movement.systemImage,
                        description: Text(searchText.isEmpty ? "No exercises in this category yet." : "No results for \"\(searchText)\".")
                    )
                    // Leaves the chips above it tappable.
                    .allowsHitTesting(false)
                }
            }
        }
    }

    private var categoryFilter: some View {
        ScrollView(.horizontal, showsIndicators: false) {
            HStack(spacing: 8) {
                ForEach(categories, id: \.self) { cat in
                    FilterChip(title: cat, isSelected: selectedCategory == cat) { selectedCategory = cat }
                }
                Divider().frame(height: 20)
                if let muscle = selectedMuscle {
                    MuscleFilterChip(region: muscle) { selectedMuscle = nil }
                } else {
                    FilterChip(title: "Muscle", systemImage: AppIcon.muscle.systemImage, isSelected: false) {
                        showMusclePicker = true
                    }
                }
            }
            .padding(.horizontal)
            .padding(.vertical, 8)
        }
    }

    private func load() async {
        isLoading = true
        loadError = nil
        defer { isLoading = false }
        do {
            movements = try await fetchMovements()
        } catch {
            loadError = "Failed to load exercises."
        }
    }

    /// Rows go only once the API has deleted them; a failure leaves the row.
    private func deleteMovements(at offsets: IndexSet) {
        let toDelete = offsets.map { filtered[$0] }
        Task {
            let result = await ListDeletion.run(toDelete) { try await APIClient.shared.adminDeleteMovement(id: $0.id) }
            movements.removeAll { result.deleted.contains($0.id) }
            deleteError = result.error
            if result.error != nil { listVersion += 1 }
        }
    }
}

// MARK: - Row

private struct MovementRow: View {
    let movement: Movement

    var body: some View {
        ListRow(movement.name, secondary: movement.muscleTargeted.isEmpty
                ? movement.category : movement.muscleTargeted.joined(separator: ", ")) {
            MovementPictureView(movement: movement)
        }
    }
}
