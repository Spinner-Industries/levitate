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
                        ExerciseMarketRow(exercise: exercise, matchedAlias: exercise.matchedAlias(searchText))
                    }
                    .cardListRow()
                }
                .onDelete { offsets in
                    if userSession.isAdmin { deleteExercises(at: offsets) }
                }
            }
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

    private func deleteExercises(at offsets: IndexSet) {
        let toDelete = offsets.map { filtered[$0] }
        Task {
            for exercise in toDelete {
                do {
                    try await APIClient.shared.adminDeleteExercise(id: exercise.id)
                    await MainActor.run {
                        exercises.removeAll { $0.id == exercise.id }
                    }
                } catch {}
            }
        }
    }
}

// MARK: - Row

struct ExerciseMarketRow: View {
    let exercise: Exercise
    /// The alias the search found this row through (ADR 068).
    var matchedAlias: String? = nil

    var body: some View {
        HStack(spacing: 12) {
            ExerciseIconView(exercise: exercise)

            VStack(alignment: .leading, spacing: 2) {
                HStack(spacing: 4) {
                    Text(exercise.displayName)
                        .font(.body)
                    ExerciseWeightIcon(exercise: exercise)
                }
                if let matchedAlias {
                    Text(ExerciseAliasCopy.alsoCalled(matchedAlias))
                        .font(.caption).foregroundStyle(.secondary)
                }
                HStack(spacing: 4) {
                    if !exercise.movementName.isEmpty {
                        Text(exercise.movementName)
                            .font(.caption)
                            .foregroundStyle(.secondary)
                    }
                    if !exercise.summaryLine.isEmpty {
                        Text("·")
                            .font(.caption)
                            .foregroundStyle(.tertiary)
                        Text(exercise.summaryLine)
                            .font(.caption)
                            .foregroundStyle(.secondary)
                    }
                }
            }
        }
        .padding(.vertical, 2)
    }
}
