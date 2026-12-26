import SwiftUI
import AuthKit

// MARK: - List

struct CatalogMovementAdminView: View {
    @State private var movements: [Movement] = []
    @State private var muscles: [Muscle] = []
    @State private var isLoading = false
    @State private var loadError: String?
    @State private var searchText = ""
    @State private var selectedCategory = "All"
    @State private var selectedMuscle: String? = nil
    @State private var showAddMovement = false
    @State private var showMusclePicker = false
    @State private var softDeleteError: String?

    private let categories = ["All", "Push", "Pull", "Legs", "Core", "Cardio", "Olympic", "Other"]

    private var filtered: [Movement] {
        movements.filter { movement in
            let matchesCategory = selectedCategory == "All" ||
                movement.category.lowercased() == selectedCategory.lowercased()
            let matchesSearch = searchText.isEmpty ||
                movement.name.localizedCaseInsensitiveContains(searchText)
            let matchesMuscle = selectedMuscle == nil ||
                movement.muscleTargeted.contains {
                    $0.caseInsensitiveCompare(selectedMuscle!) == .orderedSame
                }
            return matchesCategory && matchesSearch && matchesMuscle
        }
    }

    var body: some View {
        VStack(spacing: 0) {
            categoryFilter
            Divider()
            contentArea
        }
        .searchable(text: $searchText, prompt: "Search movements")
        .navigationTitle("Catalog Movements")
        .bugReportToolbarItem()
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            ToolbarItem(placement: .topBarTrailing) {
                Button { showAddMovement = true } label: {
                    Image(systemName: "plus")
                }
            }
        }
        .sheet(isPresented: $showAddMovement) {
            AddMovementView { newMovement in
                movements.append(newMovement)
                movements.sort { $0.name < $1.name }
            }
        }
        .sheet(isPresented: $showMusclePicker) {
            MuscleSelectorSheet(
                muscles: muscles,
                selected: selectedMuscle.map { [$0] }.map(Set.init) ?? [],
                onSelect: { muscle in selectedMuscle = muscle.name }
            )
        }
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
        } else if filtered.isEmpty {
            ContentUnavailableView(
                "No Movements",
                systemImage: AppIcon.movement.systemImage,
                description: Text(searchText.isEmpty
                    ? "No catalog movements in this category."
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
                ForEach(filtered) { movement in
                    NavigationLink {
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
                    } label: {
                        CatalogMovementRow(movement: movement)
                    }
                }
                .onDelete { offsets in
                    softDelete(at: offsets)
                }
            }
            .listStyle(.plain)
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
                    FilterChip(title: muscle, isSelected: true, clears: true) { selectedMuscle = nil }
                        .accessibilityLabel(SlotDrillDownCopy.clearMuscle(muscle))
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
            async let movementsResult = APIClient.shared.adminFetchCatalogMovements()
            async let musclesResult = APIClient.shared.fetchMuscles()
            (movements, muscles) = try await (movementsResult, musclesResult)
        } catch {
            loadError = "Failed to load movements."
        }
    }

    private func softDelete(at offsets: IndexSet) {
        let toDelete = offsets.map { filtered[$0] }
        softDeleteError = nil
        Task {
            for movement in toDelete {
                do {
                    try await APIClient.shared.adminSoftDeleteMovement(id: movement.id)
                    await MainActor.run {
                        movements.removeAll { $0.id == movement.id }
                    }
                } catch {
                    await MainActor.run {
                        softDeleteError = "Could not remove \"\(movement.name)\" from catalog."
                    }
                }
            }
        }
    }
}

// MARK: - Row

private struct CatalogMovementRow: View {
    let movement: Movement

    var body: some View {
        ListRow(movement.name, secondary: ListRowLayout.secondary(
            [movement.category, movement.muscleTargeted.prefix(2).joined(separator: ", ")])) {
            MovementPictureView(movement: movement)
        }
    }
}
