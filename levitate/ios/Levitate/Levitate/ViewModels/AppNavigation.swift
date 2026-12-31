import Foundation
import Observation

/// Moves between tabs from inside one: an empty state sending the user to the
/// Library or to a new workout in Train. The destination tab picks up
/// its request once, then clears it.
@Observable
final class AppNavigation {
    enum Tab: Hashable, CaseIterable {
        case home, train, progress, library, profile
        /// A fork's tab, by its `ExtensionTab.id`.
        case extensionTab(String)

        /// The tab bar without extension tabs, in display order.
        static let allCases: [Tab] = [.home, .train, .progress, .library, .profile]
    }

    /// A fork's tabs, shown after Train.
    let extensionTabs: [ExtensionTab]
    /// Five tabs fit on an iPhone, so an extension tab takes Library's place in
    /// the bar and Profile opens Library instead.
    var libraryIsTab: Bool { extensionTabs.isEmpty }

    var selectedTab: Tab = .home
    var libraryTab: MarketplaceView.Tab?
    var trainTab: TrainView.Tab?
    var createWorkout = false
    /// Set to open Progress on a segment (the Home Friends card picks Friends).
    var progressSegment: ProgressOverviewView.Segment?
    /// Set to open Profile on Integrations (the getting started card's
    /// Connect a service).
    var showsIntegrations = false
    /// Set to open Profile on Library, when Library is not a tab.
    var showsLibrary = false

    init(extensionTabs: [ExtensionTab] = []) {
        self.extensionTabs = extensionTabs
    }

    func browseLibrary(_ tab: MarketplaceView.Tab) {
        libraryTab = tab
        if libraryIsTab {
            selectedTab = .library
        } else {
            showsLibrary = true
            selectedTab = .profile
        }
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

    /// Whether Profile was asked to open Library, cleared as it is taken.
    func takeLibrary() -> Bool {
        defer { showsLibrary = false }
        return showsLibrary
    }
}
