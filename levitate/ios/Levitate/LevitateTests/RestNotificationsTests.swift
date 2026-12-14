import XCTest
import UserNotifications
@testable import Levitate

/// The rest-over notification (#2350): one request for the rest's end,
/// cancelled on skip, and nothing at all with the preference off.
@MainActor
final class RestNotificationsTests: XCTestCase {

    private final class FakeCenter: RestNotificationCenter {
        var status: UNAuthorizationStatus = .authorized
        var grants = true
        var authorizationRequests = 0
        var pending: [UNNotificationRequest] = []
        var removed: [String] = []

        func authorizationStatus() async -> UNAuthorizationStatus { status }
        func requestAuthorization(options: UNAuthorizationOptions) async throws -> Bool {
            authorizationRequests += 1
            status = grants ? .authorized : .denied
            return grants
        }
        func add(_ request: UNNotificationRequest) async throws {
            pending.removeAll { $0.identifier == request.identifier }
            pending.append(request)
        }
        func removePendingNotificationRequests(withIdentifiers identifiers: [String]) {
            removed += identifiers
            pending.removeAll { identifiers.contains($0.identifier) }
        }
        func removeDeliveredNotifications(withIdentifiers identifiers: [String]) {}
    }

    private let now = Date(timeIntervalSince1970: 1_000_000)
    private let center = FakeCenter()

    private func makeNotifications() -> RestNotifications {
        RestNotifications(center: center, now: { [now] in now }, arguments: [])
    }

    private func interval(_ request: UNNotificationRequest?) -> TimeInterval? {
        (request?.trigger as? UNTimeIntervalNotificationTrigger)?.timeInterval
    }

    func testARestSchedulesOneRequestForItsEnd() async {
        let notifications = makeNotifications()
        await notifications.schedule(endDate: now.addingTimeInterval(90), enabled: true)

        XCTAssertEqual(center.pending.count, 1)
        XCTAssertEqual(center.pending.first?.identifier, RestNotifications.identifier)
        XCTAssertEqual(interval(center.pending.first), 90)
    }

    func testAnAdjustmentReplacesTheRequest() async {
        let notifications = makeNotifications()
        await notifications.schedule(endDate: now.addingTimeInterval(90), enabled: true)
        await notifications.schedule(endDate: now.addingTimeInterval(105), enabled: true)

        XCTAssertEqual(center.pending.count, 1)
        XCTAssertEqual(interval(center.pending.first), 105)
    }

    func testSkipCancelsTheRequest() async {
        let notifications = makeNotifications()
        await notifications.schedule(endDate: now.addingTimeInterval(90), enabled: true)
        notifications.cancel()

        XCTAssertTrue(center.pending.isEmpty)
        XCTAssertTrue(center.removed.contains(RestNotifications.identifier))
    }

    func testPreferenceOffSchedulesNothing() async {
        let notifications = makeNotifications()
        await notifications.schedule(endDate: now.addingTimeInterval(90), enabled: false)

        XCTAssertTrue(center.pending.isEmpty)
        XCTAssertFalse(notifications.isExplainingPermission)
    }

    func testFirstRestExplainsThenAsksAndSchedules() async {
        center.status = .notDetermined
        let notifications = makeNotifications()
        await notifications.schedule(endDate: now.addingTimeInterval(60), enabled: true)

        XCTAssertTrue(notifications.isExplainingPermission)
        XCTAssertEqual(center.authorizationRequests, 0, "the reason comes before the system prompt")
        XCTAssertTrue(center.pending.isEmpty)

        await notifications.respondToReason(allow: true)

        XCTAssertFalse(notifications.isExplainingPermission)
        XCTAssertEqual(center.authorizationRequests, 1)
        XCTAssertEqual(interval(center.pending.first), 60)
    }

    func testRefusalIsNeverAskedAgainThisSession() async {
        center.status = .notDetermined
        center.grants = false
        let notifications = makeNotifications()
        await notifications.schedule(endDate: now.addingTimeInterval(60), enabled: true)
        await notifications.respondToReason(allow: true)
        center.status = .notDetermined
        await notifications.schedule(endDate: now.addingTimeInterval(60), enabled: true)

        XCTAssertEqual(center.authorizationRequests, 1)
        XCTAssertFalse(notifications.isExplainingPermission)
        XCTAssertTrue(center.pending.isEmpty)
    }

    func testNotNowIsNeverAskedAgainThisSession() async {
        center.status = .notDetermined
        let notifications = makeNotifications()
        await notifications.schedule(endDate: now.addingTimeInterval(60), enabled: true)
        await notifications.respondToReason(allow: false)
        await notifications.schedule(endDate: now.addingTimeInterval(60), enabled: true)

        XCTAssertEqual(center.authorizationRequests, 0)
        XCTAssertFalse(notifications.isExplainingPermission)
        XCTAssertTrue(center.pending.isEmpty)
    }

    func testDeniedInSettingsSchedulesNothing() async {
        center.status = .denied
        let notifications = makeNotifications()
        await notifications.schedule(endDate: now.addingTimeInterval(60), enabled: true)

        XCTAssertTrue(center.pending.isEmpty)
        XCTAssertFalse(notifications.isExplainingPermission)
    }

    /// A rest skipped while the reason is on screen is not scheduled after it.
    func testSkipDuringTheReasonSchedulesNothing() async {
        center.status = .notDetermined
        let notifications = makeNotifications()
        await notifications.schedule(endDate: now.addingTimeInterval(60), enabled: true)
        notifications.cancel()
        await notifications.respondToReason(allow: true)

        XCTAssertTrue(center.pending.isEmpty)
    }

    func testUITestsScheduleNothing() async {
        let notifications = RestNotifications(center: center, now: { [now] in now }, arguments: ["--ui-testing-you-lead"])
        await notifications.schedule(endDate: now.addingTimeInterval(60), enabled: true)
        XCTAssertTrue(center.pending.isEmpty)
    }

    /// #2690: a You Lead list under a section's App Leads run shares this
    /// object with the run. Presenting the reason too would take the run's
    /// cover down, so only the screen on top shows it.
    func testOnlyTheScreenOnTopShowsTheReason() async {
        center.status = .notDetermined
        let notifications = makeNotifications()
        await notifications.schedule(endDate: now.addingTimeInterval(60), enabled: true)

        XCTAssertFalse(notifications.reasonIsPresented(here: false).wrappedValue)
        XCTAssertTrue(notifications.reasonIsPresented(here: true).wrappedValue)
        XCTAssertTrue(notifications.isExplainingPermission, "reading it elsewhere leaves the reason up")

        notifications.reasonIsPresented(here: true).wrappedValue = false
        XCTAssertFalse(notifications.isExplainingPermission)
    }

    func testHapticsTickOnTheLastThreeSecondsOfARest() {
        XCTAssertEqual([5, 4, 3, 2, 1, 0].map { RestHaptics.ticks(remaining: $0, isResting: true) },
                       [false, false, true, true, true, false])
        XCTAssertFalse(RestHaptics.ticks(remaining: 2, isResting: false))
    }
}
