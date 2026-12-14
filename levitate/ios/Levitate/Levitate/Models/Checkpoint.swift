import Foundation
import AuthKit

/// A fixed-load AMRAP checkpoint (ADR 031 Task 13): one lift per slot, tested
/// every 6–8 weeks at a load held constant across checkpoints, so results
/// compare directly as reps achieved. Stored apart from ordinary sets.
struct AMRAPCheckpoint: Identifiable, Decodable, Equatable {
    let id: String
    let slot: String
    let movementName: String
    let load: Double
    let loadUnit: String
    let equipmentSetting: String
    let warmup: String
    let scheduledFor: String
    let status: String
    let performedAt: String?
    let reps: Int?
    let warnings: [String]
    let comparable: Bool

    enum CodingKeys: String, CodingKey {
        case id, slot, load, warmup, status, reps, warnings, comparable
        case movementName = "movement_name"
        case loadUnit = "load_unit"
        case equipmentSetting = "equipment_setting"
        case scheduledFor = "scheduled_for"
        case performedAt = "performed_at"
    }

    var scheduledDate: Date? { ServerDate.parse(scheduledFor) }
    var performedDate: Date? { performedAt.flatMap(ServerDate.parse) }

    /// "100 kg", the load exactly as fixed (never converted, so it reads the
    /// same at every checkpoint).
    var loadLabel: String { "\(Bodyweight.formatted(load)) \(loadUnit)" }
}

/// One slot's state from `GET /checkpoints`.
struct CheckpointSlot: Identifiable, Decodable, Equatable {
    let slot: String
    let scheduled: AMRAPCheckpoint?
    let history: [AMRAPCheckpoint]
    let nextEligibleAt: String?
    let dueAt: String?
    let offered: Bool

    var id: String { slot }

    enum CodingKeys: String, CodingKey {
        case slot, scheduled, history, offered
        case nextEligibleAt = "next_eligible_at"
        case dueAt = "due_at"
    }

    var nextEligibleDate: Date? { nextEligibleAt.flatMap(ServerDate.parse) }
    var dueDate: Date? { dueAt.flatMap(ServerDate.parse) }
    /// The protocol every later checkpoint in this slot inherits.
    var protocolSource: AMRAPCheckpoint? { history.first }
}

private let iso8601: ISO8601DateFormatter = {
    let f = ISO8601DateFormatter()
    f.formatOptions = [.withInternetDateTime]
    return f
}()

/// Schedules a checkpoint. Protocol fields are nil when the slot already has
/// one: the server copies it from the slot's previous checkpoint.
struct CheckpointScheduleRequest: Encodable {
    let slot: String
    let movementName: String?
    let load: Double?
    let loadUnit: String?
    let equipmentSetting: String?
    let warmup: String?
    let scheduledFor: Date

    enum CodingKeys: String, CodingKey {
        case slot, load, warmup
        case movementName = "movement_name"
        case loadUnit = "load_unit"
        case equipmentSetting = "equipment_setting"
        case scheduledFor = "scheduled_for"
    }

    func encode(to encoder: Encoder) throws {
        var c = encoder.container(keyedBy: CodingKeys.self)
        try c.encode(slot, forKey: .slot)
        try c.encodeIfPresent(movementName, forKey: .movementName)
        try c.encodeIfPresent(load, forKey: .load)
        try c.encodeIfPresent(loadUnit, forKey: .loadUnit)
        try c.encodeIfPresent(equipmentSetting, forKey: .equipmentSetting)
        try c.encodeIfPresent(warmup, forKey: .warmup)
        try c.encode(iso8601.string(from: scheduledFor), forKey: .scheduledFor)
    }
}

/// Records a checkpoint's reps with the user's answers to the protocol
/// questions; a false answer is an unmet condition the server warns about.
struct CheckpointResultRequest: Encodable {
    let reps: Int
    let performedAt: Date
    let localMinute: Int
    let firstExercise: Bool
    let sameWarmup: Bool
    let sameEquipmentSetting: Bool
    let volumeReduced: Bool
    let acknowledgeWarnings: Bool

    enum CodingKeys: String, CodingKey {
        case reps
        case performedAt = "performed_at"
        case localMinute = "local_minute"
        case firstExercise = "first_exercise"
        case sameWarmup = "same_warmup"
        case sameEquipmentSetting = "same_equipment_setting"
        case volumeReduced = "volume_reduced"
        case acknowledgeWarnings = "acknowledge_warnings"
    }

    func encode(to encoder: Encoder) throws {
        var c = encoder.container(keyedBy: CodingKeys.self)
        try c.encode(reps, forKey: .reps)
        try c.encode(iso8601.string(from: performedAt), forKey: .performedAt)
        try c.encode(localMinute, forKey: .localMinute)
        try c.encode(firstExercise, forKey: .firstExercise)
        try c.encode(sameWarmup, forKey: .sameWarmup)
        try c.encode(sameEquipmentSetting, forKey: .sameEquipmentSetting)
        try c.encode(volumeReduced, forKey: .volumeReduced)
        try c.encode(acknowledgeWarnings, forKey: .acknowledgeWarnings)
    }
}

/// Thrown when a result was not recorded because standardisation conditions
/// were unmet; the user may resend it acknowledged, as not comparable.
struct CheckpointConditionsNotMet: Error, Equatable {
    let warnings: [String]
}

enum Checkpoints {
    /// Days of reduced volume before a checkpoint (the protocol asks for 3–5).
    static let taperDays = 4

    static func slotTitle(_ slot: String) -> String {
        switch slot {
        case "lower": return "Lower body"
        case "upper_push": return "Upper push"
        case "upper_pull": return "Upper pull"
        default: return slot
        }
    }

    static func slotExample(_ slot: String) -> String {
        switch slot {
        case "lower": return "e.g. squat or leg press"
        case "upper_push": return "e.g. bench or overhead press"
        case "upper_pull": return "e.g. row or pull-up"
        default: return ""
        }
    }

    static func warningText(_ code: String) -> String {
        switch code {
        case "not_first_exercise": return "It wasn't the first working exercise of the session, so earlier work may have tired you."
        case "insufficient_rest": return "You trained these muscles within the last 48 hours."
        case "different_time_of_day": return "It's more than two hours from the time of day of your last checkpoint."
        case "different_warmup": return "The warm-up was different from the protocol's."
        case "different_equipment_setting": return "The equipment setting was different."
        case "no_volume_reduction": return "You didn't ease off volume for 3–5 days beforehand."
        default: return code
        }
    }

    /// Minutes after local midnight, which the server compares across
    /// checkpoints for "similar time of day".
    static func localMinute(_ date: Date, calendar: Calendar = .current) -> Int {
        let c = calendar.dateComponents([.hour, .minute], from: date)
        return (c.hour ?? 0) * 60 + (c.minute ?? 0)
    }

    /// The warnings in a 422 from `POST /checkpoints/{id}/result`, if that is
    /// what the error is.
    static func conditionsNotMet(from error: Error) -> CheckpointConditionsNotMet? {
        guard let apiError = error as? APIError,
              case .httpError(422, let body) = apiError,
              let json = try? JSONSerialization.jsonObject(with: Data(body.utf8)) as? [String: Any],
              let warnings = json["warnings"] as? [String], !warnings.isEmpty
        else { return nil }
        return CheckpointConditionsNotMet(warnings: warnings)
    }

    /// The default date for a new checkpoint: far enough out for the volume
    /// reduction, never before the slot is eligible, and at the previous
    /// checkpoint's time of day when there is one.
    static func defaultDate(for slot: CheckpointSlot, now: Date = Date(), calendar: Calendar = .current) -> Date {
        var date = calendar.date(byAdding: .day, value: taperDays + 1, to: now) ?? now
        if let eligible = slot.nextEligibleDate, eligible > date {
            date = eligible
        }
        let time = slot.protocolSource?.performedDate.map { calendar.dateComponents([.hour, .minute], from: $0) }
            ?? DateComponents(hour: 9, minute: 0)
        let day = calendar.startOfDay(for: date)
        let atTime = calendar.date(bySettingHour: time.hour ?? 9, minute: time.minute ?? 0, second: 0, of: day) ?? date
        if let eligible = slot.nextEligibleDate, atTime < eligible {
            return calendar.date(byAdding: .day, value: 1, to: atTime) ?? eligible
        }
        return atTime
    }

    /// The earliest date the scheduling sheet allows.
    static func earliestDate(for slot: CheckpointSlot, now: Date = Date()) -> Date {
        max(slot.nextEligibleDate ?? now, now)
    }
}

/// What Home reminds the user about, most urgent first.
enum CheckpointReminder: Equatable {
    /// A scheduled checkpoint is today, or its day has passed unrecorded.
    case due(AMRAPCheckpoint)
    /// A checkpoint is within the volume-reduction window.
    case taper(AMRAPCheckpoint)
    /// A slot with a previous checkpoint may be tested again.
    case offered(CheckpointSlot)

    /// @AppStorage key holding when the "offered" card was last dismissed, as
    /// seconds since 1970 (0 = never). It stays hidden for a week after.
    static let offerDismissedAtKey = "checkpointOfferDismissedAt"
    static let offerSnooze: TimeInterval = 7 * 24 * 60 * 60

    static func current(_ slots: [CheckpointSlot], offerDismissedAt: Date? = nil, now: Date = Date(), calendar: Calendar = .current) -> CheckpointReminder? {
        let scheduled = slots.compactMap(\.scheduled)
            .compactMap { c in c.scheduledDate.map { (c, $0) } }
            .sorted { $0.1 < $1.1 }
        let endOfToday = calendar.date(byAdding: .day, value: 1, to: calendar.startOfDay(for: now)) ?? now
        if let first = scheduled.first, first.1 < endOfToday {
            return .due(first.0)
        }
        let taperEnd = calendar.date(byAdding: .day, value: Checkpoints.taperDays + 1, to: calendar.startOfDay(for: now)) ?? now
        if let first = scheduled.first, first.1 < taperEnd {
            return .taper(first.0)
        }
        if let dismissed = offerDismissedAt, now.timeIntervalSince(dismissed) < offerSnooze {
            return nil
        }
        if let slot = slots.first(where: { $0.offered && !$0.history.isEmpty }) {
            return .offered(slot)
        }
        return nil
    }
}

/// Local reminders for a scheduled checkpoint: one when the volume reduction
/// should start and one an hour before the checkpoint itself.
enum CheckpointNotificationPlan {
    struct Item: Equatable {
        let identifier: String
        let date: Date
        let title: String
        let body: String
    }

    static func identifiers(for checkpointID: String) -> [String] {
        ["checkpoint-\(checkpointID)-taper", "checkpoint-\(checkpointID)-day"]
    }

    static func items(for checkpoint: AMRAPCheckpoint, now: Date = Date(), calendar: Calendar = .current) -> [Item] {
        guard let date = checkpoint.scheduledDate else { return [] }
        let ids = identifiers(for: checkpoint.id)
        var items: [Item] = []
        if let taperDay = calendar.date(byAdding: .day, value: -Checkpoints.taperDays, to: calendar.startOfDay(for: date)),
           let taper = calendar.date(bySettingHour: 9, minute: 0, second: 0, of: taperDay),
           taper > now, taper < date {
            items.append(Item(
                identifier: ids[0], date: taper,
                title: "Checkpoint coming up",
                body: "Your \(checkpoint.movementName) checkpoint is in \(Checkpoints.taperDays) days. Ease off training volume until then."
            ))
        }
        let reminder = date.addingTimeInterval(-60 * 60)
        if reminder > now {
            items.append(Item(
                identifier: ids[1], date: reminder,
                title: "Checkpoint today",
                body: "\(checkpoint.movementName): as many reps as you can at \(checkpoint.loadLabel). Make it your first exercise, after your usual warm-up."
            ))
        }
        return items
    }
}
