import XCTest

/// Starting and joining a workout together, against
/// `TogetherUITestStub`: signed in as Bea Basic (Plus), friends with Pat Pro.
/// Pat hosts a lobby with the code PAT2GX; a lobby Bea hosts gets BEA4UP, and
/// a friend she invites joins at the next read, as staging's training-partner
/// bot does.
final class TogetherUITests: XCTestCase {
    var app: XCUIApplication!

    private let patID = "00000000-0000-0000-0000-000000000003"
    private let beaID = "00000000-0000-0000-0000-000000000002"

    override func setUpWithError() throws {
        continueAfterFailure = false
        app = XCUIApplication()
        app.launchEnvironment["UIAnimationDurationScale"] = "0"
        app.launchArguments = ["--ui-testing", "--ui-testing-social", "--ui-testing-social-user=basic", "--ui-testing-together"]
        app.launch()
    }

    override func tearDownWithError() throws {
        app = nil
    }

    private func element(_ identifier: String) -> XCUIElement {
        app.descendants(matching: .any)[identifier]
    }

    func testHostLobbyShowsTheCodeAndAJoinedPartner() throws {
        let train = app.tabBars.buttons["Train"]
        XCTAssertTrue(train.waitForExistence(timeout: 15))
        train.tap()
        let workout = app.staticTexts["Bea's Leg Day"]
        XCTAssertTrue(workout.waitForExistence(timeout: 15))
        workout.tap()

        let start = app.buttons["Start Workout"]
        XCTAssertTrue(start.waitForExistence(timeout: 15))
        start.tap()
        let together = app.buttons["Work Out Together"]
        XCTAssertTrue(together.waitForExistence(timeout: 5), "Work Out Together is offered")
        together.tap()

        let code = element("togetherCode")
        XCTAssertTrue(code.waitForExistence(timeout: 5), "the host's lobby shows the code")
        XCTAssertEqual(code.label, "BEA4UP")
        XCTAssertTrue(element("togetherQR").exists, "and its QR")
        XCTAssertTrue(element("togetherParticipant-joined-\(beaID)").exists, "the host is in the lobby")
        XCTAssertTrue(element("togetherStart").exists)

        element("togetherInviteFriends").tap()
        let pat = element("togetherFriend-\(patID)")
        XCTAssertTrue(pat.waitForExistence(timeout: 5), "Pat is a mutual follow")
        pat.tap()
        // A toolbar button can surface twice under the same identifier, so
        // `element` finds more than one; tap the first button.
        app.buttons["togetherSendInvites"].firstMatch.tapWhenHittable()

        XCTAssertTrue(element("togetherParticipant-joined-\(patID)").waitForExistence(timeout: 10),
                      "the invited partner appears in the lobby")
    }

    /// App Leads on the shared clock: logging the set the partner
    /// also logs starts the stub's rest, and the countdown runs to the stub's
    /// end (90 s from when everyone had logged).
    func testARestStartsWhenEveryoneHasLoggedAndEndsWhenTheStubSays() throws {
        let train = app.tabBars.buttons["Train"]
        XCTAssertTrue(train.waitForExistence(timeout: 5))
        train.tap()
        let workout = app.staticTexts["Bea's Leg Day"]
        XCTAssertTrue(workout.waitForExistence(timeout: 5))
        workout.tap()
        let start = app.buttons["Start Workout"]
        XCTAssertTrue(start.waitForExistence(timeout: 5))
        start.tap()
        app.buttons["Work Out Together"].tap()

        let invite = element("togetherInviteFriends")
        XCTAssertTrue(invite.waitForExistence(timeout: 5))
        invite.tap()
        let pat = element("togetherFriend-\(patID)")
        XCTAssertTrue(pat.waitForExistence(timeout: 5))
        pat.tap()
        app.buttons["togetherSendInvites"].firstMatch.tapWhenHittable()
        XCTAssertTrue(element("togetherParticipant-joined-\(patID)").waitForExistence(timeout: 10))
        element("togetherStart").tap()

        XCTAssertTrue(element("togetherHeader").waitForExistence(timeout: 10), "App Leads follows the session")
        XCTAssertTrue(element("togetherStartRestNow").exists, "the host has the controls")
        let logSet = app.buttons["Log Set"]
        XCTAssertTrue(logSet.waitForExistence(timeout: 5))
        let tapped = Date()
        logSet.tap()

        XCTAssertTrue(element("restOverlay").waitForExistence(timeout: 10), "the rest starts once Pat has logged too")
        let remaining = element("restSecondsRemaining")
        XCTAssertTrue(remaining.waitForExistence(timeout: 5))
        let label = remaining.label
        // The stub starts the rest after the tap, so it ends no sooner than 90 s
        // from it; a slow runner can spend several of those reaching the overlay.
        let waited = Int(Date().timeIntervalSince(tapped).rounded(.up))
        let parts = label.split(separator: ":").compactMap { Int($0) }
        XCTAssertEqual(parts.count, 2, "a m:ss countdown, got \(label)")
        let seconds = parts[0] * 60 + parts[1]
        XCTAssertTrue((max(0, 90 - waited - 1)...90).contains(seconds),
                      "the countdown runs to the stub's end: \(label) after \(waited) s")
    }

    /// Once the group's last step is done, the header offers the large Finish
    /// button under its own wording.
    func testTheGroupFinishingShowsTheLargeFinishButton() throws {
        let train = app.tabBars.buttons["Train"]
        XCTAssertTrue(train.waitForExistence(timeout: 5))
        train.tap()
        let workout = app.staticTexts["Bea's Leg Day"]
        XCTAssertTrue(workout.waitForExistence(timeout: 5))
        workout.tap()
        let start = app.buttons["Start Workout"]
        XCTAssertTrue(start.waitForExistence(timeout: 5))
        start.tap()
        app.buttons["Work Out Together"].tap()

        let invite = element("togetherInviteFriends")
        XCTAssertTrue(invite.waitForExistence(timeout: 5))
        invite.tap()
        let pat = element("togetherFriend-\(patID)")
        XCTAssertTrue(pat.waitForExistence(timeout: 5))
        pat.tap()
        app.buttons["togetherSendInvites"].firstMatch.tapWhenHittable()
        XCTAssertTrue(element("togetherParticipant-joined-\(patID)").waitForExistence(timeout: 10))
        element("togetherStart").tap()
        XCTAssertTrue(element("togetherHeader").waitForExistence(timeout: 10), "App Leads follows the session")

        // The host skips the group through the workout's sets; the control goes
        // with the last one.
        let finished = element("togetherFinished")
        let skip = app.buttons["togetherSkip"]
        for _ in 0..<6 where !finished.exists {
            if skip.exists { skip.tap() }
            _ = finished.waitForExistence(timeout: 2)
        }
        XCTAssertTrue(finished.exists, "the group never finished")
        XCTAssertEqual(finished.label, "The group has finished. Tap Finish to save your workout.")

        let finish = app.buttons["finishWorkoutButton"]
        XCTAssertEqual(finish.label, "Finish")
        finish.tapWhenHittable()
        XCTAssertTrue(app.buttons["saveAndFinish"].waitForExistence(timeout: 5))
    }

    /// Tapping a partner's set line fist-bumps it: the tap is
    /// at the row's centre, as an accessibility tap is, which a plain button
    /// whose label is mostly a Spacer used to drop.
    func testTappingAPartnersSetFistBumpsIt() throws {
        app.terminate()
        app.launchArguments.append("--ui-testing-together-partner-first")
        app.launch()

        let train = app.tabBars.buttons["Train"]
        XCTAssertTrue(train.waitForExistence(timeout: 5))
        train.tap()
        let workout = app.staticTexts["Bea's Leg Day"]
        XCTAssertTrue(workout.waitForExistence(timeout: 5))
        workout.tap()
        let start = app.buttons["Start Workout"]
        XCTAssertTrue(start.waitForExistence(timeout: 5))
        start.tap()
        app.buttons["Work Out Together"].tap()

        let invite = element("togetherInviteFriends")
        XCTAssertTrue(invite.waitForExistence(timeout: 5))
        invite.tap()
        let pat = element("togetherFriend-\(patID)")
        XCTAssertTrue(pat.waitForExistence(timeout: 5))
        pat.tap()
        app.buttons["togetherSendInvites"].firstMatch.tapWhenHittable()
        XCTAssertTrue(element("togetherParticipant-joined-\(patID)").waitForExistence(timeout: 10))
        element("togetherStart").tap()

        let line = app.descendants(matching: .any)
            .matching(NSPredicate(format: "identifier BEGINSWITH 'togetherPartnerSet-'")).firstMatch
        XCTAssertTrue(line.waitForExistence(timeout: 30), "Pat's set shows before the user logs")
        XCTAssertTrue(line.label.hasPrefix("Pat · "), "got \(line.label)")
        XCTAssertFalse(line.label.hasSuffix(", fist-bumped"))
        line.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5)).tap()

        let bumped = NSPredicate(format: "label ENDSWITH %@", ", fist-bumped")
        expectation(for: bumped, evaluatedWith: line)
        waitForExpectations(timeout: 10)
    }

    func testJoinByCodeReachesTheLobby() throws {
        let join = element("togetherJoinWorkout")
        XCTAssertTrue(join.waitForExistence(timeout: 5), "Home offers Join a Workout")
        join.tap()

        let field = app.textFields["togetherCodeField"]
        XCTAssertTrue(field.waitForExistence(timeout: 5))
        XCTAssertFalse(app.buttons["togetherJoinButton"].isEnabled, "no code, no Join")
        field.tap()
        field.typeText("pat2gx")
        app.buttons["togetherJoinButton"].tap()

        let code = element("togetherCode")
        XCTAssertTrue(code.waitForExistence(timeout: 5), "joining opens the lobby")
        XCTAssertEqual(code.label, "PAT2GX")
        XCTAssertTrue(element("togetherWaiting").exists, "a joiner waits for the host")
        XCTAssertTrue(element("togetherParticipant-joined-\(patID)").exists, "the host is there")
        XCTAssertTrue(element("togetherParticipant-joined-\(beaID)").exists, "and so is Bea")
        XCTAssertFalse(element("togetherStart").exists, "only the host starts")
    }

    /// Hosting and joining are for everyone.
    func testEveryoneCanJoinAndHost() throws {
        XCTAssertTrue(element("togetherJoinWorkout").waitForExistence(timeout: 5), "everyone sees Join a Workout")
        let train = app.tabBars.buttons["Train"]
        train.tap()
        let workout = app.staticTexts["Bea's Leg Day"]
        XCTAssertTrue(workout.waitForExistence(timeout: 5))
        workout.tap()
        let start = app.buttons["Start Workout"]
        XCTAssertTrue(start.waitForExistence(timeout: 5))
        start.tap()
        // The dialog's cancel isn't always a "Cancel" button; a choice always shows.
        XCTAssertTrue(app.buttons["Combine with Other Workout"].waitForExistence(timeout: 5), "the start choices opened")
        XCTAssertTrue(app.buttons["Work Out Together"].exists, "everyone can host")
    }

    func testABadCodeSaysSo() throws {
        let join = element("togetherJoinWorkout")
        XCTAssertTrue(join.waitForExistence(timeout: 5))
        join.tap()
        let field = app.textFields["togetherCodeField"]
        XCTAssertTrue(field.waitForExistence(timeout: 5))
        field.tap()
        field.typeText("ZZZZZZ")
        app.buttons["togetherJoinButton"].tap()

        XCTAssertTrue(element("togetherFailure").waitForExistence(timeout: 5), "an unknown code says so")
    }
}
