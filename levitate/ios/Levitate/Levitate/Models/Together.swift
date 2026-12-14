import AuthKit
import Foundation

// MARK: - Workout together (ADR 063, #2675)

/// One step of the flat list the host's client builds from the workout and
/// posts with the session: what to show, the rest after it, and for a timed
/// step how long the work lasts. The server runs the clock off this list and
/// knows nothing else about the workout.
struct TogetherStep: Codable, Equatable, Sendable {
    var label: String
    var restSeconds: Int
    var workSeconds: Int?

    enum CodingKeys: String, CodingKey {
        case label
        case restSeconds = "rest_seconds"
        case workSeconds = "work_seconds"
    }
}

/// A person in a together session.
struct TogetherParticipant: Codable, Equatable, Sendable, Identifiable {
    var user: PostAuthor
    /// "invited", "joined", "left" or "finished".
    var status: String
    var isHost: Bool
    /// Whether they have logged (or skipped) the current step (#2676).
    var loggedStep: Bool? = nil

    var id: UUID { user.id }

    enum CodingKeys: String, CodingKey {
        case user, status
        case isHost = "is_host"
        case loggedStep = "logged_step"
    }
}

/// `GET /together/{id}`, and each event on its stream: the session's state
/// document. `myWorkoutID` is the workout the signed-in user runs in it. The
/// clock (#2676): the step, its phase and when the phase ends on the server's
/// clock, which `serverNow` lets a phone translate to its own.
struct TogetherSession: Codable, Equatable, Sendable, Identifiable {
    var id: UUID
    var hostUserID: UUID
    var code: String
    var workoutID: String
    var workoutName: String
    /// "lobby", "active", "finished" or "abandoned".
    var status: String
    var stepIndex: Int
    var version: Int
    var myWorkoutID: String?
    var participants: [TogetherParticipant]
    /// "work" or "rest".
    var phase: String? = nil
    var phaseEndsAt: String? = nil
    var phaseTotalSeconds: Int? = nil
    var pausedRemainingSeconds: Int? = nil
    var pausedAt: String? = nil
    var serverNow: String? = nil
    /// The last 20 set events, newest first (#2677).
    var recentSets: [TogetherSetEvent]? = nil

    enum CodingKeys: String, CodingKey {
        case id, code, status, version, participants, phase
        case hostUserID = "host_user_id"
        case workoutID = "workout_id"
        case workoutName = "workout_name"
        case stepIndex = "step_index"
        case myWorkoutID = "my_workout_id"
        case phaseEndsAt = "phase_ends_at"
        case phaseTotalSeconds = "phase_total_seconds"
        case pausedRemainingSeconds = "paused_remaining_seconds"
        case pausedAt = "paused_at"
        case serverNow = "server_now"
        case recentSets = "recent_sets"
    }

    /// Everyone who has joined, the host first.
    var joined: [TogetherParticipant] {
        participants.filter { $0.status == "joined" }.sorted { $0.isHost && !$1.isHost }
    }

    /// Invited and not yet answered.
    var invited: [TogetherParticipant] {
        participants.filter { $0.status == "invited" }
    }

    var isLive: Bool { status == "lobby" || status == "active" }
}

/// `POST /together/join` and `POST /together/{id}/join`: the session and the
/// workout the joiner runs in it (their own copy).
struct TogetherJoinResult: Codable, Equatable, Sendable {
    var workoutID: String
    var session: TogetherSession

    enum CodingKeys: String, CodingKey {
        case session
        case workoutID = "workout_id"
    }
}

/// `GET /together/invites`: a session the user is invited to and can join.
struct TogetherInvite: Codable, Equatable, Sendable, Identifiable {
    var sessionID: UUID
    var code: String
    var status: String
    var workoutName: String
    var host: PostAuthor
    var participantCount: Int

    var id: UUID { sessionID }

    enum CodingKeys: String, CodingKey {
        case code, status, host
        case sessionID = "session_id"
        case workoutName = "workout_name"
        case participantCount = "participant_count"
    }

    /// The Home banner's line: "Pat Pro invited you to Push Day".
    var headline: String { "\(host.name) invited you to \(workoutName)" }
}

/// How the user got to a session: a code typed or linked, or an invite.
enum TogetherJoinTarget: Identifiable, Hashable {
    case code(String)
    case session(UUID)

    var id: String {
        switch self {
        case .code(let code): "code-\(code)"
        case .session(let id): "session-\(id)"
        }
    }
}

/// A session's join code: six characters without 0, O, 1 or I, as the API
/// issues them (`db.newTogetherCode`).
enum TogetherCode {
    static let length = 6
    private static let alphabet = Set("ABCDEFGHJKLMNPQRSTUVWXYZ23456789")

    /// The code as the API stores it — upper-cased, without spaces or dashes —
    /// or nil when `raw` cannot be one.
    static func normalize(_ raw: String) -> String? {
        let code = raw.uppercased().filter { !$0.isWhitespace && $0 != "-" }
        guard code.count == length, code.allSatisfy(alphabet.contains) else { return nil }
        return code
    }

    /// `https://<host>/t/<code>`, which the web join page and the app both
    /// answer; the lobby's QR holds it.
    static func url(for code: String, host: String = WebHost.current) -> URL {
        WebHost.url("/t/\(code)", host: host)
    }

    /// The code in a join link, or nil for any other URL.
    static func code(from url: URL, hosts: Set<String> = WebHost.linkHosts) -> String? {
        guard url.scheme == "https", let host = url.host?.lowercased(), hosts.contains(host) else { return nil }
        let parts = url.pathComponents.filter { $0 != "/" }
        guard parts.count == 2, parts[0] == "t" else { return nil }
        return normalize(parts[1])
    }
}

/// The flat step list the host posts with a session, built from the same
/// slots App Leads runs (`WorkoutSlot.build`): one step per set of a single
/// exercise, one per member per round of a superset (per member side, in a
/// group run a side at a time), and one per round of a
/// Choose one group, a group with a setup time starting with a "Set up" step.
/// A timed exercise's step carries its target time.
enum TogetherSteps {
    /// The API's limits on a step.
    static let maxSteps = 500
    static let maxLabelLength = 200
    static let maxSeconds = 3600

    static func build(_ detail: WorkoutDetail) -> [TogetherStep] {
        let slots = WorkoutSlot.build(exercises: detail.exercises, supersets: detail.supersets, sections: detail.sections)
        return Array(walk(slots, defaultRest: detail.defaultRestDuration).map(\.step).prefix(maxSteps))
    }

    /// Where each step is in `slots`, in the same order `build` lists them, so
    /// App Leads can go to the step the session is on (#2676). The slots must
    /// be built as `build` builds them, as App Leads' are.
    static func positions(_ slots: [WorkoutSlot]) -> [TogetherStepPosition] {
        Array(walk(slots, defaultRest: 0).map(\.position).prefix(maxSteps))
    }

    private static func walk(_ slots: [WorkoutSlot], defaultRest: Int) -> [(step: TogetherStep, position: TogetherStepPosition)] {
        var steps: [(step: TogetherStep, position: TogetherStepPosition)] = []
        for (slotIndex, slot) in slots.enumerated() {
            switch slot {
            case .single(let exercise):
                let count = setCount(exercise)
                for n in 1...count {
                    steps.append((step("\(exercise.displayName) · Set \(n)",
                                       rest: exercise.restDuration ?? defaultRest, work: exercise.timedTarget),
                                  TogetherStepPosition(slotIndex: slotIndex, memberIndex: 0, round: 1)))
                }
            case .superset(let group, let members):
                guard !members.isEmpty else { continue }
                steps += setupStep(group, slotIndex: slotIndex)
                // In the group's own order (#3288): a side at a time, a
                // member's left and right are steps of their own.
                let order = GroupSideOrder.steps(group, members: members)
                for groupStep in order {
                    let member = members[groupStep.memberIndex]
                    let rest = GroupSideOrder.rest(after: groupStep, in: order) == .betweenExercises
                        ? group.restBetweenExercisesSec : group.restAfterRoundSec
                    let side = groupStep.side.title.map { " · \($0)" } ?? ""
                    steps.append((step("\(member.displayName) · Round \(groupStep.round)\(side)", rest: rest,
                                       work: member.timedTarget),
                                  TogetherStepPosition(slotIndex: slotIndex, memberIndex: groupStep.memberIndex,
                                                       round: groupStep.round, side: groupStep.side)))
                }
            case .choice(let group, let options):
                guard !options.isEmpty else { continue }
                steps += setupStep(group, slotIndex: slotIndex)
                for round in 1...max(1, group.rounds) {
                    steps.append((step("\(group.displayName) · Set \(round)", rest: group.restAfterRoundSec, work: nil),
                                  TogetherStepPosition(slotIndex: slotIndex, memberIndex: 0, round: round)))
                }
            }
        }
        return steps
    }

    /// A group's setup time (#3285) as the step before its first: a
    /// one-second work phase nobody logs, so the session's clock moves it
    /// straight into the setup countdown as the step's rest. None at 0.
    private static func setupStep(_ group: Superset, slotIndex: Int) -> [(step: TogetherStep, position: TogetherStepPosition)] {
        guard group.setupSec > 0 else { return [] }
        return [(step("\(group.displayName) · \(GroupSetup.title)", rest: group.setupSec, work: 1),
                 TogetherStepPosition(slotIndex: slotIndex, memberIndex: 0, round: 1))]
    }

    /// Sets as App Leads counts them: the per-set rows when there are any,
    /// else the suggested sets, and at least one.
    static func setCount(_ exercise: WorkoutExercise) -> Int {
        if let rows = exercise.sets, !rows.isEmpty { return rows.count }
        return max(1, exercise.suggestedSets ?? 1)
    }

    private static func step(_ label: String, rest: Int, work: Int?) -> TogetherStep {
        TogetherStep(label: String(label.prefix(maxLabelLength)),
                     restSeconds: min(max(0, rest), maxSeconds),
                     workSeconds: work.map { min(max(1, $0), maxSeconds) })
    }
}

/// Why a together request didn't go through, as a sentence.
enum TogetherRules {
    static func failureMessage(for error: Error) -> String {
        if case .conflict(let reason)? = error as? APIError, !reason.isEmpty {
            let sentence = reason.prefix(1).uppercased() + reason.dropFirst()
            return sentence.hasSuffix(".") ? sentence : sentence + "."
        }
        if case .httpError(404, _)? = error as? APIError {
            return "That session isn't available. Check the code and try again."
        }
        return WorkoutShareRules.failureMessage(for: error)
    }
}

/// Where a together step is in App Leads' slots.
struct TogetherStepPosition: Equatable, Sendable {
    var slotIndex: Int
    var memberIndex: Int
    var round: Int
    /// The member's side, in a group running a side at a time (#3288).
    var side: GroupSideOrder.Side = .both
}

// MARK: - The shared clock (#2676)

/// The phone's view of the server's clock. A state document carries
/// `server_now`; the difference from when it arrived is the offset, and a
/// phase end on the server's clock is that much earlier on the phone's. The
/// request's travel time is left in: it is a fraction of a second on the
/// same connection everyone uses.
enum TogetherClock {
    /// Server time minus phone time.
    static func offset(serverNow: Date, receivedAt: Date) -> TimeInterval {
        serverNow.timeIntervalSince(receivedAt)
    }

    /// A moment on the server's clock, on the phone's.
    static func local(_ serverDate: Date, offset: TimeInterval) -> Date {
        serverDate.addingTimeInterval(-offset)
    }

    /// Whole seconds left until `end`, rounded up, never below zero.
    static func remaining(until end: Date, now: Date) -> Int {
        max(0, Int(end.timeIntervalSince(now).rounded(.up)))
    }
}

/// What App Leads shows for a session's state document.
enum TogetherPhase: Equatable {
    /// Not started.
    case lobby
    /// Working on `step`; a timed step's work ends at `endsAt` (phone time).
    case work(step: Int, endsAt: Date?)
    /// Resting after `step` until `endsAt` (phone time), of `total` seconds.
    case rest(step: Int, endsAt: Date, total: Int)
    /// Paused by the host; `remaining` is a timed phase's time left.
    case paused(step: Int, resting: Bool, remaining: Int?, total: Int?)
    case finished
    /// Abandoned: nothing more will happen.
    case ended

    static func of(_ session: TogetherSession, offset: TimeInterval) -> TogetherPhase {
        switch session.status {
        case "lobby": return .lobby
        case "finished": return .finished
        case "active": break
        default: return .ended
        }
        let resting = session.phase == "rest"
        if session.pausedAt != nil {
            return .paused(step: session.stepIndex, resting: resting,
                           remaining: session.pausedRemainingSeconds, total: session.phaseTotalSeconds)
        }
        let endsAt = session.phaseEndsAt.flatMap(ServerDate.parse).map { TogetherClock.local($0, offset: offset) }
        if resting, let endsAt {
            return .rest(step: session.stepIndex, endsAt: endsAt, total: session.phaseTotalSeconds ?? 0)
        }
        return .work(step: session.stepIndex, endsAt: endsAt)
    }
}

/// The strip under a logged set: everyone in the session, checked once they
/// have logged the step.
struct TogetherStripEntry: Equatable, Identifiable {
    var user: PostAuthor
    var logged: Bool

    var id: UUID { user.id }

    /// "Pat Pro, waiting" or "Pat Pro, logged", for VoiceOver and UI tests.
    var accessibilityLabel: String { "\(user.name), \(logged ? "logged" : "waiting")" }

    static func entries(_ session: TogetherSession) -> [TogetherStripEntry] {
        session.joined.map { TogetherStripEntry(user: $0.user, logged: $0.loggedStep ?? false) }
    }
}

/// Whether a phone follows the group (#2676). A participant who leaves, or
/// whose phone loses both the stream and polling for 20 seconds, trains solo
/// on: the session on the phone is an ordinary App Leads session, its logs
/// and draft intact. A dropped phone can rejoin once it hears from the
/// server again; one that left cannot.
enum TogetherLink: Equatable {
    case following
    case dropped
    case left

    var isFollowing: Bool { self == .following }

    /// The connection was lost: a phone following the group drops.
    func losingConnection() -> TogetherLink { self == .following ? .dropped : self }

    /// Rejoin: only a dropped phone that hears from the server again.
    func rejoining(connected: Bool) -> TogetherLink { self == .dropped && connected ? .following : self }

    /// Leave ends the participant's part for good.
    func leaving() -> TogetherLink { .left }

    /// The session id the draft keeps, so a relaunch rejoins: not after Leave.
    func draftSessionID(_ id: UUID) -> String? { self == .left ? nil : id.uuidString.lowercased() }
}

/// One Server-Sent Events stream's lines, as `GET /together/{id}/events`
/// writes them: an event is `data:` lines ended by a blank line; a line
/// starting with ":" is a heartbeat.
struct TogetherEventParser {
    enum Event: Equatable {
        case state(Data)
        case heartbeat
    }

    private var data: [String] = []

    /// Feeds one line (without its newline); answers an event once one ends.
    mutating func feed(_ line: String) -> Event? {
        if line.isEmpty {
            guard !data.isEmpty else { return nil }
            defer { data = [] }
            return .state(Data(data.joined(separator: "\n").utf8))
        }
        if line.hasPrefix(":") { return .heartbeat }
        if line.hasPrefix("data:") {
            data.append(String(line.dropFirst(5)).trimmingCharacters(in: .whitespaces))
        }
        return nil
    }
}

/// A set posted to the session as it is logged (#2676).
struct TogetherSetBody: Encodable, Equatable {
    var stepIndex: Int
    var exerciseName: String?
    var weight: Double?
    var weightUnit: String?
    var reps: Int?
    var isPR: Bool
    var skipped: Bool

    enum CodingKeys: String, CodingKey {
        case weight, reps, skipped
        case stepIndex = "step_index"
        case exerciseName = "exercise_name"
        case weightUnit = "weight_unit"
        case isPR = "is_pr"
    }

    /// The user's set as they logged it, for the session's current step:
    /// the exercise they actually did — the option picked for a slot, the
    /// one chosen in a Choose one group — whatever the step was built from,
    /// so a swap keeps the step (#2677).
    static func forLog(_ set: LoggedSet, exercise: WorkoutExercise, session: TogetherSession, isPR: Bool) -> TogetherSetBody {
        from(set, exerciseName: set.chosenName ?? exercise.displayName, stepIndex: session.stepIndex, isPR: isPR)
    }

    /// Skipping the step: nobody waits on the user (#2677).
    static func skip(stepIndex: Int) -> TogetherSetBody {
        TogetherSetBody(stepIndex: stepIndex, exerciseName: nil, weight: nil, weightUnit: nil, reps: nil,
                        isPR: false, skipped: true)
    }

    /// The set as the session reads it: the exercise's name, and a weight
    /// only in a unit the API takes.
    static func from(_ set: LoggedSet, exerciseName: String, stepIndex: Int, isPR: Bool) -> TogetherSetBody {
        let unit = set.weightUnit == "kg" || set.weightUnit == "lb" ? set.weightUnit : nil
        return TogetherSetBody(stepIndex: stepIndex, exerciseName: String(exerciseName.prefix(TogetherSteps.maxLabelLength)),
                               weight: unit == nil ? nil : set.weight, weightUnit: set.weight == nil ? nil : unit,
                               reps: set.reps, isPR: isPR, skipped: false)
    }
}

// MARK: - Partner sets (#2677)

/// A set someone logged in the session, as the state document carries it,
/// with who has fist-bumped it.
struct TogetherSetEvent: Codable, Equatable, Sendable, Identifiable {
    var id: UUID
    var userID: UUID
    var stepIndex: Int
    var exerciseName: String?
    var weight: Double?
    var weightUnit: String?
    var reps: Int?
    var isPR: Bool
    var skipped: Bool
    var createdAt: String
    var bumpedBy: [UUID]

    enum CodingKeys: String, CodingKey {
        case id, weight, reps, skipped
        case userID = "user_id"
        case stepIndex = "step_index"
        case exerciseName = "exercise_name"
        case weightUnit = "weight_unit"
        case isPR = "is_pr"
        case createdAt = "created_at"
        case bumpedBy = "bumped_by"
    }
}

/// How App Leads shows set events (#2677).
enum TogetherSetLines {
    /// "185 lb", "82.5 kg": the weight in the unit it was logged in.
    static func weightText(_ weight: Double, unit: String) -> String {
        let number = weight.rounded() == weight ? String(Int(weight)) : String(format: "%.1f", weight)
        return "\(number) \(unit)"
    }

    /// What was done: "185 lb × 8", "8 reps", "185 lb", "skipped", or the
    /// exercise's name for a set with neither.
    static func detail(_ event: TogetherSetEvent) -> String {
        if event.skipped { return "skipped" }
        let weight = event.weight.map { weightText($0, unit: event.weightUnit ?? "lb") }
        switch (weight, event.reps) {
        case (let weight?, let reps?): return "\(weight) × \(reps)"
        case (let weight?, nil): return weight
        case (nil, let reps?): return reps == 1 ? "1 rep" : "\(reps) reps"
        case (nil, nil): return event.exerciseName ?? "logged"
        }
    }

    /// The first name someone goes by: their display name's first word, else
    /// their handle.
    static func firstName(_ author: PostAuthor) -> String {
        if let first = author.displayName?.split(separator: " ").first { return String(first) }
        return author.name
    }

    /// "Sam · 185 lb × 8".
    static func line(_ event: TogetherSetEvent, in session: TogetherSession) -> String {
        let who = session.participants.first { $0.id == event.userID }.map { firstName($0.user) } ?? "Someone"
        return "\(who) · \(detail(event))"
    }

    /// Others' sets on `step`, newest first.
    static func partnerSets(_ session: TogetherSession, ownID: UUID?, step: Int) -> [TogetherSetEvent] {
        (session.recentSets ?? []).filter { $0.userID != ownID && $0.stepIndex == step }
    }

    /// How many fist bumps the user's own sets have: when it grows, someone
    /// just bumped one.
    static func ownBumpCount(_ session: TogetherSession, ownID: UUID?) -> Int {
        (session.recentSets ?? []).filter { $0.userID == ownID }.reduce(0) { $0 + $1.bumpedBy.count }
    }

    /// Who bumped the user's latest set on `step`, by first name.
    static func ownBumpers(_ session: TogetherSession, ownID: UUID?, step: Int) -> [String] {
        guard let mine = (session.recentSets ?? []).first(where: { $0.userID == ownID && $0.stepIndex == step }) else { return [] }
        return mine.bumpedBy.compactMap { id in session.participants.first { $0.id == id }.map { firstName($0.user) } }
    }

    /// Partners' record sets not yet celebrated, oldest first.
    static func newRecords(_ session: TogetherSession, ownID: UUID?, seen: Set<UUID>) -> [TogetherSetEvent] {
        (session.recentSets ?? []).filter { $0.isPR && $0.userID != ownID && !seen.contains($0.id) }.reversed()
    }

    /// The shared record moment: "Sam set a record on Bench Press".
    static func recordText(_ event: TogetherSetEvent, in session: TogetherSession) -> String {
        let who = session.participants.first { $0.id == event.userID }.map { firstName($0.user) } ?? "Someone"
        guard let exercise = event.exerciseName, !exercise.isEmpty else { return "\(who) set a record" }
        return "\(who) set a record on \(exercise)"
    }
}

// MARK: - Finishing together (#2678)

/// The "with …" line on a post and the share card.
enum TrainedWith {
    /// The most people named before the rest are counted.
    static let named = 3

    /// "with Sam", "with Sam and Bea", "with Sam, Bea and Cody",
    /// "with Sam, Bea and 2 others"; nil for nobody.
    static func line(_ names: [String]) -> String? {
        guard !names.isEmpty else { return nil }
        if names.count == 1 { return "with \(names[0])" }
        if names.count <= named {
            return "with \(names.dropLast().joined(separator: ", ")) and \(names[names.count - 1])"
        }
        let others = names.count - (named - 1)
        return "with \(names.prefix(named - 1).joined(separator: ", ")) and \(others) others"
    }

    /// A post names people by handle, as profiles are found: "@sam", else
    /// the display name.
    static func handle(_ author: PostAuthor) -> String {
        author.handle.map { "@\($0)" } ?? author.displayName ?? "Someone"
    }
}

/// One person's session on the finish screen, from the log they saved.
struct TogetherSummaryEntry: Codable, Equatable, Sendable, Identifiable {
    var user: PostAuthor
    var status: String
    var workoutLogID: String?
    var durationSeconds: Int?
    var setCount: Int
    var volumeLb: Double
    var volumeKg: Double
    var prCount: Int

    var id: UUID { user.id }

    enum CodingKeys: String, CodingKey {
        case user, status
        case workoutLogID = "workout_log_id"
        case durationSeconds = "duration_seconds"
        case setCount = "set_count"
        case volumeLb = "volume_lb"
        case volumeKg = "volume_kg"
        case prCount = "pr_count"
    }

    /// Whether they have saved their log yet.
    var hasLog: Bool { workoutLogID != nil }

    /// "45 min · 7,200 lb · 12 sets · 2 records", or what is still to come.
    func detail(weightUnit: String) -> String {
        guard hasLog else { return status == "left" ? "Left early" : "Still training" }
        var parts: [String] = []
        if let durationSeconds, durationSeconds > 0 { parts.append(PostFormat.durationText(durationSeconds)) }
        let volume = weightUnit == "kg" ? volumeKg : volumeLb
        if volume > 0 {
            parts.append("\(Int(volume.rounded()).formatted(.number.locale(Locale(identifier: "en_US")))) \(weightUnit == "kg" ? "kg" : "lb")")
        }
        parts.append(setCount == 1 ? "1 set" : "\(setCount) sets")
        if prCount > 0 { parts.append(prCount == 1 ? "1 record" : "\(prCount) records") }
        return parts.joined(separator: " · ")
    }
}

/// `GET /together/{id}/summary`: the group's finish screen.
struct TogetherSummary: Codable, Equatable, Sendable {
    var sessionID: UUID
    var workoutName: String
    var status: String
    var participants: [TogetherSummaryEntry]

    enum CodingKeys: String, CodingKey {
        case status, participants
        case sessionID = "session_id"
        case workoutName = "workout_name"
    }

    /// The others in it, by first name, for the share card.
    func partnerNames(excluding ownID: UUID?) -> [String] {
        participants.filter { $0.id != ownID }.map { TogetherSetLines.firstName($0.user) }
    }

    /// Someone is still to save a log, so the summary is worth reading again.
    var isWaiting: Bool { participants.contains { !$0.hasLog && $0.status == "joined" } }
}
