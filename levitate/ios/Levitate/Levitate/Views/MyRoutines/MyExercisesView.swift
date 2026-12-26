import SwiftUI
import AuthKit

struct MyExercisesView: View {
    @EnvironmentObject var userSession: UserSession

    @State private var exercisesState = LoadState<[Exercise]>()
    @State private var deleteError: Error?
    // Bumped when a delete fails: rebuilds the List, whose swipe already took the row away.
    @State private var listVersion = 0
    @State private var searchText = ""
    @State private var selectedType = "All"
    @State private var showAdd = false
    @State private var showCatalog = false

    private let types = ["All", "Sets & Reps", "Timer", "Distance"]

    private let fetchExercises: () async throws -> [Exercise]

    init(fetchExercises: @escaping () async throws -> [Exercise] = { try await APIClient.shared.fetchMyExercises() }) {
        self.fetchExercises = fetchExercises
    }

    private var exercises: [Exercise] { exercisesState.value ?? [] }

    var filtered: [Exercise] {
        exercises.filter { e in
            let matchesType = selectedType == "All" ||
                e.exerciseTypeLabel == selectedType
            return matchesType && e.matchesSearch(searchText)
        }
    }

    var body: some View {
        // Stacked, so the pinned bar outlives a change of what contentArea shows.
        VStack(spacing: 0) {
            contentArea
        }
        .safeAreaInset(edge: .top, spacing: 0) {
            VStack(spacing: 0) {
                InlineSearchBar(text: $searchText, prompt: "Search exercises")
                    .padding(.horizontal, 8)
                typeFilter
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
            CatalogBrowserSheet(title: "Exercise Catalog") {
                MarketplaceExercisesView()
            }
        }
        .sheet(isPresented: $showAdd) {
            AddMyExerciseView { newExercise in
                exercisesState.edit { $0.insert(newExercise, at: 0) }
            }
        }
        .navigationDestination(for: Exercise.self) { exercise in
            MyExerciseDetailView(
                exercise: exercise,
                onUpdated: { updated in
                    exercisesState.edit { list in
                        if let idx = list.firstIndex(where: { $0.id == updated.id }) {
                            list[idx] = updated
                        }
                    }
                },
                onDeleted: {
                    exercisesState.edit { $0.removeAll { $0.id == exercise.id } }
                },
                onVersionAdded: { added in
                    if added.isCustom { exercisesState.edit { $0.insert(added, at: 0) } }
                }
            )
        }
        .errorAlert("Couldn't Delete Exercise", error: $deleteError)
        .task { await load() }
        .refreshable { await load() }
    }

    private var contentArea: some View {
        LoadStateView(exercisesState, failedTitle: "Couldn't Load Exercises", retry: load) { _ in
            if filtered.isEmpty {
                noMatches
            } else {
                List {
                    ForEach(filtered) { exercise in
                        NavigationLink(value: exercise) {
                            MyExerciseRow(exercise: exercise, matchedAlias: exercise.matchedAlias(searchText))
                        }
                    }
                    .onDelete { offsets in
                        deleteExercises(at: offsets)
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
        let copy = MyExercisesEmptyCopy(hasExercises: !exercises.isEmpty, selectedType: selectedType, searchText: searchText)
        return ContentUnavailableView(
            copy.title,
            systemImage: AppIcon.exercise.systemImage,
            description: Text(copy.description)
        )
    }

    private var typeFilter: some View {
        ScrollView(.horizontal, showsIndicators: false) {
            HStack(spacing: 8) {
                ForEach(types, id: \.self) { type in
                    Button(type) { selectedType = type }
                        .buttonStyle(.bordered)
                        .buttonBorderShape(.capsule)
                        .tint(selectedType == type ? .primary : .secondary)
                }
            }
            .padding(.horizontal)
            .padding(.vertical, 8)
        }
    }

    private func load() async {
        exercisesState.begin()
        do {
            exercisesState.finish(.success(try await fetchExercises()))
        } catch {
            exercisesState.finish(.failure(error))
        }
    }

    /// Rows go only once the API has deleted them; a failure leaves the row.
    /// Catalog-approved items can't be deleted and are skipped.
    private func deleteExercises(at offsets: IndexSet) {
        let toDelete = offsets.map { filtered[$0] }.filter { $0.catalogStatus != "approved" }
        Task {
            let result = await ListDeletion.run(toDelete) { try await APIClient.shared.deleteMyExercise(id: $0.id) }
            exercisesState.edit { $0.removeAll { result.deleted.contains($0.id) } }
            deleteError = result.error
            if result.error != nil { listVersion += 1 }
        }
    }
}

// MARK: - Empty state

/// Says why the list is empty: no exercises yet, or a type filter or search
/// hiding the ones the user has.
struct MyExercisesEmptyCopy {
    let hasExercises: Bool
    let selectedType: String
    let searchText: String

    private var isFiltered: Bool { selectedType != "All" }

    var title: String {
        hasExercises || !searchText.isEmpty ? "No Matching Exercises" : "No Exercises"
    }

    var description: String {
        switch (searchText.isEmpty, isFiltered) {
        case (false, true): "No results for \"\(searchText)\" with the \(selectedType) filter."
        case (false, false): "No results for \"\(searchText)\"."
        case (true, true) where hasExercises: "No exercises match the \(selectedType) filter."
        default: "Tap + to create your first custom exercise."
        }
    }
}

// MARK: - Row

private struct MyExerciseRow: View {
    let exercise: Exercise
    /// The alias the search found this row through.
    let matchedAlias: String?

    var body: some View {
        HStack(spacing: 12) {
            ExerciseIconView(exercise: exercise)

            VStack(alignment: .leading, spacing: 2) {
                HStack(spacing: 4) {
                    Text(exercise.displayName).font(.body)
                    ExerciseWeightIcon(exercise: exercise)
                }
                if let matchedAlias {
                    Text(ExerciseAliasCopy.alsoCalled(matchedAlias))
                        .font(.caption).foregroundStyle(.secondary)
                }
                if !exercise.movementName.isEmpty {
                    Text(exercise.movementName)
                        .font(.caption).foregroundStyle(.secondary)
                }
                if !exercise.summaryLine.isEmpty {
                    Text(exercise.summaryLine)
                        .font(.caption2).foregroundStyle(.tertiary)
                }
            }

            Spacer()
            CatalogStatusBadge(status: exercise.catalogStatus)
        }
        .padding(.vertical, 2)
    }

}
