import Foundation
import Observation

/// Moves between tabs from inside one: an empty state sending the user to the
/// Library or to a new workout in Train. The destination tab picks up
/// its request once, then clears it.
@Observable
final class AppNavigation {
    /// The tab bar, in display order.
    enum Tab: Hashable, CaseIterable {
        case home, train, progress, library, profile
    }

    var selectedTab: Tab = .home
    var libraryTab: MarketplaceView.Tab?
    var trainTab: TrainView.Tab?
    var createWorkout = false
    /// Set to open Progress on a segment (the Home Friends card picks Friends).
    var progressSegment: ProgressOverviewView.Segment?
    /// Set to open Profile on Integrations (the getting started card's
    /// Connect a service).
    var showsIntegrations = false

    func browseLibrary(_ tab: MarketplaceView.Tab) {
        libraryTab = tab
        selectedTab = .library
    }

    func showFriendsFeed() {
        progressSegment = .friends
        selectedTab = .progress
    }

    func createWorkoutInTrain() {
        trainTab = .workouts
        createWorkout = true
        selectedTab = .train
    }

    /// Train on its Workouts list, to start a session from.
    func showTrainWorkouts() {
        trainTab = .workouts
        selectedTab = .train
    }

    func openIntegrations() {
        showsIntegrations = true
        selectedTab = .profile
    }

    /// Train's sub-tab request, cleared as it is taken.
    func takeTrainTab() -> TrainView.Tab? {
        defer { trainTab = nil }
        return trainTab
    }

    /// Whether Profile was asked to open Integrations, cleared as it is taken.
    func takeIntegrations() -> Bool {
        defer { showsIntegrations = false }
        return showsIntegrations
    }
}
