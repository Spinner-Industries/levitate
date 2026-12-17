import XCTest
@testable import Levitate

/// Profile → Integrations: what each provider's row says and offers.
final class IntegrationTests: XCTestCase {
    private func provider(
        available: Bool = true, connected: Bool = false, status: String? = nil,
        account: String? = nil, lastSync: String? = nil, lastError: String? = nil
    ) -> Integration {
        Integration(provider: "strava", name: "Strava", available: available, connected: connected, status: status,
                    accountName: account, lastSyncAt: lastSync, lastError: lastError)
    }

    func testDecodesTheAPIsList() throws {
        let json = """
        [{"provider":"strava","name":"Strava","available":true,"connected":true,"status":"needs_reconnect",
          "account_name":"Weekend Rider","last_sync_at":"2026-12-17T08:05:00Z","last_error":"Connect again."},
         {"provider":"google_calendar","name":"Google Calendar","available":false,"connected":false,"status":null,
          "account_name":null,"last_sync_at":null,"last_error":null}]
        """
        let list = try JSONDecoder().decode([Integration].self, from: Data(json.utf8))
        XCTAssertEqual(list.map(\.id), ["strava", "google_calendar"])
        XCTAssertEqual(list[0].accountName, "Weekend Rider")
        XCTAssertNotNil(list[0].lastSyncDate)
        XCTAssertNil(list[1].status)
    }

    func testNotAvailableHere() {
        let card = IntegrationCard(provider(available: false))
        XCTAssertEqual(card.state, "Not available here")
        XCTAssertEqual(card.connect, .hidden)
        XCTAssertFalse(card.canDisconnect)
    }

    func testAvailableButNotConnectedOffersConnectOnlyWithAConnectURL() {
        XCTAssertEqual(IntegrationCard(provider()).state, "Not connected")
        XCTAssertEqual(IntegrationCard(provider()).connect, .disabled)
        let flow = IntegrationConnectFlow(connectPath: "/integrations/strava/connect", callbackPath: "/integrations/strava/callback")
        XCTAssertEqual(IntegrationCard(provider(), connectFlow: flow).connect, .enabled(flow))
    }

    func testConnectedNamesTheAccount() {
        let card = IntegrationCard(provider(connected: true, status: "connected", account: "Weekend Rider"))
        XCTAssertEqual(card.state, "Connected as Weekend Rider")
        XCTAssertEqual(card.connect, .hidden)
        XCTAssertTrue(card.canDisconnect)
        XCTAssertEqual(IntegrationCard(provider(connected: true, status: "connected")).state, "Connected")
    }

    func testNeedsReconnectingSaysWhy() {
        let card = IntegrationCard(provider(connected: true, status: "needs_reconnect", lastError: "Strava refused the token."))
        XCTAssertEqual(card.state, "Needs reconnecting")
        XCTAssertEqual(card.reason, "Strava refused the token.")
        XCTAssertEqual(card.connect, .disabled)
        XCTAssertTrue(card.canDisconnect)
    }

    func testOnlyGoogleCalendarConnectsSoFar() {
        XCTAssertNil(IntegrationConnectFlow.flow(for: "strava"))
        let google = IntegrationConnectFlow.flow(for: "google_calendar")
        XCTAssertEqual(google, .googleCalendar)
        XCTAssertEqual(google?.connectPath, "/integrations/google-calendar/connect")
        XCTAssertEqual(google?.callbackScheme, "levitate")
        let available = Integration(provider: "google_calendar", name: "Google Calendar", available: true, connected: false,
                                    status: nil, accountName: nil, lastSyncAt: nil, lastError: nil)
        XCTAssertEqual(IntegrationCard(available, connectFlow: google).connect, .enabled(.googleCalendar))
    }

    func testTheSessionsAnswerFinishesTheConnect() throws {
        let flow = IntegrationConnectFlow.googleCalendar
        let answer = try XCTUnwrap(URL(string: "levitate://integrations/google-calendar/callback?code=4/0abc+d&state=s.sig&scope=email"))
        XCTAssertEqual(flow.callbackRequestPath(for: answer), "/integrations/google-calendar/callback?code=4/0abc%2Bd&state=s.sig")
        let declined = try XCTUnwrap(URL(string: "levitate://integrations/google-calendar/callback?state=s.sig&error=access_denied"))
        XCTAssertEqual(flow.callbackRequestPath(for: declined), "/integrations/google-calendar/callback?state=s.sig&error=access_denied")
        XCTAssertNil(flow.callbackRequestPath(for: try XCTUnwrap(URL(string: "levitate://integrations/google-calendar/callback?code=x"))),
                     "no state, nothing the API would accept")
        XCTAssertNil(flow.callbackRequestPath(for: try XCTUnwrap(URL(string: "https://example.com/callback?code=x&state=s"))))
    }

    func testGoogleCalendarsCardExplainsBothWays() {
        func google(available: Bool = true, connected: Bool = false) -> Integration {
            Integration(provider: "google_calendar", name: "Google Calendar", available: available, connected: connected,
                        status: connected ? "connected" : nil, accountName: connected ? "athlete@example.com" : nil,
                        lastSyncAt: nil, lastError: nil)
        }
        let notConnected = IntegrationCopy.notes(for: google())
        XCTAssertEqual(notConnected.count, 1)
        XCTAssertTrue(notConnected[0].contains("deleting the event unschedules it"))
        XCTAssertTrue(notConnected[0].contains("put back"))
        let connected = IntegrationCopy.notes(for: google(connected: true))
        XCTAssertTrue(connected[0].contains("calendar named Levitate"))
        XCTAssertEqual(IntegrationCard(google(connected: true)).state, "Connected as athlete@example.com")
        XCTAssertEqual(IntegrationCopy.notes(for: google(available: false)), [])
        XCTAssertEqual(IntegrationCopy.notes(for: provider()), [])
        XCTAssertTrue(IntegrationCopy.asksToDeleteCalendar("google_calendar"))
        XCTAssertFalse(IntegrationCopy.asksToDeleteCalendar("strava"))
    }
}
