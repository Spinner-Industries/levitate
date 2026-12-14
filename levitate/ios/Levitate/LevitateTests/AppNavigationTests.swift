import XCTest
@testable import Levitate

/// The empty states' buttons switch tabs and leave a one-shot request for the
/// tab they open (#2363).
final class AppNavigationTests: XCTestCase {
    func testStartsOnHomeWithNothingPending() {
        let navigation = AppNavigation()
        XCTAssertEqual(navigation.selectedTab, .home)
        XCTAssertNil(navigation.libraryTab)
        XCTAssertNil(navigation.trainTab)
        XCTAssertFalse(navigation.createWorkout)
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

    func testTrainHoldsTheSchedule() {
        XCTAssertEqual(TrainView.Tab.allCases, [.workouts, .progressions, .upcoming, .history, .exercises, .movements])
    }

    // SubTabBar names each sub-tab by its raw value (#2372).
    func testLibrarySubTabs() {
        XCTAssertEqual(MarketplaceView.Tab.allCases.map(\.rawValue), ["Workouts", "Progressions", "Coaches"])
    }
}
