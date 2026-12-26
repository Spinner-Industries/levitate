import SwiftUI

/// The in-progress session, written after every change in Workout Mode and
/// App Leads so a crash, a force-quit or a flat battery loses nothing,
/// and read back by Resume on Home. Removed once the log is
/// saved, or on Cancel. It carries the whole session, so Resume needs no network.
struct WorkoutDraft: Codable {
    /// Bumped on any change to this shape; a draft from another version is
    /// discarded rather than decoded.
    static let currentVersion = 2

    /// `mode` values, as sent in a workout log's `session_mode`.
    static let youLead = "youLead"
    static let appLeads = "appLeads"

    /// The rest that was running, so Resume picks it up where it would be now.
    struct Rest: Codable, Equatable {
        /// The rest pane's id; nil for a rest not tied to one.
        var id: String?
        var endDate: Date
        /// The saved length, which −15 s / +15 s adjusts from.
        var planned: Int
        /// The ring's full length.
        var total: Int
    }

    /// Where App Leads was in the workout.
    struct GuidedPosition: Codable, Equatable {
        var slotIndex: Int
        var memberIndex: Int
        var round: Int
        var skippedSlotIDs: [String]
        var skippedSectionIDs: [String]
        /// On the right pass of a group run a side at a time.
        /// Optional so a draft saved before it still loads.
        var isRightPass: Bool? = nil
    }

    var version = WorkoutDraft.currentVersion
    var workout: Workout
    var sections: [WorkoutSection]
    /// The session's exercises other than those added during it.
    var plannedExercises: [WorkoutExercise]
    var supersets: [Superset]
    var scheduledWorkoutID: String?
    var scheduledWorkoutIDsByWorkoutID: [String: String] = [:]
    var mode: String
    var startedAt: Date
    var readiness: ReadinessCheckIn
    /// Exercises added during the session.
    var addedExercises: [WorkoutExercise]
    /// The option picked for each movement slot, by exercise id; an exercise
    /// doesn't encode its pick.
    var chosenExerciseIDs: [String: String] = [:]
    /// The option picked for each Choose one group, by group id.
    var selectedChoices: [String: String] = [:]
    /// Keyed by exercise id.
    var logs: [String: [LoggedSet]]
    var sessionNotes: String
    var exerciseNotes: [String: String]
    /// The −15 s / +15 s taps.
    var restAdjustments: SessionRestAdjustments
    /// Laterality and rest as the session started; the exercises carry the edits.
    var correctionBaseline: WorkoutExerciseCorrectionBaseline
    var rest: Rest?
    /// App Leads only.
    var guidedPosition: GuidedPosition?
    /// You Lead only: the Guided sections whose card was already shown, so a
    /// resumed session doesn't offer them again. Optional so a
    /// draft saved before it still loads.
    var guidedSectionsOffered: [String]?
    /// App Leads only: the together session it follows, so
    /// Resume rejoins the group. Nil once the user has left it.
    var togetherSessionID: String? = nil
    /// You Lead only: the logs a combined session already saved, by
    /// `WorkoutLogGroup.savedLogKey`, when Save failed partway through, so a
    /// retry after Resume doesn't post them again. Optional so a draft
    /// saved before it still loads.
    var savedLogs: [String: WorkoutLog]? = nil
    /// The setup countdowns, by rest id, that already ran, so a resumed
    /// session doesn't run it again. Optional so a draft saved before it
    /// still loads.
    var startedGroupSetups: [String]? = nil
    /// The sets whose left side a group run a side at a time logged and
    /// whose right is still to come. Optional so a draft saved
    /// before it still loads.
    var awaitingRightSetIDs: [String]? = nil
    /// You Lead only: the alternative picked under each exercise's name, by
    /// exercise id, so a resumed session logs under it (#152). Optional so a
    /// draft saved before it still loads.
    var selectedMovements: [String: String]? = nil

    var setsLogged: Int {
        logs.values.reduce(0) { $0 + $1.count }
    }

    /// The prompt card's line on Home, e.g. "Started 25 min ago · 2 sets logged".
    func progressSummary(now: Date) -> String {
        let sets: String
        switch setsLogged {
        case 0: sets = "No sets logged"
        case 1: sets = "1 set logged"
        default: sets = "\(setsLogged) sets logged"
        }
        return "\(Self.startedLabel(startedAt, now: now)) · \(sets)"
    }

    static func startedLabel(_ startedAt: Date, now: Date) -> String {
        let minutes = max(0, Int(now.timeIntervalSince(startedAt))) / 60
        switch minutes {
        case 0: return "Started just now"
        case ..<60: return "Started \(minutes) min ago"
        case ..<(24 * 60): return "Started \(minutes / 60) hr ago"
        default:
            let days = minutes / (24 * 60)
            return days == 1 ? "Started 1 day ago" : "Started \(days) days ago"
        }
    }

    /// The session clock on Resume: the time since it started.
    func elapsedSeconds(now: Date) -> Int {
        max(0, Int(now.timeIntervalSince(startedAt)))
    }

    /// Seconds left of the saved rest, or nil when it ran out while the app was away.
    func remainingRest(now: Date) -> Int? {
        guard let rest else { return nil }
        let remaining = rest.endDate.timeIntervalSince(now)
        return remaining > 0 ? Int(remaining.rounded(.up)) : nil
    }

    var restoredPlannedExercises: [WorkoutExercise] { restoringChoices(plannedExercises) }
    var restoredAddedExercises: [WorkoutExercise] { restoringChoices(addedExercises) }

    private func restoringChoices(_ exercises: [WorkoutExercise]) -> [WorkoutExercise] {
        exercises.map { exercise in
            var exercise = exercise
            exercise.chosenExerciseId = chosenExerciseIDs[exercise.id]
            return exercise
        }
    }

    static func chosenExerciseIDs(in exercises: [WorkoutExercise]) -> [String: String] {
        Dictionary(exercises.compactMap { exercise -> (String, String)? in
            exercise.chosenExerciseId.map { (exercise.id, $0) }
        }, uniquingKeysWith: { first, _ in first })
    }
}

/// A new session waiting on "Discard your unfinished workout?".
struct PendingSessionStart: Identifiable {
    let id = UUID()
    let start: () -> Void

    /// Runs `start` at once when no draft is saved; otherwise returns it to be
    /// confirmed first.
    static func gate(store: WorkoutDraftStore = .shared, _ start: @escaping () -> Void) -> PendingSessionStart? {
        guard store.load() != nil else {
            start()
            return nil
        }
        return PendingSessionStart(start: start)
    }

    func discardAndStart(store: WorkoutDraftStore = .shared) {
        store.remove()
        start()
    }
}

extension View {
    /// Asks before a new session replaces the unfinished one.
    func unfinishedWorkoutPrompt(_ pending: Binding<PendingSessionStart?>) -> some View {
        confirmationDialog(
            "Discard your unfinished workout?",
            isPresented: Binding(get: { pending.wrappedValue != nil }, set: { if !$0 { pending.wrappedValue = nil } }),
            titleVisibility: .visible,
            presenting: pending.wrappedValue
        ) { start in
            Button("Discard and Start", role: .destructive) { start.discardAndStart() }
            Button("Keep It", role: .cancel) {}
        } message: { _ in
            Text("Starting a new workout throws away the sets logged in the unfinished one. To keep them, resume it from Home.")
        }
    }
}

/// Where the draft lives: one file in the documents directory.
struct WorkoutDraftStore {
    static let shared = WorkoutDraftStore(fileURL: FileManager.default
        .urls(for: .documentDirectory, in: .userDomainMask).first?
        .appendingPathComponent("workout-draft.json"))

    /// Posted when a draft is first written or is removed, not on every change
    /// to it: a workout started, or was finished or cancelled.
    static let presenceDidChange = Notification.Name("WorkoutDraftStore.presenceDidChange")

    let fileURL: URL?

    private struct Header: Decodable {
        let version: Int
    }

    /// Sorted keys, so the same session always encodes to the same bytes and
    /// the views can skip a write when nothing changed.
    static func encode(_ draft: WorkoutDraft) -> Data? {
        let encoder = JSONEncoder()
        encoder.outputFormatting = .sortedKeys
        return try? encoder.encode(draft)
    }

    func save(_ draft: WorkoutDraft) {
        guard let data = Self.encode(draft) else { return }
        write(data)
    }

    /// Writes an encoded draft atomically, so a kill mid-write leaves the last one whole.
    func write(_ data: Data) {
        guard let fileURL else { return }
        let isNew = !FileManager.default.fileExists(atPath: fileURL.path)
        do {
            try FileManager.default.createDirectory(at: fileURL.deletingLastPathComponent(),
                                                    withIntermediateDirectories: true)
            try data.write(to: fileURL, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
            if isNew { NotificationCenter.default.post(name: Self.presenceDidChange, object: nil) }
        } catch {
            // The session is still in memory; the next change tries again.
        }
    }

    /// The saved draft, or nil. A draft that can't be read, or was written by
    /// another schema version, is deleted so it is never offered again.
    func load() -> WorkoutDraft? {
        guard let fileURL, let data = try? Data(contentsOf: fileURL) else { return nil }
        let decoder = JSONDecoder()
        guard let header = try? decoder.decode(Header.self, from: data),
              header.version == WorkoutDraft.currentVersion,
              let draft = try? decoder.decode(WorkoutDraft.self, from: data) else {
            remove()
            return nil
        }
        return draft
    }

    func remove() {
        guard let fileURL else { return }
        let existed = FileManager.default.fileExists(atPath: fileURL.path)
        try? FileManager.default.removeItem(at: fileURL)
        if let ownerURL { try? FileManager.default.removeItem(at: ownerURL) }
        if existed { NotificationCenter.default.post(name: Self.presenceDidChange, object: nil) }
    }

    /// Who signed out with the draft unsaved, so an expired token doesn't cost
    /// them the session. Only written while signed out.
    private var ownerURL: URL? {
        fileURL?.deletingLastPathComponent().appendingPathComponent("workout-draft-owner")
    }

    /// Keeps the draft for `userID` to resume on signing back in. With no
    /// known user it can't be kept for anyone, so it is removed.
    func holdForSignedOutUser(_ userID: UUID?) {
        guard let fileURL, let ownerURL,
              FileManager.default.fileExists(atPath: fileURL.path) else { return }
        guard let userID else {
            remove()
            return
        }
        do {
            try Data(userID.uuidString.utf8).write(to: ownerURL, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
        } catch {
            remove()
        }
    }

    /// Called once `userID` has signed in, before Home can offer the draft:
    /// a draft held for another account is removed, never offered to this one.
    func release(to userID: UUID) {
        guard let ownerURL, let owner = try? String(contentsOf: ownerURL, encoding: .utf8) else { return }
        if owner == userID.uuidString {
            try? FileManager.default.removeItem(at: ownerURL)
        } else {
            remove()
        }
    }
}
