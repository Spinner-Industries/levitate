import XCTest
import SwiftUI
@testable import Levitate

/// Set, personal-record and badge celebrations (#2264).
final class CelebrationTests: XCTestCase {

    func testOnlyTheSetJustLoggedBounces() {
        let latest = UUID()
        XCTAssertTrue(Celebration.bouncesCheck(setID: latest, latestLoggedSetID: latest, reduceMotion: false))
        XCTAssertFalse(Celebration.bouncesCheck(setID: UUID(), latestLoggedSetID: latest, reduceMotion: false))
        XCTAssertFalse(Celebration.bouncesCheck(setID: latest, latestLoggedSetID: nil, reduceMotion: false))
    }

    func testNoBounceUnderReduceMotion() {
        let latest = UUID()
        XCTAssertFalse(Celebration.bouncesCheck(setID: latest, latestLoggedSetID: latest, reduceMotion: true))
    }

    func testBadgeTilesStaggerInOrder() {
        let delays = (0..<3).map { Celebration.badgeRevealDelay(index: $0, reduceMotion: false) }
        XCTAssertEqual(delays, [0, Celebration.badgeStagger, 2 * Celebration.badgeStagger])
    }

    func testBadgeTilesShowAtOnceUnderReduceMotion() {
        for index in 0..<3 {
            XCTAssertNil(Celebration.badgeRevealDelay(index: index, reduceMotion: true))
        }
    }

    func testBannerSpringsInExceptUnderReduceMotion() {
        XCTAssertNotNil(Celebration.bannerAnimation(reduceMotion: false))
        XCTAssertNil(Celebration.bannerAnimation(reduceMotion: true))
    }
}
