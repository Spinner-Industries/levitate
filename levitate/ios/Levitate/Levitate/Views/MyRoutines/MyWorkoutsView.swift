import SwiftUI
import AuthKit

/// The user's own workouts and the professional ones added to their library.
struct MyWorkoutsLibrary {
    var personalized: [Workout] = []
    var professional: [Workout] = []

    var isEmpty: Bool { personalized.isEmpty && professional.isEmpty }

    static func fetch() async throws -> MyWorkoutsLibrary {
        async let fetchPersonalized = APIClient.shared.fetchMyWorkouts()
        async let fetchProfessional = APIClient.shared.fetchMyProfessionalWorkouts()
        let (allMine, professional) = try await (fetchPersonalized, fetchProfessional)
        return make(mine: allMine, professional: professional)
    }

    /// The library from a fetch. An archived workout is never listed, even
    /// one a response still reports (`archived_at` set): it has left the
    /// library, not been deleted, and its history stays reachable.
    static func make(mine: [Workout], professional: [Workout]) -> MyWorkoutsLibrary {
        MyWorkoutsLibrary(
            personalized: mine.filter { $0.workoutType == "personalized" && $0.archivedAt == nil },
            professional: professional
        )
    }

    /// The library once the user's workout with this lineage is archived.
    func archiving(rootId: String) -> MyWorkoutsLibrary {
        var library = self
        library.personalized.removeAll { $0.rootId == rootId }
        return library
    }

    /// The library with a restored workout back at the top.
    func restoring(_ workout: Workout) -> MyWorkoutsLibrary {
        var library = self
        library.personalized.removeAll { $0.rootId == workout.rootId }
        library.personalized.insert(workout, at: 0)
        return library
    }
}

struct MyWorkoutsView: View {
    @State private var library = LoadState<MyWorkoutsLibrary>()
    @State private var showAdd = false
    @State private var deleteError: Error?
    // Bumped when a delete fails: rebuilds the List, whose swipe already took the row away.
    @State private var listVersion = 0
    @State private var removeError: Error?
    @State private var archiveRequest: ArchiveRequest?
    /// A new workout the first workout guide goes on with, opened once Add
    /// Workout has closed.
    @State private var createdForGuide: Workout?
    @State private var guidedWorkout: Workout?
    /// This visit's tip, decided once the list is on screen; nil when it may not show.
    @State private var addTip: TrainAddWorkoutTip?
    @Environment(AppNavigation.self) private var navigation: AppNavigation?
    @EnvironmentObject private var userSession: UserSession
    private let fetchLibrary: () async throws -> MyWorkoutsLibrary
    private let deleteWorkout: (Workout) async throws -> Void

    init(
        fetchLibrary: @escaping () async throws -> MyWorkoutsLibrary = MyWorkoutsLibrary.fetch,
        deleteWorkout: @escaping (Workout) async throws -> Void = { try await APIClient.shared.deleteWorkout(id: $0.id) }
    ) {
        self.fetchLibrary = fetchLibrary
        self.deleteWorkout = deleteWorkout
    }

    var body: some View {
        LoadStateView(library, failedTitle: "Couldn't Load Workouts", retry: load) { library in
            List {
                if !library.personalized.isEmpty {
                    Section {
                        ForEach(library.personalized) { workout in
                            NavigationLink(value: workout) {
                                workoutRow(workout)
                            }
                            .swipeActions(edge: .leading) {
                                Button("Archive") { archiveRequest = ArchiveRequest(workout) }
                                    .tint(Color.Theme.warning)
                            }
                        }
                        .onDelete { offsets in
                            deletePersonalized(offsets.map { library.personalized[$0] })
                        }
                    } header: {
                        SectionHeader("My Workouts", systemImage: "person")
                    }
                }

                if !library.professional.isEmpty {
                    Section {
                        ForEach(library.professional) { workout in
                            // The regular detail screen, not the Library one: a
                            // workout added to Train has to be startable here.
                            NavigationLink(destination: WorkoutDetailView(workoutId: workout.id, workoutName: workout.name)) {
                                workoutRow(workout, showBadge: true)
                            }
                        }
                        .onDelete { offsets in
                            removeFromLibrary(offsets.map { library.professional[$0] })
                        }
                    } header: {
                        SectionHeader("Professional Workouts", systemImage: "star")
                    }
                }
            }
            .id(listVersion)
            .listStyle(.insetGrouped)
        } empty: {
            ContentUnavailableView {
                Label("No Workouts", systemImage: AppIcon.workout.systemImage)
            } description: {
                Text("Add a trainer's workout from the Library, or create your own.")
            } actions: {
                Button("Browse the Library") { navigation?.browseLibrary(.workouts) }
                    .buttonStyle(.borderedProminent)
                Button("Create") { showAdd = true }
                    .buttonStyle(.bordered)
            }
        }
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                // An item of its own while the tip may show: a tip added to
                // the bar's existing item does not come up after a switch of tabs.
                if let addTip {
                    ToolbarItem(placement: .topBarTrailing) { addButton.screenTip(addTip) }
                } else {
                    ToolbarItem(placement: .topBarTrailing) { addButton }
                }
                ToolbarItem(placement: .topBarTrailing) {
                    NavigationLink {
                        ArchivedWorkoutsView(onRestored: { restored in
                            editLibrary { $0 = $0.restoring(restored) }
                        })
                    } label: {
                        Label("Archived", systemImage: "archivebox")
                    }
                    .accessibilityIdentifier("archivedWorkoutsButton")
                }
            }
            .navigationDestination(for: Workout.self) { workout in
                detail(workout)
            }
            .navigationDestination(item: $guidedWorkout) { workout in
                detail(workout)
            }
            .sheet(isPresented: $showAdd, onDismiss: {
                guidedWorkout = createdForGuide
                createdForGuide = nil
            }) {
                AddWorkoutView { newWorkout in
                    editLibrary { $0.personalized.insert(newWorkout, at: 0) }
                    if FirstWorkoutTour.runs(), let userID = userSession.profile?.id,
                       FirstWorkoutGuide.shows(forRootID: newWorkout.rootId, for: userID) {
                        createdForGuide = newWorkout
                    }
                }
            }
            .errorAlert("Couldn't Delete Workout", error: $deleteError)
            .errorAlert("Couldn't Remove Workout", error: $removeError)
            .archiveWorkoutFlow($archiveRequest) { archived in
                editLibrary { $0 = $0.archiving(rootId: archived.rootId) }
            }
            .onChange(of: navigation?.createWorkout, initial: true) { _, create in
                guard create == true else { return }
                showAdd = true
                navigation?.createWorkout = false
            }
            .task { await load() }
            .background { ScreenDidAppearReader(perform: beginTipVisit) }
            .onDisappear { addTip = nil }
            .onChange(of: showAdd) { _, adding in
                if adding { TrainAddWorkoutTip.used() }
            }
            .onChange(of: isPresenting) { _, presenting in
                if presenting { addTip = nil }
            }
    }

    private var addButton: some View {
        Button { showAdd = true } label: {
            Image(systemName: "plus")
        }
        .accessibilityIdentifier("addWorkoutButton")
    }

    /// Train's tip may show for this visit, never under Add Workout, even
    /// when Train opens straight into it.
    private func beginTipVisit() {
        let opensAdd = navigation?.createWorkout == true
        addTip = ScreenTips.mayShow(tourOnScreen: false) && !isPresenting && !opensAdd ? TrainAddWorkoutTip.unlessUsed() : nil
    }

    /// A sheet, dialog or alert of this list's own is up.
    private var isPresenting: Bool {
        showAdd || archiveRequest != nil || deleteError != nil || removeError != nil
    }

    private func detail(_ workout: Workout) -> some View {
        WorkoutDetailView(
            workout: workout,
            onUpdated: { updated in
                editLibrary { library in
                    if let i = library.personalized.firstIndex(where: { $0.rootId == updated.rootId }) {
                        library.personalized[i] = updated
                    }
                }
            },
            onDeleted: { deletedRootId in
                editLibrary { $0.personalized.removeAll { $0.rootId == deletedRootId } }
            },
            onArchived: { archivedRootId in
                editLibrary { $0 = $0.archiving(rootId: archivedRootId) }
            }
        )
    }

    private func workoutRow(_ workout: Workout, showBadge: Bool = false) -> some View {
        VStack(alignment: .leading, spacing: 4) {
            HStack {
                Text(workout.name)
                    .font(.body)
                if showBadge {
                    Spacer()
                    Text("Pro")
                        .font(.caption2)
                        .fontWeight(.semibold)
                        .padding(.horizontal, 6)
                        .padding(.vertical, 2)
                        .background(Color.Theme.accent.opacity(0.12))
                        .foregroundStyle(Color.Theme.accent)
                        .clipShape(Capsule())
                }
            }
            HStack(spacing: 8) {
                Label(workout.sessionModeLabel, systemImage: "figure.run")
                    .font(.caption)
                    .foregroundStyle(.secondary)
                Text("·").foregroundStyle(.tertiary)
                Text("\(workout.exerciseCount) exercise\(workout.exerciseCount == 1 ? "" : "s")")
                    .font(.caption)
                    .foregroundStyle(.secondary)
                if let sportName = workout.sportName, !sportName.isEmpty {
                    Text("·").foregroundStyle(.tertiary)
                    Label(sportName, systemImage: "medal")
                        .font(.caption)
                        .foregroundStyle(.secondary)
                }
            }
        }
        .padding(.vertical, 2)
    }

    private func editLibrary(_ change: (inout MyWorkoutsLibrary) -> Void) {
        library.edit(empty: MyWorkoutsLibrary(), isEmpty: \.isEmpty, change)
    }

    /// Rows go only once the API has deleted them; a failure leaves the row.
    private func deletePersonalized(_ toDelete: [Workout]) {
        Task {
            let result = await ListDeletion.run(toDelete, delete: deleteWorkout)
            editLibrary { $0.personalized.removeAll { result.deleted.contains($0.id) } }
            deleteError = result.error
            if result.error != nil { listVersion += 1 }
        }
    }

    private func removeFromLibrary(_ toRemove: [Workout]) {
        Task {
            let result = await ListDeletion.run(toRemove) {
                try await APIClient.shared.removeFromWorkoutLibrary(workoutId: $0.id)
            }
            editLibrary { $0.professional.removeAll { result.deleted.contains($0.id) } }
            removeError = result.error
            if result.error != nil { listVersion += 1 }
        }
    }

    private func load() async {
        library.begin()
        do {
            library.finish(.success(try await fetchLibrary()), isEmpty: \.isEmpty)
        } catch {
            library.finish(.failure(error), isEmpty: \.isEmpty)
        }
    }
}
