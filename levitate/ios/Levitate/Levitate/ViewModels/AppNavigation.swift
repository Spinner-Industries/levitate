import Foundation
import Observation

/// Moves between tabs from inside one: an empty state sending the user to the
/// Library or to a new workout in Train (#2363). The destination tab picks up
/// its request once, then clears it.
@Observable
final class AppNavigation {
    /// The tab bar, in display order (#2371).
    enum Tab: Hashable, CaseIterable {
        case home, train, progress, library, profile
    }

    var selectedTab: Tab = .home
    var libraryTab: MarketplaceView.Tab?
    var trainTab: TrainView.Tab?
    var createWorkout = false
    /// Set to open Progress on a segment (the Home Friends card picks Friends).
    var progressSegment: ProgressOverviewView.Segment?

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
}
