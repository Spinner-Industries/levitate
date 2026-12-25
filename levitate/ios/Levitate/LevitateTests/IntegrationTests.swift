import XCTest
@testable import Levitate

/// Settings → Integrations: what each provider's row says and offers, and the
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
        XCTAssertEqual(IntegrationCard(provider("google_calendar", name: "Google Calendar")).connect, .enabled)
        XCTAssertEqual(IntegrationCard(provider("other", name: "Other")).connect, .disabled)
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

    func testGoogleCalendarConnectsThroughItsOwnFlow() {
        XCTAssertNil(IntegrationConnectFlow.flow(for: "strava"))
        let google = IntegrationConnectFlow.flow(for: "google_calendar")
        XCTAssertEqual(google, .googleCalendar)
        XCTAssertEqual(google?.connectPath, "/integrations/google-calendar/connect")
        XCTAssertEqual(google?.callbackScheme, "levitate")
        XCTAssertEqual(IntegrationCard(provider("google_calendar", name: "Google Calendar")).connect, .enabled)
        // Connected and not yet synced is "importing" to the API; Google Calendar imports nothing.
        XCTAssertNil(IntegrationCard(provider("google_calendar", name: "Google Calendar", connected: true, status: "connected",
                                              importing: true)).importing)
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
            provider("google_calendar", name: "Google Calendar", available: available, connected: connected,
                     status: connected ? "connected" : nil, account: connected ? "athlete@example.com" : nil)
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

    func testWahooConnectsThroughTheAppFlowAndImports() {
        let wahoo = provider("wahoo", name: "Wahoo")
        XCTAssertEqual(IntegrationCard(wahoo).state, "Not connected")
        XCTAssertEqual(IntegrationCard(wahoo).connect, .enabled)
        XCTAssertNil(IntegrationConnectFlow.flow(for: "wahoo"), "Wahoo ends on the app's scheme, like Strava")
        // Only Strava asks about private activities.
        XCTAssertEqual(IntegrationConnect.path(provider: "wahoo", includePrivate: true), "/integrations/wahoo/connect?client=app")
        let importing = IntegrationCard(provider("wahoo", name: "Wahoo", connected: true, status: "connected", account: "Indoor Rider",
                                                 importing: true, importedCount: 3))
        XCTAssertEqual(importing.state, "Connected as Indoor Rider")
        XCTAssertEqual(importing.importing, "Importing your last 90 days from Wahoo… 3 activities so far.")
        XCTAssertTrue(importing.canDisconnect)
    }

    func testWahooNeedingReconnectSaysWhyAndOffersConnect() {
        let card = IntegrationCard(provider("wahoo", name: "Wahoo", connected: true, status: "needs_reconnect", account: "Indoor Rider",
                                            lastError: "Wahoo no longer accepts Levitate's access. Connect Wahoo again."))
        XCTAssertEqual(card.state, "Needs reconnecting")
        XCTAssertEqual(card.reason, "Wahoo no longer accepts Levitate's access. Connect Wahoo again.")
        XCTAssertEqual(card.connect, .enabled)
        XCTAssertTrue(card.canDisconnect)
    }

    func testWahoosCallbackSaysWhoConnectedOrWhyNot() {
        let wahoo = provider("wahoo", name: "Wahoo")
        let connected = provider("wahoo", name: "Wahoo", connected: true, status: "connected", account: "Indoor Rider")
        func result(_ query: String, _ providers: [Integration]) -> IntegrationConnectResult? {
            IntegrationConnectResult(callback: URL(string: "levitate://integrations?\(query)")!, providers: providers)
        }
        XCTAssertEqual(result("provider=wahoo&result=connected", [provider(), connected]),
                       IntegrationConnectResult(ok: true, message: "Connected Wahoo as Indoor Rider."))
        XCTAssertEqual(result("provider=wahoo&result=denied", [wahoo]),
                       IntegrationConnectResult(ok: false, message: "Wahoo was not connected: you did not allow Levitate access."))
        XCTAssertEqual(result("provider=wahoo&result=missing_scope", [wahoo])?.message,
                       "Wahoo was not connected: Levitate needs permission to read your activities. Connect again and leave that box ticked.")
        XCTAssertEqual(result("provider=wahoo&result=invalid_state", [wahoo])?.message,
                       "Wahoo was not connected: the sign-in took too long or was already used. Try again.")
        XCTAssertEqual(result("provider=wahoo&result=unavailable", [wahoo])?.message,
                       "Wahoo was not connected: it is not set up on this server.")
        XCTAssertNil(result("provider=wahoo&result=connected", [provider()]), "a provider the list does not have")
    }

    func testDisconnectingAnImporterCanDeleteItsActivities() {
        XCTAssertTrue(IntegrationCopy.asksToDeleteActivities("wahoo"))
        XCTAssertTrue(IntegrationCopy.asksToDeleteActivities("strava"))
        XCTAssertFalse(IntegrationCopy.asksToDeleteActivities("google_calendar"))
        XCTAssertEqual(IntegrationConnect.disconnectPath(provider: "wahoo"), "/integrations/wahoo")
        XCTAssertEqual(IntegrationConnect.disconnectPath(provider: "wahoo", deleteActivities: true), "/integrations/wahoo?delete_activities=true")
        XCTAssertEqual(IntegrationConnect.disconnectPath(provider: "google_calendar", deleteCalendar: true),
                       "/integrations/google_calendar?delete_calendar=true")
    }
}
