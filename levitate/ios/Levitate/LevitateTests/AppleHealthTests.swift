import XCTest
import HealthKit
@testable import Levitate

/// Apple Health: how a Health workout becomes an activity, how a sync's
/// changes are cut into batches, and what the sync engine does with Health's
/// anchor.
final class AppleHealthMappingTests: XCTestCase {
    /// The sports list's names (the API's sports lookup rows).
    private static let apiSports: Set<String> = [
        "cycling", "running", "swimming", "climbing", "rowing", "triathlon", "powerlifting", "weightlifting",
        "crossfit", "yoga", "pilates", "martial_arts", "football", "basketball", "soccer", "tennis", "golf",
        "skiing", "snowboarding", "surfing", "other", "walking", "hiking",
    ]

    func testEveryActivityTypeMapsToASportThatExists() {
        XCTAssertGreaterThan(AppleHealthMapping.allTypes.count, 70)
        for type in AppleHealthMapping.allTypes {
            let sport = AppleHealthMapping.sport(for: type)
            XCTAssertTrue(Self.apiSports.contains(sport), "\(type.rawValue) maps to \(sport), not a sport")
            XCTAssertFalse(AppleHealthMapping.name(for: type, indoor: nil).isEmpty, "\(type.rawValue) has no name")
        }
        XCTAssertEqual(Set(AppleHealthMapping.allTypes.map(\.rawValue)).count, AppleHealthMapping.allTypes.count,
                       "a type is listed twice")
    }

    func testTheCommonTypesMapToTheirSport() {
        let expected: [HKWorkoutActivityType: String] = [
            .cycling: "cycling", .handCycling: "cycling", .running: "running", .walking: "walking",
            .hiking: "hiking", .swimming: "swimming", .rowing: "rowing", .climbing: "climbing", .yoga: "yoga",
            .traditionalStrengthTraining: "weightlifting", .functionalStrengthTraining: "weightlifting",
            .coreTraining: "weightlifting", .pilates: "pilates", .soccer: "soccer", .downhillSkiing: "skiing",
            .snowboarding: "snowboarding", .surfingSports: "surfing", .swimBikeRun: "triathlon",
            .highIntensityIntervalTraining: "crossfit", .boxing: "martial_arts", .golf: "golf",
            .elliptical: "other", .other: "other",
        ]
        for (type, sport) in expected {
            XCTAssertEqual(AppleHealthMapping.sport(for: type), sport, "\(type.rawValue)")
        }
        XCTAssertEqual(AppleHealthMapping.sport(for: HKWorkoutActivityType(rawValue: 9999) ?? .other), "other")
    }

    func testNamesSayIndoorOrOutdoorWhereHealthDoes() {
        XCTAssertEqual(AppleHealthMapping.name(for: .cycling, indoor: false), "Outdoor Cycle")
        XCTAssertEqual(AppleHealthMapping.name(for: .cycling, indoor: nil), "Outdoor Cycle")
        XCTAssertEqual(AppleHealthMapping.name(for: .cycling, indoor: true), "Indoor Cycle")
        XCTAssertEqual(AppleHealthMapping.name(for: .running, indoor: true), "Indoor Run")
        XCTAssertEqual(AppleHealthMapping.name(for: .walking, indoor: false), "Outdoor Walk")
        XCTAssertEqual(AppleHealthMapping.name(for: .hiking, indoor: true), "Hike")
        XCTAssertEqual(AppleHealthMapping.name(for: .traditionalStrengthTraining, indoor: true), "Traditional Strength Training")
    }

    func testOnlyLevitatesOwnWorkoutsAreFromLevitate() {
        XCTAssertTrue(AppleHealthMapping.isFromLevitate(bundleID: "ScotSpinner.Levitate"))
        XCTAssertTrue(AppleHealthMapping.isFromLevitate(bundleID: "ScotSpinner.Levitate.staging"))
        XCTAssertTrue(AppleHealthMapping.isFromLevitate(bundleID: "ScotSpinner.Levitate.watchkitapp"))
        XCTAssertFalse(AppleHealthMapping.isFromLevitate(bundleID: "com.apple.health"))
        XCTAssertFalse(AppleHealthMapping.isFromLevitate(bundleID: "com.strava.stravaride"))
        XCTAssertFalse(AppleHealthMapping.isFromLevitate(bundleID: "ScotSpinner.LevitateOther"))
    }

    func testAWorkoutIsSentAsTheAPIReadsIt() throws {
        let start = try XCTUnwrap(ISO8601DateFormatter().date(from: "2026-12-01T23:30:00Z"))
        let id = UUID()
        let sample = AppleHealthSample(id: id, activityType: .cycling, isIndoor: false, start: start,
                                       end: start.addingTimeInterval(3700), durationSeconds: 3600.4,
                                       distanceMeters: 30000, elevationAscendedMeters: 210, sourceBundleID: "com.apple.health")
        let upload = AppleHealthUpload(sample, timeZone: try XCTUnwrap(TimeZone(identifier: "Europe/Berlin")))
        let json = try XCTUnwrap(JSONSerialization.jsonObject(with: JSONEncoder().encode(upload)) as? [String: Any])
        XCTAssertEqual(json["external_id"] as? String, id.uuidString)
        XCTAssertEqual(json["sport"] as? String, "cycling")
        XCTAssertEqual(json["name"] as? String, "Outdoor Cycle")
        XCTAssertEqual(json["started_at"] as? String, "2026-12-01T23:30:00Z")
        XCTAssertEqual(json["ended_at"] as? String, "2026-12-02T00:31:40Z")
        // 23:30 UTC is already the 2nd in Berlin.
        XCTAssertEqual(json["local_date"] as? String, "2026-12-02")
        XCTAssertEqual(json["duration_seconds"] as? Int, 3600)
        XCTAssertEqual(json["distance_meters"] as? Double, 30000)
        XCTAssertEqual(json["elevation_gain_meters"] as? Double, 210)

        let bare = AppleHealthSample(id: id, activityType: .yoga, isIndoor: nil, start: start, end: start,
                                     durationSeconds: 0, distanceMeters: nil, elevationAscendedMeters: nil,
                                     sourceBundleID: "com.apple.health")
        let bareJSON = try XCTUnwrap(JSONSerialization.jsonObject(with: JSONEncoder().encode(AppleHealthUpload(bare, timeZone: .gmt))) as? [String: Any])
        XCTAssertNil(bareJSON["distance_meters"])
        XCTAssertNil(bareJSON["elevation_gain_meters"])
    }

    func testBatchesHoldAtMost200OfEach() {
        let start = Date(timeIntervalSince1970: 1_800_000_000)
        let workouts = (0..<450).map { i in
            AppleHealthUpload(AppleHealthSample(id: UUID(), activityType: .running, isIndoor: nil,
                                                start: start.addingTimeInterval(Double(i) * 7200),
                                                end: start.addingTimeInterval(Double(i) * 7200 + 1800), durationSeconds: 1800,
                                                distanceMeters: nil, elevationAscendedMeters: nil, sourceBundleID: "x"),
                              timeZone: .gmt)
        }
        let deleted = (0..<210).map { _ in UUID().uuidString }
        let batches = AppleHealthBatch.batches(workouts: workouts, deleted: deleted)
        XCTAssertEqual(batches.map(\.workouts.count), [200, 200, 50])
        XCTAssertEqual(batches.map(\.deleted.count), [200, 10, 0])
        XCTAssertEqual(batches.flatMap(\.workouts), workouts)
        XCTAssertEqual(batches.flatMap(\.deleted), deleted)

        // Nothing changed is still one (empty) batch: it records the sync.
        XCTAssertEqual(AppleHealthBatch.batches(workouts: [], deleted: []), [AppleHealthBatch(workouts: [], deleted: [])])
    }

    func testDecodesTheAPIsCounts() throws {
        let json = #"{"imported":3,"updated":1,"skipped_duplicate":2,"skipped_deleted":0,"removed":1}"#
        let result = try JSONDecoder().decode(AppleHealthImportResult.self, from: Data(json.utf8))
        XCTAssertEqual(result, AppleHealthImportResult(imported: 3, updated: 1, skippedDuplicate: 2, skippedDeleted: 0, removed: 1))
    }
}

/// A Health store as a list of changes; an anchor is how many of them have
/// been read.
@MainActor
private final class FakeHealth: AppleHealthReading {
    enum Change {
        case added(AppleHealthSample)
        case deleted(UUID)
    }

    var log: [Change] = []
    var queriedAnchors: [Int?] = []
    var accessRequests = 0
    var observing = false
    var onChange: (@MainActor @Sendable () async -> Void)?

    func requestAccess() async throws {
        accessRequests += 1
    }

    func changes(since anchor: Data?, from start: Date, limit: Int) async throws -> AppleHealthPage {
        let from = anchor.flatMap { Int(String(decoding: $0, as: UTF8.self)) }
        queriedAnchors.append(from)
        let page = log.dropFirst(from ?? 0).prefix(limit)
        var samples: [AppleHealthSample] = []
        var deleted: [UUID] = []
        for change in page {
            switch change {
            case .added(let s) where s.start >= start: samples.append(s)
            case .added: break
            case .deleted(let id): deleted.append(id)
            }
        }
        return AppleHealthPage(samples: samples, deleted: deleted, count: page.count,
                               anchor: Data(String((from ?? 0) + page.count).utf8))
    }

    func observe(_ onChange: @escaping @MainActor @Sendable () async -> Void) {
        observing = true
        self.onChange = onChange
    }

    func stopObserving() {
        observing = false
    }
}

@MainActor
final class AppleHealthSyncTests: XCTestCase {
    private var health: FakeHealth!
    private var defaults: UserDefaults!
    private var uploaded: [AppleHealthBatch] = []
    private var failUploads = false
    private var holdNextUpload = false
    private var gate: CheckedContinuation<Void, Never>?
    private let now = Date(timeIntervalSince1970: 1_800_000_000)

    override func setUp() async throws {
        health = FakeHealth()
        defaults = UserDefaults(suiteName: "AppleHealthSyncTests")
        defaults.removePersistentDomain(forName: "AppleHealthSyncTests")
        uploaded = []
        failUploads = false
        holdNextUpload = false
        gate = nil
    }

    private struct Offline: Error {}

    private func makeSync() -> AppleHealthSync {
        AppleHealthSync(health: health, defaults: defaults, now: { [unowned self] in self.now }, timeZone: .gmt) { [unowned self] batch in
            if self.holdNextUpload {
                self.holdNextUpload = false
                await withCheckedContinuation { self.gate = $0 }
            }
            if self.failUploads { throw Offline() }
            self.uploaded.append(batch)
            return AppleHealthImportResult(imported: batch.workouts.count, updated: 0, skippedDuplicate: 0, skippedDeleted: 0, removed: 0)
        }
    }

    private func workout(daysAgo: Double, bundle: String = "com.apple.health") -> AppleHealthSample {
        let start = now.addingTimeInterval(-daysAgo * 86400)
        return AppleHealthSample(id: UUID(), activityType: .cycling, isIndoor: nil, start: start, end: start.addingTimeInterval(3600),
                                 durationSeconds: 3600, distanceMeters: 20000, elevationAscendedMeters: nil, sourceBundleID: bundle)
    }

    private var uploadedIDs: [String] { uploaded.flatMap(\.workouts).map(\.externalID) }

    func testConnectAsksForAccessObservesAndImportsTheLast90Days() async throws {
        let recent = workout(daysAgo: 3), old = workout(daysAgo: 120)
        health.log = [.added(old), .added(recent)]
        let sync = makeSync()
        try await sync.connect()
        XCTAssertEqual(health.accessRequests, 1)
        XCTAssertTrue(health.observing)
        XCTAssertTrue(sync.status.connectedHere)
        XCTAssertEqual(uploadedIDs, [recent.id.uuidString])
        XCTAssertFalse(sync.status.foundNothing)
    }

    func testWorkoutsLevitateWroteAreNotSent() async throws {
        let ours = workout(daysAgo: 1, bundle: "ScotSpinner.Levitate"), theirs = workout(daysAgo: 1)
        health.log = [.added(ours), .added(theirs)]
        try await makeSync().connect()
        XCTAssertEqual(uploadedIDs, [theirs.id.uuidString])
    }

    func testTheAnchorIsSavedOnlyOnceTheAPIAcceptsTheBatch() async throws {
        let ride = workout(daysAgo: 1)
        health.log = [.added(ride)]
        failUploads = true
        let sync = makeSync()
        do {
            try await sync.connect()
            XCTFail("a failed upload should throw")
        } catch {}
        XCTAssertTrue(sync.status.connectedHere, "a failed first sync stays connected, to retry")

        // A later sync (a new launch, even) starts from where Health was before.
        failUploads = false
        let relaunched = makeSync()
        try await relaunched.sync()
        XCTAssertEqual(health.queriedAnchors, [nil, nil])
        XCTAssertEqual(uploadedIDs, [ride.id.uuidString])

        // Accepted, the next sync reads on from the saved anchor and sends nothing again.
        try await relaunched.sync()
        XCTAssertEqual(health.queriedAnchors, [nil, nil, 1])
        XCTAssertEqual(uploadedIDs, [ride.id.uuidString])
    }

    func testPagesOf200AreEachSentAndAnchoredInTurn() async throws {
        health.log = (0..<450).map { i in .added(workout(daysAgo: Double(i) / 10)) }
        let sync = makeSync()
        try await sync.connect()
        XCTAssertEqual(health.queriedAnchors, [nil, 200, 400])
        XCTAssertEqual(uploaded.map(\.workouts.count), [200, 200, 50])
        XCTAssertEqual(Set(uploadedIDs).count, 450)
    }

    func testAWorkoutDeletedInHealthIsSentAsDeleted() async throws {
        let ride = workout(daysAgo: 1)
        health.log = [.added(ride)]
        let sync = makeSync()
        try await sync.connect()
        health.log.append(.deleted(ride.id))
        try await sync.sync()
        XCTAssertEqual(uploaded.last?.deleted, [ride.id.uuidString])
        XCTAssertEqual(uploaded.last?.workouts, [])
    }

    func testConnectingTwiceImportsNothingTwice() async throws {
        let ride = workout(daysAgo: 1)
        health.log = [.added(ride)]
        let sync = makeSync()
        try await sync.connect()
        try await sync.connect()
        XCTAssertEqual(uploadedIDs, [ride.id.uuidString])
        XCTAssertEqual(health.queriedAnchors, [nil, 1])
    }

    func testASyncAskedForWhileOneRunsRunsOnceAfterIt() async throws {
        let first = workout(daysAgo: 2), second = workout(daysAgo: 1)
        health.log = [.added(first)]
        let sync = makeSync()
        try await sync.connect()
        uploaded = []

        health.log.append(.added(second))
        holdNextUpload = true
        let running = Task { try await sync.sync() }
        while gate == nil { await Task.yield() }
        XCTAssertTrue(sync.isSyncing)
        try await sync.sync() // returns at once; the running sync goes round again
        try await sync.sync()
        gate?.resume()
        try await running.value

        XCTAssertEqual(uploadedIDs, [second.id.uuidString])
        // The running sync from 1, then one more from where it ended.
        XCTAssertEqual(health.queriedAnchors.suffix(2), [1, 2])
        XCTAssertFalse(sync.isSyncing)
    }

    func testFindingNothingSaysWhereToCheckAccess() async throws {
        let sync = makeSync()
        XCTAssertFalse(sync.status.foundNothing, "not before a sync has run")
        try await sync.connect()
        XCTAssertTrue(sync.status.foundNothing)
        health.log = [.added(workout(daysAgo: 1))]
        try await sync.sync()
        XCTAssertFalse(sync.status.foundNothing)
    }

    func testForgettingDuringASyncStopsItGoingRoundAgain() async throws {
        let first = workout(daysAgo: 2), second = workout(daysAgo: 1)
        health.log = [.added(first)]
        let sync = makeSync()
        try await sync.connect()
        uploaded = []
        let queried = health.queriedAnchors.count

        health.log.append(.added(second))
        holdNextUpload = true
        let running = Task { try await sync.sync() }
        while gate == nil { await Task.yield() }
        try await sync.sync() // asks the running sync to go round again
        sync.forget()
        gate?.resume()
        try await running.value

        // The held batch was already on its way; nothing after it is sent.
        XCTAssertEqual(uploadedIDs, [second.id.uuidString])
        XCTAssertEqual(health.queriedAnchors.count, queried + 1, "no fresh 90-day read after forgetting")
        XCTAssertFalse(sync.isSyncing)
        XCTAssertFalse(sync.status.connectedHere)
        XCTAssertFalse(makeSync().status.connectedHere, "nothing saved onto the forgotten state")
        XCTAssertNil(defaults.data(forKey: "appleHealthSync").flatMap { try? JSONSerialization.jsonObject(with: $0) as? [String: Any] }?["anchor"])
    }

    func testForgettingStopsObservingAndStartsOverNextConnect() async throws {
        let ride = workout(daysAgo: 1)
        health.log = [.added(ride)]
        let sync = makeSync()
        try await sync.connect()
        sync.forget()
        XCTAssertFalse(health.observing)
        XCTAssertFalse(sync.status.connectedHere)
        XCTAssertFalse(makeSync().status.connectedHere, "forgotten on disk too")

        await sync.syncIfConnected()
        XCTAssertEqual(uploaded.count, 1, "nothing syncs once forgotten")
        try await sync.connect()
        XCTAssertEqual(health.queriedAnchors.last, .some(nil))
    }

    func testResumingObservesOnlyWhenConnected() async throws {
        makeSync().resumeObserving()
        XCTAssertFalse(health.observing)
        try await makeSync().connect()
        health.observing = false
        makeSync().resumeObserving()
        XCTAssertTrue(health.observing)
    }
}

/// Settings → Integrations: Apple Health's row.
final class AppleHealthIntegrationCardTests: XCTestCase {
    private func health(connected: Bool = false, lastSync: String? = nil, importedCount: Int = 0) -> Integration {
        Integration(provider: "apple_health", name: "Apple Health", available: true, connected: connected, status: connected ? "connected" : nil,
                    accountName: nil, lastSyncAt: lastSync, lastError: nil, importing: false, importedCount: importedCount)
    }

    func testOffersConnectUntilConnectedOnThisDevice() {
        let card = IntegrationCard(health(), appleHealth: .init(available: true, connectedHere: false, foundNothing: false))
        XCTAssertEqual(card.state, "Not connected")
        XCTAssertEqual(card.connect, .enabled)
        XCTAssertFalse(card.canSyncNow)
        XCTAssertFalse(card.canDisconnect)

        // Connected from another iPhone: this one can connect too.
        let elsewhere = IntegrationCard(health(connected: true), appleHealth: .init(available: true, connectedHere: false, foundNothing: false))
        XCTAssertEqual(elsewhere.connect, .enabled)
        XCTAssertTrue(elsewhere.canDisconnect)
    }

    func testConnectedHereOffersSyncNowAndDisconnect() {
        let card = IntegrationCard(health(connected: true, lastSync: "2026-12-17T08:05:00Z", importedCount: 4),
                                   appleHealth: .init(available: true, connectedHere: true, foundNothing: false))
        XCTAssertEqual(card.state, "Connected")
        XCTAssertEqual(card.connect, .hidden)
        XCTAssertTrue(card.canSyncNow)
        XCTAssertTrue(card.canDisconnect)
        XCTAssertNil(card.reason)
    }

    func testASyncThatFoundNothingSaysWhereToCheck() {
        let card = IntegrationCard(health(connected: true), appleHealth: .init(available: true, connectedHere: true, foundNothing: true))
        XCTAssertEqual(card.reason, "No workouts came from Apple Health. If you have some, check that Levitate may read them: Settings → Health → Data Access → Levitate.")
    }

    func testWithoutHealthOnTheDeviceItCannotConnect() {
        let card = IntegrationCard(health(), appleHealth: .init(available: false, connectedHere: false, foundNothing: false))
        XCTAssertEqual(card.state, "Not available on this device")
        XCTAssertEqual(card.connect, .hidden)
    }

    func testDisconnectAsksAboutTheImportedActivities() {
        XCTAssertTrue(IntegrationCopy.asksToDeleteActivities("apple_health"))
        XCTAssertFalse(IntegrationCopy.asksToDeleteActivities("google_calendar"))
    }

    func testAnActivityFromHealthIsLabelledInHistory() throws {
        let json = """
        {"id":"a","sport":"cycling","name":"Outdoor Cycle","started_at":"2026-12-01T07:00:00Z","local_date":"2026-12-01",
         "duration_seconds":3600,"moving_seconds":null,"distance_meters":20000,"elevation_gain_meters":null,"notes":null,
         "source":"apple_health","external_id":"6F1D","external_url":null,"climbs":[]}
        """
        let activity = try JSONDecoder().decode(Activity.self, from: Data(json.utf8))
        XCTAssertEqual(activity.sourceName, "Apple Health")
        XCTAssertNil(activity.sourceLinkTitle)
        XCTAssertEqual(activity.sourceLabel, "Apple Health")
    }
}
