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
        let flow = IntegrationConnectFlow(url: URL(string: "https://example.com/connect")!, callbackScheme: "levitate")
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

    func testNoProviderHasAConnectFlowYet() {
        XCTAssertNil(IntegrationConnectFlow.flow(for: "strava"))
        XCTAssertNil(IntegrationConnectFlow.flow(for: "google_calendar"))
    }
}
