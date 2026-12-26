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
                sportFilter
                Divider()
            }
            .background(.bar)
        }
        .searchable(text: $searchText, prompt: "Search workouts")
        .navigationDestination(for: Workout.self) { workout in
            MarketplaceWorkoutDetailView(workout: workout)
                .onAppear(perform: LibraryProgressionsTip.used)
        }
        .task { await loadAll() }
        .refreshable { await loadAll() }
    }

    private var contentArea: some View {
        LoadStateView(workoutsState, failedTitle: "Couldn't Load Workouts", retry: load) { _ in
            if filtered.isEmpty {
                noMatches
            } else {
                List(filtered) { workout in
                    NavigationLink(value: workout) {
                        WorkoutMarketRow(workout: workout)
                    }
                    .cardListRow()
                }
                .listStyle(.plain)
            }
        } empty: {
            noMatches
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
                Button("All") { selectSport(nil) }
                    .buttonStyle(.bordered)
                    .buttonBorderShape(.capsule)
                    .tint(selectedSportId == nil ? .primary : .secondary)

                ForEach(allSports) { sport in
                    Button(sport.label) { selectSport(sport.id) }
                        .buttonStyle(.bordered)
                        .buttonBorderShape(.capsule)
                        .tint(selectedSportId == sport.id ? .primary : .secondary)
                }
            }
            .padding(.horizontal)
            .padding(.vertical, 8)
        }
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
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    /// At accessibility sizes the Free badge and exercise count drop below the
    /// name instead of squeezing it into a mid-word wrap beside them.
    static func stacksDetails(at size: DynamicTypeSize) -> Bool {
        size.isAccessibilitySize
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            if Self.stacksDetails(at: dynamicTypeSize) {
                Text(workout.name)
                    .font(.body)
                    .fixedSize(horizontal: false, vertical: true)
                    .frame(maxWidth: .infinity, alignment: .leading)
                HStack(spacing: 8) {
                    MarketplaceFreeBadge()
                        .fixedSize()
                    exerciseCount
                }
            } else {
                HStack {
                    Text(workout.name)
                        .font(.body)
                    Spacer()
                    MarketplaceFreeBadge()
                    exerciseCount
                }
            }
            let tagsLayout = Self.stacksDetails(at: dynamicTypeSize)
                ? AnyLayout(VStackLayout(alignment: .leading, spacing: 4))
                : AnyLayout(HStackLayout(spacing: 8))
            tagsLayout {
                if let sportName = workout.sportName, !sportName.isEmpty {
                    Label(sportName, systemImage: "medal")
                        .font(.caption)
                        .foregroundStyle(.secondary)
                }
                Text(workout.sessionModeLabel)
                    .font(.caption)
                    .foregroundStyle(.secondary)
            }
        }
        .padding(.vertical, 2)
    }

    private var exerciseCount: some View {
        Text("\(workout.exerciseCount) exercises")
            .font(.caption)
            .foregroundStyle(.secondary)
    }
}
