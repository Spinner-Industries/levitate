import SwiftUI

struct MarketplaceView: View {
    @EnvironmentObject var userSession: UserSession

    enum Tab: String, CaseIterable {
        case workouts     = "Workouts"
        case progressions = "Progressions"
        case coaches      = "Coaches"
    }

    @State private var selectedTab: Tab = .workouts
    @Environment(AppNavigation.self) private var navigation: AppNavigation?
    /// This visit's tip, decided as Library appears; nil when it may not show.
    @State private var progressionsTip: LibraryProgressionsTip?

    var body: some View {
        // A stack, not a Group: a modifier on a Group belongs to the case shown,
        // so each change of sub-tab would build a new bar, scrolled to its start.
        VStack(spacing: 0) {
            switch selectedTab {
            case .workouts:
                workouts
            case .progressions:
                progressions
            case .coaches:
                MarketplaceCoachesView()
            }
        }
        // An inset, not a stack above the list: the large title collapses only
        // for a list that reaches the navigation bar.
        .safeAreaInset(edge: .top, spacing: 0) {
            SubTabBar(selection: $selectedTab, tip: progressionsTip, tipTab: .progressions)
                .pinnedBarBackground()
        }
        .onAppear {
            let opensElsewhere = navigation?.libraryTab != nil
            progressionsTip = ScreenTips.mayShow(tourOnScreen: false) && !opensElsewhere ? LibraryProgressionsTip() : nil
        }
        .onDisappear { progressionsTip = nil }
        .onChange(of: selectedTab) { _, tab in
            if tab == .progressions {
                LibraryProgressionsTip.used()
                progressionsTip = nil
            }
        }
        .onChange(of: navigation?.libraryTab, initial: true) { _, tab in
            guard let tab else { return }
            selectedTab = tab
            navigation?.libraryTab = nil
        }
    }

    /// Fixture sports and a workout under --ui-testing-library.
    @ViewBuilder private var workouts: some View {
        if ProcessInfo.processInfo.arguments.contains("--ui-testing-library") {
            MarketplaceWorkoutsView(fetchSports: { Sport.uiTestFixtures }, fetchWorkouts: { _ in [.uiTestFixture] })
        } else {
            MarketplaceWorkoutsView()
        }
    }

    /// A fixture progression under --ui-testing-library.
    @ViewBuilder private var progressions: some View {
        if ProcessInfo.processInfo.arguments.contains("--ui-testing-library") {
            MarketplaceProgressionsView(fetchProgressions: { _ in [.uiTestFixture] })
        } else {
            MarketplaceProgressionsView()
        }
    }
}
