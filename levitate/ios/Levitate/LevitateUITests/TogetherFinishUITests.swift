import XCTest

/// Finishing a workout together (ADR 063, #2678). The finish screen under
/// `--ui-testing-finish-share` with `--ui-testing-together` was saved from a
/// session Bea Basic trained with Pat Pro: `TogetherUITestStub` answers its
/// group summary, and the post it shares names Pat.
final class TogetherFinishUITests: XCTestCase {
    var app: XCUIApplication!

    private let beaID = "00000000-0000-0000-0000-000000000002"
    private let patID = "00000000-0000-0000-0000-000000000003"

    override func setUpWithError() throws {
        continueAfterFailure = false
        app = XCUIApplication()
        app.launchEnvironment["UIAnimationDurationScale"] = "0"
        app.launchArguments = ["--ui-testing", "--ui-testing-social", "--ui-testing-social-user=basic",
                               "--ui-testing-finish-share", "--ui-testing-together"]
        app.launch()
    }

    override func tearDownWithError() throws {
        app = nil
    }

    private func element(_ identifier: String) -> XCUIElement {
        app.descendants(matching: .any)[identifier]
    }

    func testTheFinishScreenShowsTheGroupSummary() throws {
        XCTAssertTrue(element("groupSummary").waitForExistence(timeout: 5), "the group summary shows")
        let bea = element("groupSummary-\(beaID)")
        XCTAssertTrue(bea.exists)
        XCTAssertTrue(bea.label.contains("You"), "the user is listed: \(bea.label)")
        XCTAssertTrue(bea.label.contains("12 sets"), bea.label)
        let pat = element("groupSummary-\(patID)")
        XCTAssertTrue(pat.exists)
        XCTAssertTrue(pat.label.contains("Pat Pro"), pat.label)
        XCTAssertTrue(pat.label.contains("14 sets"), pat.label)
        XCTAssertTrue(pat.label.contains("1 record"), pat.label)
    }

    func testTheSharedPostReadsWithThePartner() throws {
        let toggle = app.switches["shareToFollowersToggle"]
        XCTAssertTrue(toggle.waitForExistence(timeout: 5))
        let inner = toggle.switches.firstMatch
        if inner.exists {
            inner.tap()
        } else {
            toggle.coordinate(withNormalizedOffset: CGVector(dx: 0.95, dy: 0.5)).tap()
        }
        app.buttons["Done"].tap()
        XCTAssertTrue(app.navigationBars["Friends"].waitForExistence(timeout: 5))

        let with = app.descendants(matching: .any).matching(
            NSPredicate(format: "identifier BEGINSWITH 'postTrainedWith-' AND label CONTAINS '@persona_pro'")).firstMatch
        XCTAssertTrue(with.waitForExistence(timeout: 5), "the post reads with Pat's handle")
    }
}
