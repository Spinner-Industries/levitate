import XCTest
import AuthKit
@testable import Levitate

/// Activities: things done outside a workout, in history beside logged
/// sessions, with their form, cache and offline queue.
final class ActivityTests: XCTestCase {

    private func activity(
        id: String = "a1", sport: String = "cycling", name: String = "Morning ride",
        startedAt: String = "2026-12-15T07:00:00Z", localDate: String = "2026-12-15",
        duration: Int? = 3600, distance: Double? = 25000, source: String = "manual", url: String? = nil
    ) -> Activity {
        Activity(id: id, sport: sport, name: name, startedAt: startedAt, localDate: localDate,
                 durationSeconds: duration, movingSeconds: nil, distanceMeters: distance, elevationGainMeters: nil,
                 notes: nil, source: source, externalID: url == nil ? nil : "123", externalURL: url)
    }

    func testDecodesTheAPIsActivity() throws {
        let json = """
        {"id":"a1","user_id":"u1","sport":"cycling","name":"Ride","started_at":"2026-12-15T07:00:00Z",
         "local_date":"2026-12-15","duration_seconds":2700,"moving_seconds":null,"distance_meters":12500.5,
         "elevation_gain_meters":null,"notes":"Windy","source":"strava","external_id":"9",
         "external_url":"https://www.strava.com/activities/9","created_at":"2026-12-15T08:00:00Z","updated_at":"2026-12-15T08:00:00Z"}
        """
        let a = try JSONDecoder().decode(Activity.self, from: Data(json.utf8))
        XCTAssertEqual(a.durationSeconds, 2700)
        XCTAssertEqual(a.distanceMeters, 12500.5)
        XCTAssertEqual(a.notes, "Windy")
        XCTAssertEqual(a.sourceURL, URL(string: "https://www.strava.com/activities/9"))
        XCTAssertEqual(a.sourceName, "Strava")
        XCTAssertFalse(a.isManual)
    }

    func testAManualActivityHasNoSourceLink() {
        XCTAssertNil(activity().sourceURL)
        XCTAssertTrue(activity().isManual)
        XCTAssertNil(activity(url: "not a url").sourceURL, "only a web link opens")
    }

    func testAnImportedActivityLinksBackAsStravaAsks() {
        let imported = activity(source: "strava", url: "https://www.strava.com/activities/9")
        XCTAssertEqual(imported.sourceLinkTitle, "View on Strava")
        XCTAssertNil(activity().sourceLinkTitle, "a manual activity has nothing to link to")
        XCTAssertNil(activity(source: "strava", url: "not a url").sourceLinkTitle)
    }

    func testAWahooActivityNamesItsSourceWithoutALink() {
        let wahoo = activity(source: "wahoo")
        XCTAssertEqual(wahoo.sourceName, "Wahoo")
        XCTAssertNil(wahoo.sourceLinkTitle, "Wahoo has no page to link to")
        XCTAssertNil(activity().sourceName)
        XCTAssertEqual(ActivityFormat.historyCaption(sportLabel: "Cycling", sourceName: "Wahoo"), "Cycling · outside a workout · from Wahoo")
        XCTAssertEqual(ActivityFormat.historyCaption(sportLabel: "Cycling", sourceName: nil), "Cycling · outside a workout")
        XCTAssertEqual(ActivityFormat.historyCaption(sportLabel: "Running", sourceName: nil, waiting: true),
                       "Running · outside a workout · waiting to send")
    }

    func testSportIconsAndLabels() {
        XCTAssertEqual(SportIcon.systemImage(for: "cycling"), "figure.outdoor.cycle")
        XCTAssertEqual(SportIcon.systemImage(for: "climbing"), "figure.climbing")
        XCTAssertEqual(SportIcon.systemImage(for: "running"), "figure.run")
        XCTAssertEqual(SportIcon.systemImage(for: "a-new-sport"), SportIcon.fallback)
        XCTAssertEqual(SportIcon.label(for: "martial_arts", sports: []), "Martial arts")
        let sports = [Sport(id: "s", name: "cycling", label: "Cycling", sortOrder: 1, isActive: true)]
        XCTAssertEqual(SportIcon.label(for: "cycling", sports: sports), "Cycling")
    }

    func testEverySportIconExists() {
        for sport in SportIcon.known {
            XCTAssertNotNil(UIImage(systemName: SportIcon.systemImage(for: sport)), "\(sport): no SF Symbol")
        }
        XCTAssertNotNil(UIImage(systemName: SportIcon.fallback))
    }

    func testDurationAndDistanceText() {
        XCTAssertEqual(ActivityFormat.duration(45 * 60), "45 min")
        XCTAssertEqual(ActivityFormat.duration(3600), "1 h")
        XCTAssertEqual(ActivityFormat.duration(65 * 60), "1 h 5 min")
        XCTAssertEqual(ActivityFormat.duration(nil), nil)
        XCTAssertEqual(ActivityFormat.distance(800), "800 m")
        XCTAssertEqual(ActivityFormat.distance(25000), "25 km")
        XCTAssertEqual(ActivityFormat.distance(12540), "12.5 km")
        XCTAssertEqual(ActivityFormat.distance(nil), nil)
    }

    // MARK: - History

    private func log(_ id: String, _ date: String) -> WorkoutLogSummary {
        WorkoutLogSummary(id: id, workoutID: "w", workoutName: "Legs", date: date, durationSeconds: 3000,
                          sessionMode: "list", notes: nil, setCount: 12, createdAt: date)
    }

    func testHistoryInterleavesWorkoutsActivitiesAndQueuedOnesNewestFirst() {
        let queued = ActivityDraft(sport: "running", name: "Offline run", localDate: "2026-12-17",
                                   startedAt: ServerDate.parse("2026-12-17T12:00:00Z")!,
                                   durationSeconds: 1800, distanceMeters: nil, notes: nil)
        let items = HistoryItem.merge(
            logs: [log("l1", "2026-12-16T18:00:00Z"), log("l2", "2026-12-14T18:00:00Z")],
            activities: [activity(id: "a1", startedAt: "2026-12-15T07:00:00Z"), activity(id: "a2", startedAt: "2026-12-16T19:00:00Z")],
            queued: [queued]
        )
        XCTAssertEqual(items.map(\.id), ["queued:\(queued.id)", "activity:a2", "log:l1", "activity:a1", "log:l2"])
    }

    func testAnActivityIsNeverALoggedSession() {
        let item = HistoryItem.activity(activity())
        XCTAssertTrue(item.isOutsideWorkout)
        XCTAssertFalse(HistoryItem.log(log("l", "2026-12-16T18:00:00Z")).isOutsideWorkout)
    }

    // MARK: - Form

    func testFormMakesADraftOnItsDayWithMinutesAndKilometres() throws {
        var form = ActivityForm()
        form.sport = "cycling"
        form.name = "  Ride "
        form.date = Calendar.current.date(from: DateComponents(year: 2026, month: 12, day: 17, hour: 9))!
        form.minutes = "45"
        form.kilometres = "20,5"
        let draft = try form.draft().get()
        XCTAssertEqual(draft.name, "Ride")
        XCTAssertEqual(draft.localDate, "2026-12-17")
        XCTAssertEqual(draft.durationSeconds, 2700)
        XCTAssertEqual(draft.distanceMeters, 20500)
        XCTAssertNil(draft.notes)

        let body = try JSONSerialization.jsonObject(with: JSONEncoder().encode(draft)) as? [String: Any]
        XCTAssertEqual(body?["local_date"] as? String, "2026-12-17")
        XCTAssertEqual(body?["duration_seconds"] as? Int, 2700)
        XCTAssertNotNil(body?["started_at"] as? String)
        XCTAssertNil(body?["source"], "a client never sets the source")
        XCTAssertEqual(body?["client_id"] as? String, draft.id.uuidString.lowercased(),
                       "the queue's id goes with it, so a retry after a lost reply is not a second activity")
    }

    func testFormRefusesWhatTheAPIWould() {
        var form = ActivityForm()
        form.name = "Ride"
        XCTAssertEqual(form.draft().failureMessage, "Choose a sport.")
        form.sport = "cycling"
        form.name = " "
        XCTAssertEqual(form.draft().failureMessage, "Give it a name.")
        form.name = "Ride"
        form.minutes = "-5"
        XCTAssertEqual(form.draft().failureMessage, "Enter the minutes as a whole number.")
        form.minutes = ""
        form.kilometres = "far"
        XCTAssertEqual(form.draft().failureMessage, "Enter the distance in kilometres.")
    }

    func testAnEditSendsOnlyWhatPATCHTakes() throws {
        var form = ActivityForm(activity: activity(duration: 3600))
        XCTAssertEqual(form.minutes, "60")
        XCTAssertEqual(form.kilometres, "25")
        form.minutes = "90"
        form.notes = "Headwind"
        let patch = try form.patch().get()
        let body = try JSONSerialization.jsonObject(with: JSONEncoder().encode(patch)) as? [String: Any]
        XCTAssertEqual(Set(body?.keys.map { $0 } ?? []), ["name", "notes", "sport", "duration_seconds"])
        XCTAssertEqual(body?["duration_seconds"] as? Int, 5400)
        XCTAssertEqual(body?["notes"] as? String, "Headwind")

        form.minutes = ""
        let kept = try JSONSerialization.jsonObject(with: JSONEncoder().encode(try form.patch().get())) as? [String: Any]
        XCTAssertNil(kept?["duration_seconds"], "an empty duration keeps the stored one")
    }
}

private extension Result where Failure == ActivityForm.Invalid {
    var failureMessage: String? {
        if case .failure(let invalid) = self { return invalid.message }
        return nil
    }
}

// MARK: - Cache and queue

@MainActor
final class ActivityStorageTests: XCTestCase {
    private let directory = FileManager.default.temporaryDirectory
        .appendingPathComponent("activity-storage-\(UUID().uuidString)")
    private var responses: [Error?] = [nil]
    private var sent: [UUID] = []

    override func tearDown() {
        try? FileManager.default.removeItem(at: directory)
        super.tearDown()
    }

    private func draft(_ name: String = "Ride") -> ActivityDraft {
        ActivityDraft(sport: "cycling", name: name, localDate: "2026-12-17", startedAt: Date(),
                      durationSeconds: 2700, distanceMeters: nil, notes: nil)
    }

    private func makeQueue() -> ActivityQueue {
        ActivityQueue(fileURL: directory.appendingPathComponent("queue.json")) { [unowned self] draft in
            self.sent.append(draft.id)
            let response = self.responses.count > 1 ? self.responses.removeFirst() : self.responses[0]
            if let response { throw response }
            return Activity(id: "server-\(draft.name)", sport: draft.sport, name: draft.name, startedAt: "2026-12-17T12:00:00Z",
                            localDate: draft.localDate, durationSeconds: draft.durationSeconds, movingSeconds: nil,
                            distanceMeters: nil, elevationGainMeters: nil, notes: nil, source: "manual",
                            externalID: nil, externalURL: nil)
        }
    }

    func testTheCacheKeepsTheLastListAcrossALaunchAndClears() {
        let url = directory.appendingPathComponent("cache.json")
        let cache = ActivityCache(fileURL: url)
        XCTAssertNil(cache.load())
        let list = [Activity(id: "a", sport: "cycling", name: "Ride", startedAt: "2026-12-15T07:00:00Z", localDate: "2026-12-15",
                             durationSeconds: nil, movingSeconds: nil, distanceMeters: nil, elevationGainMeters: nil,
                             notes: nil, source: "manual", externalID: nil, externalURL: nil)]
        cache.save(list)
        XCTAssertEqual(ActivityCache(fileURL: url).load(), list)
        cache.removeAll()
        XCTAssertNil(ActivityCache(fileURL: url).load())
    }

    func testASentActivityLeavesTheQueue() async {
        let queue = makeQueue()
        let made = draft()
        let outcome = await queue.submit(made)
        XCTAssertEqual(outcome, .sent(made.id))
        XCTAssertEqual(sent, [made.id])
        XCTAssertTrue(queue.pending.isEmpty)
        XCTAssertTrue(makeQueue().pending.isEmpty, "nothing left on disk")
    }

    /// The reply to a create that reached the API can be lost; the retry
    /// carries the same id, which the API answers with the activity it made.
    func testARetryAfterALostReplySendsTheSameClientID() async throws {
        responses = [URLError(.timedOut), nil]
        let queue = makeQueue()
        let made = draft()
        _ = await queue.submit(made)
        await queue.retryPending()
        XCTAssertEqual(sent, [made.id, made.id])
        let body = try JSONSerialization.jsonObject(with: JSONEncoder().encode(made)) as? [String: Any]
        XCTAssertEqual(body?["client_id"] as? String, made.id.uuidString.lowercased())
        XCTAssertTrue(queue.pending.isEmpty)
    }

    func testAnOfflineActivityIsKeptAndSentOnceWhenRetried() async {
        responses = [URLError(.notConnectedToInternet), nil]
        let queue = makeQueue()
        let made = draft()
        let outcome = await queue.submit(made)
        XCTAssertEqual(outcome, .queued)
        XCTAssertEqual(makeQueue().pending, [made], "kept across a relaunch")

        await queue.retryPending()
        await queue.retryPending()
        XCTAssertEqual(sent, [made.id, made.id], "one failed try, then one send")
        XCTAssertTrue(queue.pending.isEmpty)
    }

    func testARetryNeverSendsAnActivityAlreadyInFlight() async {
        responses = [URLError(.timedOut)]
        let queue = makeQueue()
        _ = await queue.submit(draft())
        responses = [nil]
        async let first: Void = queue.retryPending()
        async let second: Void = queue.retryPending()
        _ = await (first, second)
        XCTAssertEqual(sent.count, 2, "the failed submit, then exactly one retry")
    }

    func testARejectedActivityIsDropped() async {
        responses = [APIError.httpError(400, "sport must be one of the sports list's names")]
        let queue = makeQueue()
        let outcome = await queue.submit(draft())
        XCTAssertEqual(outcome, .rejected("sport must be one of the sports list's names"))
        XCTAssertTrue(queue.pending.isEmpty)
    }

    func testSignOutForgetsQueuedActivitiesUnlessHeldForTheSameAccount() async {
        responses = [URLError(.notConnectedToInternet)]
        let owner = UUID()
        let queue = makeQueue()
        _ = await queue.submit(draft())
        queue.hold(for: owner)
        await queue.retryPending()
        XCTAssertEqual(sent.count, 1, "nothing is sent while held")
        queue.claim(by: owner)
        XCTAssertEqual(queue.pending.count, 1)

        queue.hold(for: owner)
        queue.claim(by: UUID())
        XCTAssertTrue(queue.pending.isEmpty, "another account never sends them")
    }
}
