import SwiftUI

/// The user's own training: their workouts and progressions, the schedule's
/// Upcoming and History (once the Schedule tab), and the exercises and
/// movements they've made. Workouts friends sent show above it all.
struct TrainView: View {
    enum Tab: String, CaseIterable {
        case workouts     = "Workouts"
        case progressions = "Progressions"
        case upcoming     = "Upcoming"
        case history      = "History"
        case exercises    = "Exercises"
        case movements    = "Movements"
    }

    @State private var selectedTab: Tab = .workouts
    @Environment(AppNavigation.self) private var navigation: AppNavigation?
    @StateObject private var inbox = ShareInboxModel()
    /// A workout just accepted from the inbox, opened over the list.
    @State private var acceptedWorkout: Workout?
    /// Bumped to reload the Workouts list, which an accepted share adds to.
    @State private var libraryVersion = 0

    var body: some View {
        // A stack, not a Group: a modifier on a Group belongs to the case shown,
        // so each change of sub-tab would build a new bar, scrolled to its start.
        VStack(spacing: 0) {
            switch selectedTab {
            case .movements:
                MyMovementsView()
            case .exercises:
                MyExercisesView()
            case .workouts:
                workouts.id(libraryVersion)
            case .progressions:
                MyProgressionsView()
            case .upcoming:
                CalendarView()
            case .history:
                WorkoutHistoryView()
            }
        }
        // An inset, not a stack above the list: the large title collapses only
        // for a list that reaches the navigation bar.
        .safeAreaInset(edge: .top, spacing: 0) {
            VStack(spacing: 0) {
                ShareInboxBanner(model: inbox) { workout in
                    selectedTab = .workouts
                    libraryVersion += 1
                    acceptedWorkout = workout
                }

                SubTabBar(selection: $selectedTab)
            }
            .pinnedBarBackground()
        }
        .navigationDestination(item: $acceptedWorkout) { workout in
            WorkoutDetailView(
                workout: workout,
                onUpdated: { _ in libraryVersion += 1 },
                onDeleted: { _ in libraryVersion += 1 },
                onArchived: { _ in libraryVersion += 1 }
            )
        }
        .task { await inbox.load() }
        .onChange(of: selectedTab) { _, tab in
            if tab == .history { TrainAddWorkoutTip.used() }
        }
        .onChange(of: navigation?.trainTab, initial: true) { _, _ in
            guard let tab = navigation?.takeTrainTab() else { return }
            selectedTab = tab
            // Sent here by a pushed share: show the one just sent.
            Task { await inbox.load() }
        }
    }

    /// UI tests on the social stub read the workouts the share stub keeps, so
    /// an accepted share shows up in the list; on the onboarding stub, the
    /// workouts created there.
    @ViewBuilder private var workouts: some View {
        if SocialUITestStub.isEnabled {
            MyWorkoutsView(fetchLibrary: { await WorkoutShareUITestStub.shared.library() })
        } else if OnboardingUITestStub.isEnabled {
            MyWorkoutsView(fetchLibrary: { OnboardingUITestStub.shared.library() })
        } else {
            MyWorkoutsView()
        }
    }
}
