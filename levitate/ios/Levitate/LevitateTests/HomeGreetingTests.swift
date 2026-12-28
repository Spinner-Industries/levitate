import XCTest
@testable import Levitate

/// Home greets by the hour it is drawn at.
@MainActor
final class HomeGreetingTests: XCTestCase {
    func testGreetingFollowsTheHour() {
        let expected = [
            0: "Good morning", 11: "Good morning",
            12: "Good afternoon", 16: "Good afternoon",
            17: "Good evening", 23: "Good evening",
        ]
        for (hour, greeting) in expected {
            XCTAssertEqual(HomeView.greeting(hour: hour), greeting, "hour \(hour)")
        }
    }
}
