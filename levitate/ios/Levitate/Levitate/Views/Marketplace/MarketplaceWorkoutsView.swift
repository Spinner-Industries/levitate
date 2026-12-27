import SwiftUI
import AuthKit

struct MarketplaceWorkoutsView: View {
    @State private var workoutsState = LoadState<[Workout]>()
    @State private var allSports: [Sport] = []
    @State private var selectedSportId: String? = nil
    @State private var searchText = ""
    private let fetchSports: () async throws -> [Sport]
    private let fetchWorkouts: (_ sportId: String?) async throws -> [Workout]

    init(
        fetchSports: @escaping () async throws -> [Sport] = { try await APIClient.shared.fetchSports() },
        fetchWorkouts: @escaping (_ sportId: String?) async throws -> [Workout] = {
            try await APIClient.shared.fetchMarketplaceWorkouts(sportId: $0)
        }
    ) {
        self.fetchSports = fetchSports
        self.fetchWorkouts = fetchWorkouts
    }

    private var workouts: [Workout] { workoutsState.value ?? [] }

    var filtered: [Workout] {
        guard !searchText.isEmpty else { return workouts }
        return workouts.filter { workout in
            workout.name.localizedCaseInsensitiveContains(searchText) ||
            (workout.sportName ?? "").localizedCaseInsensitiveContains(searchText)
        }
    }

    var body: some View {
        // Stacked, so the pinned bar outlives a change of what contentArea shows.
        VStack(spacing: 0) {
            contentArea
        }
        .safeAreaInset(edge: .top, spacing: 0) {
            VStack(spacing: 0) {
                InlineSearchBar(text: $searchText, prompt: "Search workouts")
                    .padding(.horizontal, 8)
                sportFilter
                Divider()
            }
            .pinnedBarBackground()
        }
        .navigationDestination(for: Workout.self) { workout in
            MarketplaceWorkoutDetailView(workout: workout)
                .onAppear(perform: LibraryProgressionsTip.used)
        }
        .task { await loadAll() }
        .refreshable { await loadAll() }
    }

    private var contentArea: some View {
        // Always a list, with the other states over it: the large title goes
        // with the scroll view when a change of state or sub-tab removes it.
        List(filtered) { workout in
            NavigationLink(value: workout) {
                WorkoutMarketRow(workout: workout)
            }
            .cardListRow()
        }
        .listStyle(.plain)
        .overlay {
            LoadStateView(workoutsState, failedTitle: "Couldn't Load Workouts", retry: load) { _ in
                if filtered.isEmpty { noMatches }
            } empty: {
                noMatches
            }
        }
    }

    private var noMatches: some View {
        ContentUnavailableView(
            "No Workouts",
            systemImage: AppIcon.workout.systemImage,
            description: Text(searchText.isEmpty
                ? (selectedSportId == nil ? "No marketplace workouts yet." : "No workouts for this sport.")
                : "No results for \"\(searchText)\".")
        )
    }

    private var sportFilter: some View {
        ScrollView(.horizontal, showsIndicators: false) {
            HStack(spacing: 8) {
                FilterChip(title: "All", isSelected: selectedSportId == nil) { selectSport(nil) }
                ForEach(allSports) { sport in
                    FilterChip(title: sport.label, isSelected: selectedSportId == sport.id) { selectSport(sport.id) }
                }
            }
            .padding(.horizontal)
        }
        .padding(.vertical, 8)
    }

    private func selectSport(_ id: String?) {
        selectedSportId = id
        Task { await load() }
    }

    /// The sport chips only filter, so a failed sports fetch leaves "All"
    /// rather than failing the screen; the workouts are what must load.
    private func loadAll() async {
        async let sportsResult = try? fetchSports()
        await load()
        if let sports = await sportsResult { allSports = sports }
    }

    private func load() async {
        workoutsState.begin()
        do {
            workoutsState.finish(.success(try await fetchWorkouts(selectedSportId)))
        } catch {
            workoutsState.finish(.failure(error))
        }
    }
}

// MARK: - Row

struct WorkoutMarketRow: View {
    let workout: Workout

    var body: some View {
        ListRow(workout.name, secondary: workout.listDetail) {
            ListRowPlaceholder(icon: .workout)
        } badges: {
            MarketplaceFreeBadge()
        }
    }
}
