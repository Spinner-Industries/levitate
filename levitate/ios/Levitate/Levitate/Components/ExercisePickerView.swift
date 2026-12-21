import SwiftUI
import AuthKit

/// The user's own exercises and the public catalog, as the picker lists them.
struct ExercisePickerLibrary {
    var mine: [Exercise] = []
    var catalog: [Exercise] = []

    var isEmpty: Bool { mine.isEmpty && catalog.isEmpty }

    static func fetch() async throws -> ExercisePickerLibrary {
        if OnboardingUITestStub.isEnabled { return OnboardingUITestStub.shared.exerciseLibrary }
        async let catalog = APIClient.shared.fetchExercises()
        async let mine = APIClient.shared.fetchMyExercises()
        return try await ExercisePickerLibrary(mine: mine, catalog: catalog)
    }
}

/// Sheet that lets the user pick an exercise from both the public catalog and their own private exercises.
/// Present as a `.sheet` and handle the result in `onSelected`.
struct ExercisePickerView: View {
    var onSelected: (Exercise) -> Void
    var onCancel: (() -> Void)?

    @Environment(\.dismiss) private var dismiss
    @State private var library: LoadState<ExercisePickerLibrary>
    @State private var searchText = ""
    @State private var selectedCategory: String?
    @State private var selectedMovement: String?
    @State private var showAddExercise = false
    @State private var createdExercise: Exercise?
    // Set when the user taps "Create <query>" in the no-results state: the freshly
    // created exercise is opened in EditMyExerciseView so they can fill in details.
    @State private var exerciseToEdit: Exercise?
    // Set once that edit is saved, so onDismiss selects it into the workout.
    @State private var pendingSelection: Exercise?
    @State private var isCreating = false
    @State private var errorMessage: String?
    private let preloaded: Bool
    private let fetchLibrary: () async throws -> ExercisePickerLibrary
    private let dismissOnSelection: Bool
    private let title: String
    /// Shown above the filters: the add sheet's level picker.
    private let accessory: AnyView?

    init(publicExercises: [Exercise] = [], myExercises: [Exercise] = [], skipNetworkLoad: Bool = false, dismissOnSelection: Bool = true, title: String = "Select Exercise", accessory: AnyView? = nil, fetchLibrary: @escaping () async throws -> ExercisePickerLibrary = ExercisePickerLibrary.fetch, onCancel: (() -> Void)? = nil, onSelected: @escaping (Exercise) -> Void) {
        self.preloaded = skipNetworkLoad || !publicExercises.isEmpty || !myExercises.isEmpty
        self.dismissOnSelection = dismissOnSelection
        self.title = title
        self.accessory = accessory
        self.onCancel = onCancel
        self.onSelected = onSelected
        self.fetchLibrary = fetchLibrary
        let given = ExercisePickerLibrary(mine: myExercises, catalog: publicExercises)
        let preloaded = skipNetworkLoad || !given.isEmpty
        self._library = State(initialValue: !preloaded ? .loading : given.isEmpty ? .empty : .loaded(given))
    }

    private var myExercises: [Exercise] { library.value?.mine ?? [] }
    private var publicExercises: [Exercise] { library.value?.catalog ?? [] }

    private var trimmedSearch: String {
        searchText.trimmingCharacters(in: .whitespaces)
    }

    private var filteredMine: [Exercise] {
        ExercisePickerFilter.filter(myExercises, searchText: searchText, category: selectedCategory, movement: selectedMovement)
    }

    private var filteredPublic: [Exercise] {
        ExercisePickerFilter.filter(publicExercises, searchText: searchText, category: selectedCategory, movement: selectedMovement)
    }

    private var allExercises: [Exercise] {
        myExercises + publicExercises
    }

    private var categories: [String] {
        ExercisePickerFilter.categories(in: allExercises)
    }

    private var movements: [String] {
        ExercisePickerFilter.movements(in: allExercises, category: selectedCategory)
    }

    private var hasActiveFilters: Bool {
        selectedCategory != nil || selectedMovement != nil
    }

    var body: some View {
        NavigationStack {
            VStack(spacing: 0) {
                if let accessory {
                    accessory
                    Divider()
                }
                filterBar
                Divider()
                LoadStateView(library, failedTitle: "Couldn't Load Exercises", retry: load) { _ in
                    if filteredMine.isEmpty && filteredPublic.isEmpty {
                        noMatches
                    } else {
                        List {
                            if !filteredMine.isEmpty {
                                Section("My Exercises") {
                                    ForEach(filteredMine) { exercise in
                                        pickerRow(exercise)
                                    }
                                }
                            }
                            if !filteredPublic.isEmpty {
                                Section("Public") {
                                    ForEach(filteredPublic) { exercise in
                                        pickerRow(exercise)
                                    }
                                }
                            }
                        }
                        .listStyle(.insetGrouped)
                    }
                } empty: {
                    noMatches
                }
            }
            .navigationTitle(title)
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .searchable(text: $searchText, prompt: "Search exercises")
            .toolbar {
                ToolbarItem(placement: .topBarLeading) {
                    Button("Cancel") {
                        if let onCancel {
                            onCancel()
                        } else {
                            dismiss()
                        }
                    }
                }
                ToolbarItem(placement: .topBarTrailing) {
                    Button { showAddExercise = true } label: {
                        Image(systemName: "plus")
                    }
                }
            }
            .sheet(isPresented: $showAddExercise, onDismiss: {
                if let exercise = createdExercise {
                    select(exercise)
                }
            }) {
                AddMyExerciseView { newExercise in
                    createdExercise = newExercise
                    editLibrary { $0.mine.insert(newExercise, at: 0) }
                }
            }
            .sheet(item: $exerciseToEdit, onDismiss: {
                // Saving the edit selects the exercise into the workout and closes
                // the picker; cancelling leaves the created exercise in "My Exercises".
                if let selected = pendingSelection {
                    select(selected)
                }
            }) { exercise in
                EditMyExerciseView(exercise: exercise) { saved in
                    editLibrary { library in
                        if let i = library.mine.firstIndex(where: { $0.id == saved.id }) {
                            library.mine[i] = saved
                        }
                    }
                    pendingSelection = saved
                }
            }
            .alert("Couldn't Create Exercise", isPresented: showingError) {
                Button("OK", role: .cancel) {}
            } message: {
                Text(errorMessage ?? "")
            }
            .task { await load() }
        }
    }

    /// Nothing to list: none at all, none matching the filters, or none
    /// matching the search (with a quick Create).
    @ViewBuilder
    private var noMatches: some View {
        if searchText.isEmpty && !hasActiveFilters {
            VStack(spacing: 16) {
                Spacer()
                Image(systemName: AppIcon.exercise.systemImage)
                    .resizable().scaledToFit()
                    .frame(width: 48, height: 48)
                    .foregroundStyle(.secondary)
                Text("No Exercises")
                    .font(.title3.bold())
                Button("Create an Exercise") { showAddExercise = true }
                    .buttonStyle(.borderedProminent)
                Spacer()
            }
        } else if trimmedSearch.isEmpty {
            ContentUnavailableView {
                Label("No Matching Exercises", systemImage: "line.3.horizontal.decrease.circle")
            } description: {
                Text("No exercises match these filters.")
            } actions: {
                Button("Clear Filters") {
                    selectedCategory = nil
                    selectedMovement = nil
                }
                .buttonStyle(.borderedProminent)
            }
        } else {
            ContentUnavailableView {
                Label("No Results", systemImage: "magnifyingglass")
            } description: {
                Text("No exercises matching \"\(trimmedSearch)\".")
            } actions: {
                Button {
                    Task { await createAndEdit() }
                } label: {
                    if isCreating {
                        ProgressView()
                    } else {
                        Label("Create \u{201C}\(trimmedSearch)\u{201D}", systemImage: "plus")
                    }
                }
                .buttonStyle(.borderedProminent)
                .disabled(isCreating || trimmedSearch.isEmpty)
            }
        }
    }

    private var filterBar: some View {
        ScrollView(.horizontal, showsIndicators: false) {
            HStack(spacing: 8) {
                Menu {
                    Button("All Types") {
                        selectedCategory = nil
                        selectedMovement = nil
                    }
                    ForEach(categories, id: \.self) { category in
                        Button(category) {
                            selectedCategory = category
                            selectedMovement = nil
                        }
                    }
                } label: {
                    Label(selectedCategory ?? "Type", systemImage: "line.3.horizontal.decrease.circle")
                }
                .buttonStyle(.bordered)

                Menu {
                    Button("All Movements") { selectedMovement = nil }
                    ForEach(movements, id: \.self) { movement in
                        Button(movement) { selectedMovement = movement }
                    }
                } label: {
                    Label(selectedMovement ?? "Movement", systemImage: AppIcon.movement.systemImage)
                }
                .buttonStyle(.bordered)
                .disabled(movements.isEmpty)

                if selectedCategory != nil || selectedMovement != nil {
                    Button("Clear") {
                        selectedCategory = nil
                        selectedMovement = nil
                    }
                    .buttonStyle(.bordered)
                }
            }
            .padding(.horizontal)
            .padding(.vertical, 8)
        }
    }

    private func pickerRow(_ exercise: Exercise) -> some View {
        Button {
            select(exercise)
        } label: {
            HStack(spacing: 12) {
                ExerciseIconView(exercise: exercise)

                VStack(alignment: .leading, spacing: 2) {
                    HStack(spacing: 4) {
                        Text(exercise.displayName)
                            .foregroundStyle(.primary)
                        ExerciseWeightIcon(exercise: exercise)
                    }
                    if let alias = exercise.matchedAlias(searchText) {
                        Text(ExerciseAliasCopy.alsoCalled(alias))
                            .font(.caption)
                            .foregroundStyle(.secondary)
                    }
                    if !exercise.movementName.isEmpty {
                        Text(exercise.movementName)
                            .font(.caption)
                            .foregroundStyle(.secondary)
                    }
                    if !exercise.summaryLine.isEmpty {
                        Text(exercise.summaryLine)
                            .font(.caption2)
                            .foregroundStyle(.tertiary)
                    }
                }
                Spacer()
            }
        }
    }

    private func select(_ exercise: Exercise) {
        onSelected(exercise)
        if dismissOnSelection {
            dismiss()
        }
    }

    private var showingError: Binding<Bool> {
        Binding(get: { errorMessage != nil }, set: { if !$0 { errorMessage = nil } })
    }

    /// Creates a new private exercise named after the current search text (with
    /// sensible defaults), then opens it in EditMyExerciseView so the user can
    /// flesh it out. On save it's selected into the workout; see the edit sheet.
    private func createAndEdit() async {
        let name = trimmedSearch
        guard !name.isEmpty, !isCreating else { return }
        isCreating = true
        defer { isCreating = false }
        do {
            let created = try await APIClient.shared.createExercise(
                name: name,
                movementId: nil,
                movementName: "",
                exerciseType: "set",
                suggestedSets: nil,
                suggestedReps: nil,
                resistanceType: "weight",
                weightType: "barbell",
                bandTypeId: nil,
                laterality: .bilateral,
                suggestedDuration: nil,
                suggestedDistance: nil,
                distanceUnit: nil,
                notes: nil
            )
            editLibrary { $0.mine.insert(created, at: 0) }
            exerciseToEdit = created
        } catch APIError.conflict(let message) {
            errorMessage = message
        } catch {
            errorMessage = "Failed to create exercise. Please try again."
        }
    }

    private func editLibrary(_ change: (inout ExercisePickerLibrary) -> Void) {
        library.edit(empty: ExercisePickerLibrary(), isEmpty: \.isEmpty, change)
    }

    private func load() async {
        guard !preloaded else { return }
        library.begin()
        do {
            library.finish(.success(try await fetchLibrary()), isEmpty: \.isEmpty)
        } catch {
            library.finish(.failure(error), isEmpty: \.isEmpty)
        }
    }
}
