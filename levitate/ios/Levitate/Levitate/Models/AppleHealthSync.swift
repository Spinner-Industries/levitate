import Foundation
import HealthKit
import Observation
import AuthKit

/// One page of what changed in Health since an anchor: the workouts added
/// (or changed) in the window, the ids deleted, how many changes Health
/// returned in all (a full page means there may be more), and the anchor to
/// read on from.
nonisolated struct AppleHealthPage: Sendable {
    let samples: [AppleHealthSample]
    let deleted: [UUID]
    let count: Int
    let anchor: Data
}

/// What the sync needs from HealthKit, so it can be tested without it.
@MainActor
protocol AppleHealthReading: AnyObject {
    /// Asks for read access to workouts and their distance. HealthKit never
    /// says whether it was given.
    func requestAccess() async throws
    /// Up to `limit` changes to workouts starting from `start` on, since
    /// `anchor` (nil: from the beginning).
    func changes(since anchor: Data?, from start: Date, limit: Int) async throws -> AppleHealthPage
    /// Calls `onChange` whenever Health's workouts change, waking the app in
    /// the background (hourly at most) to do so.
    func observe(_ onChange: @escaping @MainActor @Sendable () async -> Void)
    func stopObserving()
}

/// Imports the workouts in Apple Health as activities. Connecting asks for
/// read access and reads the last 90 days; after that each sync reads on from
/// the anchor Health gave the last one, a page of 200 changes at a time, and
/// sends each page to the API before keeping its anchor, so a failed upload
/// is read again next time rather than lost. Workouts Levitate wrote are
/// skipped. One sync runs at a time: one asked for meanwhile makes the
/// running sync go round once more. The state is this device's and this
/// account's; signing out forgets it.
@MainActor
@Observable
final class AppleHealthSync {
    static let shared = AppleHealthSync(
        health: HealthKitWorkouts(), defaults: .standard, available: HKHealthStore.isHealthDataAvailable()
    ) { batch in
        try await APIClient.shared.importAppleHealth(batch)
    }

    static let window: TimeInterval = 90 * 86400
    static let pageSize = AppleHealthBatch.maxItems
    /// A sync stops after this many pages and goes on next time.
    static let maxPages = 50

    /// What is kept on disk.
    private struct Stored: Codable, Equatable {
        var connected = false
        /// The start of the 90 days read on connecting; later syncs keep it,
        /// so Health's anchor always belongs to the same query.
        var windowStart: Date?
        var anchor: Data?
        /// Whether any sync has found a workout.
        var foundAny = false
    }

    private static let defaultsKey = "appleHealthSync"

    private let health: AppleHealthReading
    private let defaults: UserDefaults
    private let upload: @MainActor (AppleHealthBatch) async throws -> AppleHealthImportResult
    private let now: () -> Date
    private let timeZone: TimeZone
    private let available: Bool
    private var stored: Stored
    private(set) var isSyncing = false
    @ObservationIgnored private var again = false
    /// Bumped by `forget`, so a sync still running then keeps nothing.
    @ObservationIgnored private var generation = 0

    init(health: AppleHealthReading, defaults: UserDefaults, available: Bool = true, now: @escaping () -> Date = Date.init,
         timeZone: TimeZone = .current, upload: @escaping @MainActor (AppleHealthBatch) async throws -> AppleHealthImportResult) {
        self.health = health
        self.defaults = defaults
        self.available = available
        self.now = now
        self.timeZone = timeZone
        self.upload = upload
        stored = defaults.data(forKey: Self.defaultsKey).flatMap { try? JSONDecoder().decode(Stored.self, from: $0) } ?? Stored()
    }

    var status: AppleHealthStatus {
        AppleHealthStatus(available: available, connectedHere: stored.connected,
                          foundNothing: stored.connected && stored.anchor != nil && !stored.foundAny)
    }

    /// Asks for access, then syncs. Connecting again (access asked for once
    /// more, which Health shows only if there is something new to allow)
    /// syncs on from where the last left off.
    func connect() async throws {
        try await health.requestAccess()
        if !stored.connected {
            stored = Stored(connected: true, windowStart: now().addingTimeInterval(-Self.window))
            persist()
        }
        startObserving()
        try await sync()
    }

    /// At launch: listen for Health's changes again, if connected.
    func resumeObserving() {
        if stored.connected { startObserving() }
    }

    /// On returning to the foreground and from Health's observer.
    func syncIfConnected() async {
        try? await sync()
    }

    /// Reads and sends what changed in Health. With a sync already running it
    /// returns at once, and the running one goes round again when done.
    func sync() async throws {
        guard stored.connected else { return }
        if isSyncing {
            again = true
            return
        }
        isSyncing = true
        defer {
            isSyncing = false
            again = false
        }
        repeat {
            again = false
            try await syncOnce()
        } while again
    }

    /// Forgets this device's connection: on disconnecting and on signing
    /// out. A sync still running keeps nothing.
    func forget() {
        generation += 1
        health.stopObserving()
        stored = Stored()
        persist()
    }

    private func startObserving() {
        health.observe { [weak self] in
            await self?.syncIfConnected()
        }
    }

    private func syncOnce() async throws {
        // Forgotten while a sync ran, a pass it goes round for would read
        // 90 days afresh and reconnect the account.
        guard stored.connected else { return }
        let started = generation
        let start = stored.windowStart ?? now().addingTimeInterval(-Self.window)
        for _ in 0..<Self.maxPages {
            let page = try await health.changes(since: stored.anchor, from: start, limit: Self.pageSize)
            guard started == generation else { return }
            let workouts = page.samples
                .filter { !AppleHealthMapping.isFromLevitate(bundleID: $0.sourceBundleID) }
                .map { AppleHealthUpload($0, timeZone: timeZone) }
            for batch in AppleHealthBatch.batches(workouts: workouts, deleted: page.deleted.map(AppleHealthUpload.healthID)) {
                _ = try await upload(batch)
                guard started == generation else { return }
            }
            stored.anchor = page.anchor
            if !workouts.isEmpty { stored.foundAny = true }
            persist()
            if page.count < Self.pageSize { return }
        }
    }

    private func persist() {
        defaults.set(try? JSONEncoder().encode(stored), forKey: Self.defaultsKey)
    }
}

/// AppleHealthReading over HealthKit: an `HKAnchoredObjectQuery` over
/// workouts, and an `HKObserverQuery` with hourly background delivery.
final class HealthKitWorkouts: AppleHealthReading {
    private let store = HKHealthStore()
    private var observer: HKObserverQuery?

    /// The distances a workout's statistics may carry, the first it has
    /// being its distance.
    private nonisolated static let distanceTypes: [HKQuantityType] = [
        HKQuantityType(.distanceCycling), HKQuantityType(.distanceWalkingRunning), HKQuantityType(.distanceSwimming),
        HKQuantityType(.distanceRowing), HKQuantityType(.distancePaddleSports), HKQuantityType(.distanceDownhillSnowSports),
        HKQuantityType(.distanceCrossCountrySkiing), HKQuantityType(.distanceSkatingSports), HKQuantityType(.distanceWheelchair),
    ]

    func requestAccess() async throws {
        var read: Set<HKObjectType> = [HKObjectType.workoutType()]
        read.formUnion(Self.distanceTypes.map { $0 as HKObjectType })
        try await store.requestAuthorization(toShare: [], read: read)
    }

    func changes(since anchor: Data?, from start: Date, limit: Int) async throws -> AppleHealthPage {
        let queryAnchor = anchor.flatMap { try? NSKeyedUnarchiver.unarchivedObject(ofClass: HKQueryAnchor.self, from: $0) }
        let predicate = HKQuery.predicateForSamples(withStart: start, end: nil, options: [])
        return try await withCheckedThrowingContinuation { continuation in
            let query = HKAnchoredObjectQuery(type: HKObjectType.workoutType(), predicate: predicate, anchor: queryAnchor,
                                              limit: limit) { @Sendable _, samples, deleted, newAnchor, error in
                if let error {
                    continuation.resume(throwing: error)
                    return
                }
                do {
                    let data = try newAnchor.map { try NSKeyedArchiver.archivedData(withRootObject: $0, requiringSecureCoding: true) }
                    let workouts = (samples ?? []).compactMap { $0 as? HKWorkout }.map(Self.sample)
                    let deletedIDs = (deleted ?? []).map(\.uuid)
                    continuation.resume(returning: AppleHealthPage(
                        samples: workouts, deleted: deletedIDs, count: (samples?.count ?? 0) + deletedIDs.count,
                        anchor: data ?? anchor ?? Data()
                    ))
                } catch {
                    continuation.resume(throwing: error)
                }
            }
            store.execute(query)
        }
    }

    func observe(_ onChange: @escaping @MainActor @Sendable () async -> Void) {
        guard observer == nil else { return }
        let query = HKObserverQuery(sampleType: HKObjectType.workoutType(), predicate: nil) { @Sendable _, completion, error in
            guard error == nil else {
                completion()
                return
            }
            Task { @MainActor in
                await onChange()
                completion()
            }
        }
        observer = query
        store.execute(query)
        store.enableBackgroundDelivery(for: HKObjectType.workoutType(), frequency: .hourly) { _, _ in }
    }

    func stopObserving() {
        if let observer { store.stop(observer) }
        observer = nil
        store.disableBackgroundDelivery(for: HKObjectType.workoutType()) { _, _ in }
    }

    private nonisolated static func sample(_ workout: HKWorkout) -> AppleHealthSample {
        let distance = distanceTypes.lazy
            .compactMap { workout.statistics(for: $0)?.sumQuantity()?.doubleValue(for: .meter()) }
            .first
        let elevation = (workout.metadata?[HKMetadataKeyElevationAscended] as? HKQuantity)?.doubleValue(for: .meter())
        return AppleHealthSample(
            id: workout.uuid, activityType: workout.workoutActivityType,
            isIndoor: workout.metadata?[HKMetadataKeyIndoorWorkout] as? Bool,
            start: workout.startDate, end: workout.endDate, durationSeconds: workout.duration,
            distanceMeters: distance, elevationAscendedMeters: elevation,
            sourceBundleID: workout.sourceRevision.source.bundleIdentifier
        )
    }
}
