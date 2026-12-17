import XCTest
@testable import Levitate

/// Profile → Integrations: what each provider's row says and offers, and the
/// result a connect flow comes back with.
final class IntegrationTests: XCTestCase {
    private func provider(
        _ key: String = "strava", name: String = "Strava",
        available: Bool = true, connected: Bool = false, status: String? = nil,
        account: String? = nil, lastSync: String? = nil, lastError: String? = nil,
        importing: Bool = false, importedCount: Int = 0
    ) -> Integration {
        Integration(provider: key, name: name, available: available, connected: connected, status: status,
                    accountName: account, lastSyncAt: lastSync, lastError: lastError,
                    importing: importing, importedCount: importedCount)
    }

    func testDecodesTheAPIsList() throws {
        let json = """
        [{"provider":"strava","name":"Strava","available":true,"connected":true,"status":"needs_reconnect",
          "account_name":"Weekend Rider","last_sync_at":"2026-12-17T08:05:00Z","last_error":"Connect again.",
          "importing":false,"imported_count":12},
         {"provider":"google_calendar","name":"Google Calendar","available":false,"connected":false,"status":null,
          "account_name":null,"last_sync_at":null,"last_error":null,"importing":false,"imported_count":0}]
        """
        let list = try JSONDecoder().decode([Integration].self, from: Data(json.utf8))
        XCTAssertEqual(list.map(\.id), ["strava", "google_calendar"])
        XCTAssertEqual(list[0].accountName, "Weekend Rider")
        XCTAssertEqual(list[0].importedCount, 12)
        XCTAssertNotNil(list[0].lastSyncDate)
        XCTAssertNil(list[1].status)
    }

    func testNotSetUpHere() {
        let card = IntegrationCard(provider(available: false))
        XCTAssertEqual(card.state, "Not set up here")
        XCTAssertEqual(card.connect, .hidden)
        XCTAssertFalse(card.canDisconnect)
    }

    func testStravaOffersConnectAndAProviderWithoutAFlowDoesNot() {
        XCTAssertEqual(IntegrationCard(provider()).state, "Not connected")
        XCTAssertEqual(IntegrationCard(provider()).connect, .enabled)
        XCTAssertEqual(IntegrationCard(provider("google_calendar", name: "Google Calendar")).connect, .disabled)
    }

    func testConnectedNamesTheAccount() {
        let card = IntegrationCard(provider(connected: true, status: "connected", account: "Weekend Rider", lastSync: "2026-12-17T08:05:00Z"))
        XCTAssertEqual(card.state, "Connected as Weekend Rider")
        XCTAssertEqual(card.connect, .hidden)
        XCTAssertNil(card.importing)
        XCTAssertTrue(card.canDisconnect)
        XCTAssertEqual(IntegrationCard(provider(connected: true, status: "connected")).state, "Connected")
    }

    func testTheFirstImportCountsUp() {
        let card = IntegrationCard(provider(connected: true, status: "connected", importing: true, importedCount: 12))
        XCTAssertEqual(card.importing, "Importing your last 90 days from Strava… 12 activities so far.")
        XCTAssertEqual(IntegrationCard(provider(connected: true, status: "connected", importing: true, importedCount: 1)).importing,
                       "Importing your last 90 days from Strava… 1 activity so far.")
    }

    func testAStoppedSyncSaysWhyButStaysConnected() {
        let card = IntegrationCard(provider(connected: true, status: "connected", account: "Weekend Rider", lastError: "The import stopped."))
        XCTAssertEqual(card.state, "Connected as Weekend Rider")
        XCTAssertEqual(card.reason, "The import stopped.")
    }

    func testNeedsReconnectingSaysWhyAndOffersConnect() {
        let card = IntegrationCard(provider(connected: true, status: "needs_reconnect", lastError: "Strava refused the token."))
        XCTAssertEqual(card.state, "Needs reconnecting")
        XCTAssertEqual(card.reason, "Strava refused the token.")
        XCTAssertEqual(card.connect, .enabled)
        XCTAssertTrue(card.canDisconnect)
    }

    func testTheConnectResultSaysWhoConnectedOrWhyNot() {
        let connected = [provider(connected: true, status: "connected", account: "Weekend Rider")]
        func result(_ query: String, _ providers: [Integration]) -> IntegrationConnectResult? {
            IntegrationConnectResult(callback: URL(string: "levitate://integrations?\(query)")!, providers: providers)
        }
        XCTAssertEqual(result("provider=strava&result=connected", connected),
                       IntegrationConnectResult(ok: true, message: "Connected Strava as Weekend Rider."))
        XCTAssertEqual(result("provider=strava&result=connected", [provider()])?.message, "Connected Strava.")
        XCTAssertEqual(result("provider=strava&result=denied", [provider()]),
                       IntegrationConnectResult(ok: false, message: "Strava was not connected: you did not allow Levitate access."))
        XCTAssertEqual(result("provider=strava&result=missing_scope", [provider()])?.message,
                       "Strava was not connected: Levitate needs permission to read your activities. Connect again and leave that box ticked.")
        XCTAssertEqual(result("provider=strava&result=expired", [provider()])?.message,
                       "Strava was not connected: the sign-in took too long or was already used. Try again.")
        XCTAssertEqual(result("provider=strava&result=failed", [provider()])?.message,
                       "Strava was not connected: something went wrong. Try again.")
        XCTAssertNil(result("", [provider()]))
        XCTAssertNil(result("provider=myspace&result=connected", [provider()]))
    }

    func testTheConnectRequestAsksForTheAppFlow() {
        XCTAssertEqual(IntegrationConnect.path(provider: "strava", includePrivate: false),
                       "/integrations/strava/connect?client=app")
        XCTAssertEqual(IntegrationConnect.path(provider: "strava", includePrivate: true),
                       "/integrations/strava/connect?client=app&include_private=true")
        XCTAssertEqual(IntegrationConnect.callbackScheme, "levitate")
    }

    func testStravasArtworkIsInTheAssets() {
        XCTAssertNotNil(UIImage(named: "StravaConnectButton"), "Strava's Connect with Strava button")
        XCTAssertNotNil(UIImage(named: "PoweredByStrava"), "Strava's Powered by Strava mark")
    }

    func testDecodesTheConnectAnswer() throws {
        let answer = try JSONDecoder().decode(IntegrationConnect.Answer.self,
                                              from: Data(#"{"url":"https://www.strava.com/oauth/authorize?client_id=1"}"#.utf8))
        XCTAssertEqual(answer.url, URL(string: "https://www.strava.com/oauth/authorize?client_id=1"))
    }
}
