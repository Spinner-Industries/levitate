import SwiftUI
import XCTest
@testable import Levitate

/// The empty states' buttons switch tabs and leave a one-shot request for the
/// tab they open.
@MainActor
final class AppNavigationTests: XCTestCase {
    func testStartsOnHomeWithNothingPending() {
        let navigation = AppNavigation()
        XCTAssertEqual(navigation.selectedTab, .home)
        XCTAssertNil(navigation.libraryTab)
        XCTAssertNil(navigation.trainTab)
        XCTAssertFalse(navigation.createWorkout)
        XCTAssertFalse(navigation.showsIntegrations)
    }

    func testTabOrder() {
        XCTAssertEqual(AppNavigation.Tab.allCases, [.home, .train, .progress, .library, .profile])
    }

    func testBrowsePrograms() {
        let navigation = AppNavigation()
        navigation.browseLibrary(.progressions)
        XCTAssertEqual(navigation.selectedTab, .library)
        XCTAssertEqual(navigation.libraryTab, .progressions)
        XCTAssertFalse(navigation.createWorkout)
    }

    func testCreateAWorkout() {
        let navigation = AppNavigation()
        navigation.createWorkoutInTrain()
        XCTAssertEqual(navigation.selectedTab, .train)
        XCTAssertEqual(navigation.trainTab, .workouts)
        XCTAssertTrue(navigation.createWorkout)
    }

    func testFinishASessionOpensTrainWorkoutsWithoutANewWorkout() {
        let navigation = AppNavigation()
        navigation.showTrainWorkouts()
        XCTAssertEqual(navigation.selectedTab, .train)
        XCTAssertFalse(navigation.createWorkout)
        XCTAssertEqual(navigation.takeTrainTab(), .workouts)
        XCTAssertNil(navigation.trainTab, "the request stayed after Train took it")
        XCTAssertNil(navigation.takeTrainTab())
    }

    func testConnectAServiceOpensProfileIntegrations() {
        let navigation = AppNavigation()
        navigation.openIntegrations()
        XCTAssertEqual(navigation.selectedTab, .profile)
        XCTAssertTrue(navigation.takeIntegrations())
        XCTAssertFalse(navigation.showsIntegrations, "the request stayed after Profile took it")
        XCTAssertFalse(navigation.takeIntegrations())
    }

    // With no extension tabs, Library is a tab and Profile gets no request.
    func testBrowseLibraryLeavesProfileAloneWithoutExtensionTabs() {
        let navigation = AppNavigation()
        XCTAssertTrue(navigation.libraryIsTab)
        navigation.browseLibrary(.workouts)
        XCTAssertEqual(navigation.selectedTab, .library)
        XCTAssertFalse(navigation.showsLibrary)
    }

    func testBrowseLibraryOpensProfilesLibraryWithAnExtensionTab() {
        let tab = ExtensionTab(id: "test", title: "Test", systemImage: "star") { Text("Test") }
        let navigation = AppNavigation(extensionTabs: [tab])
        XCTAssertFalse(navigation.libraryIsTab)
        navigation.browseLibrary(.workouts)
        XCTAssertEqual(navigation.selectedTab, .profile)
        XCTAssertEqual(navigation.libraryTab, .workouts)
        XCTAssertTrue(navigation.takeLibrary())
        XCTAssertFalse(navigation.showsLibrary, "the request stayed after Profile took it")
        XCTAssertFalse(navigation.takeLibrary())
        XCTAssertEqual(navigation.libraryTab, .workouts, "Library takes its own sub-tab request")
    }

    func testTrainHoldsTheSchedule() {
        XCTAssertEqual(TrainView.Tab.allCases, [.workouts, .progressions, .upcoming, .history, .exercises, .movements])
    }

    // SubTabBar names each sub-tab by its raw value.
    func testLibrarySubTabs() {
        XCTAssertEqual(MarketplaceView.Tab.allCases.map(\.rawValue), ["Workouts", "Progressions", "Coaches"])
    }
}
