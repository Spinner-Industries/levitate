import SwiftUI
import AuthKit

struct MarketplaceExercisesView: View {
    @EnvironmentObject var userSession: UserSession

    @State private var exercises: [Exercise] = []
    @State private var isLoading = false
    @State private var loadError: String?
    @State private var searchText = ""
    @State private var selectedType = "All"
    @State private var showAddExercise = false
    @State private var deleteError: Error?
    // Bumped when a delete fails: rebuilds the List, whose swipe already took the row away.
    @State private var listVersion = 0

    private let typeFilters = ["All", "Sets & Reps", "Timer", "Distance"]

    var filtered: [Exercise] {
        exercises.filter { exercise in
            let matchesType: Bool = {
                switch selectedType {
                case "Sets & Reps": return exercise.exerciseType == "set"
                case "Timer":       return exercise.exerciseType == "timer"
                case "Distance":    return exercise.exerciseType == "distance"
                default:            return true
                }
            }()
            return matchesType && exercise.matchesSearch(searchText)
        }
    }

    var body: some View {
        VStack(spacing: 0) {
            typeFilter
            Divider()
            contentArea
        }
        .searchable(text: $searchText, prompt: "Search exercises")
        .safeAreaInset(edge: .bottom) {
            if userSession.isAdmin {
                Button(action: { showAddExercise = true }) {
                    Label("Add Exercise", systemImage: "plus")
                        .frame(maxWidth: .infinity)
                }
                .buttonStyle(.borderedProminent)
                .padding()
                .background(.bar)
            }
        }
        .sheet(isPresented: $showAddExercise) {
            AddMarketExerciseView { newExercise in
                exercises.append(newExercise)
            }
        }
        .navigationDestination(for: Exercise.self) { exercise in
            ExerciseMarketDetailView(
                exercise: exercise,
                onUpdated: { updated in
                    if let idx = exercises.firstIndex(where: { $0.id == updated.id }) {
                        exercises[idx] = updated
                    }
                },
                onDeleted: {
                    exercises.removeAll { $0.id == exercise.id }
                }
            )
        }
        .errorAlert("Couldn't Delete Exercise", error: $deleteError)
        .task { await load() }
        .refreshable { await load() }
    }

    @ViewBuilder
    private var contentArea: some View {
        if isLoading && exercises.isEmpty {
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
                "No Exercises",
                systemImage: AppIcon.exercise.systemImage,
                description: Text(searchText.isEmpty ? "No exercises in this category yet." : "No results for \"\(searchText)\".")
            )
        } else {
            List {
                ForEach(filtered) { exercise in
                    NavigationLink(value: exercise) {
                        ExerciseRow(exercise: exercise, matchedAlias: exercise.matchedAlias(searchText))
                    }
                    .cardListRow()
                }
                .onDelete { offsets in
                    if userSession.isAdmin { deleteExercises(at: offsets) }
                }
            }
            .id(listVersion)
            .listStyle(.plain)
        }
    }

    private var typeFilter: some View {
        ScrollView(.horizontal, showsIndicators: false) {
            HStack(spacing: 8) {
                ForEach(typeFilters, id: \.self) { type in
                    FilterChip(title: type, isSelected: selectedType == type) { selectedType = type }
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
            exercises = try await APIClient.shared.fetchExercises()
        } catch {
            loadError = "Failed to load exercises."
        }
    }

    /// Rows go only once the API has deleted them; a failure leaves the row.
    private func deleteExercises(at offsets: IndexSet) {
        let toDelete = offsets.map { filtered[$0] }
        Task {
            let result = await ListDeletion.run(toDelete) { try await APIClient.shared.adminDeleteExercise(id: $0.id) }
            exercises.removeAll { result.deleted.contains($0.id) }
            deleteError = result.error
            if result.error != nil { listVersion += 1 }
        }
    }
}
