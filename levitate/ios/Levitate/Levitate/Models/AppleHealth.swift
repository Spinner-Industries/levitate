import Foundation
import HealthKit
import AuthKit

/// A workout as Health has it, read out of its `HKWorkout` so the rest of
/// the import never touches HealthKit's objects. `durationSeconds` is the
/// workout's own (without pauses); `start` to `end` is its span.
nonisolated struct AppleHealthSample: Equatable, Sendable {
    let id: UUID
    let activityType: HKWorkoutActivityType
    /// Health's indoor flag, when the workout has one.
    let isIndoor: Bool?
    let start: Date
    let end: Date
    let durationSeconds: Double
    let distanceMeters: Double?
    let elevationAscendedMeters: Double?
    /// The app that wrote it to Health.
    let sourceBundleID: String
}

/// How Health's activity types become activities: the sport each maps to,
/// and the name Apple's Fitness app gives it.
nonisolated enum AppleHealthMapping {
    /// Every activity type, its sport and its name. A type HealthKit adds
    /// later is `other`, named "Workout".
    private static let table: [(type: HKWorkoutActivityType, sport: String, name: String)] = [
        (.americanFootball, "football", "American Football"),
        (.archery, "other", "Archery"),
        (.australianFootball, "football", "Australian Football"),
        (.badminton, "other", "Badminton"),
        (.baseball, "other", "Baseball"),
        (.basketball, "basketball", "Basketball"),
        (.bowling, "other", "Bowling"),
        (.boxing, "martial_arts", "Boxing"),
        (.climbing, "climbing", "Climbing"),
        (.cricket, "other", "Cricket"),
        (.crossTraining, "crossfit", "Cross Training"),
        (.curling, "other", "Curling"),
        (.cycling, "cycling", "Cycle"),
        (.elliptical, "other", "Elliptical"),
        (.equestrianSports, "other", "Equestrian Sports"),
        (.fencing, "other", "Fencing"),
        (.fishing, "other", "Fishing"),
        (.functionalStrengthTraining, "weightlifting", "Functional Strength Training"),
        (.golf, "golf", "Golf"),
        (.gymnastics, "other", "Gymnastics"),
        (.handball, "other", "Handball"),
        (.hiking, "hiking", "Hike"),
        (.hockey, "other", "Hockey"),
        (.hunting, "other", "Hunting"),
        (.lacrosse, "other", "Lacrosse"),
        (.martialArts, "martial_arts", "Martial Arts"),
        (.mindAndBody, "yoga", "Mind and Body"),
        (.paddleSports, "rowing", "Paddling"),
        (.play, "other", "Play"),
        (.preparationAndRecovery, "other", "Preparation and Recovery"),
        (.racquetball, "other", "Racquetball"),
        (.rowing, "rowing", "Rower"),
        (.rugby, "other", "Rugby"),
        (.running, "running", "Run"),
        (.sailing, "other", "Sailing"),
        (.skatingSports, "other", "Skating"),
        (.snowSports, "skiing", "Snow Sports"),
        (.soccer, "soccer", "Soccer"),
        (.softball, "other", "Softball"),
        (.squash, "other", "Squash"),
        (.stairClimbing, "other", "Stair Climbing"),
        (.surfingSports, "surfing", "Surfing"),
        (.swimming, "swimming", "Swim"),
        (.tableTennis, "other", "Table Tennis"),
        (.tennis, "tennis", "Tennis"),
        (.trackAndField, "running", "Track and Field"),
        (.traditionalStrengthTraining, "weightlifting", "Traditional Strength Training"),
        (.volleyball, "other", "Volleyball"),
        (.walking, "walking", "Walk"),
        (.waterFitness, "swimming", "Water Fitness"),
        (.waterPolo, "other", "Water Polo"),
        (.waterSports, "other", "Water Sports"),
        (.wrestling, "martial_arts", "Wrestling"),
        (.yoga, "yoga", "Yoga"),
        (.barre, "pilates", "Barre"),
        (.coreTraining, "weightlifting", "Core Training"),
        (.crossCountrySkiing, "skiing", "Cross Country Skiing"),
        (.downhillSkiing, "skiing", "Downhill Skiing"),
        (.flexibility, "yoga", "Flexibility"),
        (.highIntensityIntervalTraining, "crossfit", "High Intensity Interval Training"),
        (.jumpRope, "other", "Jump Rope"),
        (.kickboxing, "martial_arts", "Kickboxing"),
        (.pilates, "pilates", "Pilates"),
        (.snowboarding, "snowboarding", "Snowboarding"),
        (.stairs, "other", "Stairs"),
        (.stepTraining, "other", "Step Training"),
        (.wheelchairWalkPace, "walking", "Wheelchair Walk Pace"),
        (.wheelchairRunPace, "running", "Wheelchair Run Pace"),
        (.taiChi, "martial_arts", "Tai Chi"),
        (.mixedCardio, "other", "Mixed Cardio"),
        (.handCycling, "cycling", "Hand Cycling"),
        (.discSports, "other", "Disc Sports"),
        (.fitnessGaming, "other", "Fitness Gaming"),
        (.cardioDance, "other", "Cardio Dance"),
        (.socialDance, "other", "Social Dance"),
        (.pickleball, "other", "Pickleball"),
        (.cooldown, "other", "Cooldown"),
        (.swimBikeRun, "triathlon", "Multisport"),
        (.transition, "other", "Transition"),
        (.underwaterDiving, "other", "Underwater Diving"),
        (.other, "other", "Workout"),
    ]

    private static let byType = Dictionary(uniqueKeysWithValues: table.map { ($0.type, (sport: $0.sport, name: $0.name)) })

    /// The types Fitness names "Indoor …" or "Outdoor …".
    private static let indoorOrOutdoor: Set<HKWorkoutActivityType> = [.cycling, .running, .walking]

    static var allTypes: [HKWorkoutActivityType] { table.map(\.type) }

    static func sport(for type: HKWorkoutActivityType) -> String {
        byType[type]?.sport ?? "other"
    }

    /// "Outdoor Cycle", "Indoor Run", "Hike". A cycle, run or walk without an
    /// indoor flag is outdoor, as Fitness has it.
    static func name(for type: HKWorkoutActivityType, indoor: Bool?) -> String {
        let name = byType[type]?.name ?? "Workout"
        guard indoorOrOutdoor.contains(type) else { return name }
        return (indoor == true ? "Indoor " : "Outdoor ") + name
    }

    /// Levitate's bundle id, which every build (staging, a watch app) starts
    /// with.
    static let levitateBundleID = "ScotSpinner.Levitate"

    /// Whether a workout was written to Health by Levitate itself: never
    /// imported, so writing to Health can't loop back as an activity.
    static func isFromLevitate(bundleID: String) -> Bool {
        bundleID == levitateBundleID || bundleID.hasPrefix(levitateBundleID + ".")
    }
}

/// One workout as `POST /activities/import/apple-health` takes it, its
/// `external_id` the HealthKit UUID. `local_date` is the day it started in
/// the device's time zone.
nonisolated struct AppleHealthUpload: Encodable, Equatable, Sendable {
    let externalID: String
    let sport: String
    let name: String
    let startedAt: Date
    let endedAt: Date
    let localDate: String
    let durationSeconds: Int
    let distanceMeters: Double?
    let elevationGainMeters: Double?

    init(_ sample: AppleHealthSample, timeZone: TimeZone) {
        externalID = AppleHealthUpload.healthID(sample.id)
        sport = AppleHealthMapping.sport(for: sample.activityType)
        name = AppleHealthMapping.name(for: sample.activityType, indoor: sample.isIndoor)
        startedAt = sample.start
        endedAt = sample.end
        localDate = APIClient.localDate(sample.start, timeZone: timeZone)
        durationSeconds = Int(sample.durationSeconds.rounded())
        distanceMeters = sample.distanceMeters
        elevationGainMeters = sample.elevationAscendedMeters
    }

    /// How a HealthKit UUID is sent, as a workout's id and as a deleted one.
    static func healthID(_ id: UUID) -> String {
        id.uuidString
    }

    private enum CodingKeys: String, CodingKey {
        case sport, name
        case externalID = "external_id"
        case startedAt = "started_at"
        case endedAt = "ended_at"
        case localDate = "local_date"
        case durationSeconds = "duration_seconds"
        case distanceMeters = "distance_meters"
        case elevationGainMeters = "elevation_gain_meters"
    }

    private static let timestamp: ISO8601DateFormatter = {
        let f = ISO8601DateFormatter()
        f.formatOptions = [.withInternetDateTime]
        return f
    }()

    func encode(to encoder: Encoder) throws {
        var c = encoder.container(keyedBy: CodingKeys.self)
        try c.encode(externalID, forKey: .externalID)
        try c.encode(sport, forKey: .sport)
        try c.encode(name, forKey: .name)
        try c.encode(Self.timestamp.string(from: startedAt), forKey: .startedAt)
        try c.encode(Self.timestamp.string(from: endedAt), forKey: .endedAt)
        try c.encode(localDate, forKey: .localDate)
        try c.encode(durationSeconds, forKey: .durationSeconds)
        try c.encodeIfPresent(distanceMeters, forKey: .distanceMeters)
        try c.encodeIfPresent(elevationGainMeters, forKey: .elevationGainMeters)
    }
}

/// The body of `POST /activities/import/apple-health`: at most 200
/// workouts and 200 deleted ids.
nonisolated struct AppleHealthBatch: Encodable, Equatable, Sendable {
    let workouts: [AppleHealthUpload]
    let deleted: [String]

    static let maxItems = 200

    /// The changes cut into batches the API takes, in order. Nothing changed
    /// is one empty batch, which still records the sync.
    static func batches(workouts: [AppleHealthUpload], deleted: [String]) -> [AppleHealthBatch] {
        let count = max(1, (max(workouts.count, deleted.count) + maxItems - 1) / maxItems)
        return (0..<count).map { i in
            let range = (i * maxItems)..<((i + 1) * maxItems)
            return AppleHealthBatch(workouts: Array(workouts[range.clamped(to: workouts.indices)]),
                                    deleted: Array(deleted[range.clamped(to: deleted.indices)]))
        }
    }
}

/// What the API did with a batch.
nonisolated struct AppleHealthImportResult: Decodable, Equatable, Sendable {
    let imported: Int
    let updated: Int
    let skippedDuplicate: Int
    let skippedDeleted: Int
    let removed: Int

    enum CodingKeys: String, CodingKey {
        case imported, updated, removed
        case skippedDuplicate = "skipped_duplicate"
        case skippedDeleted = "skipped_deleted"
    }
}

/// This device's side of Apple Health, which Integrations' row shows beside
/// the API's: whether Health exists here, whether this device is connected,
/// and whether its syncs have found no workouts at all (HealthKit never says
/// whether read access was denied, so that is the only sign).
struct AppleHealthStatus: Equatable {
    var available = true
    var connectedHere = false
    var foundNothing = false
}
