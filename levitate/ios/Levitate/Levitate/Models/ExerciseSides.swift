import AuthKit
import Foundation

/// The sides a user does an exercise on, chosen during a session. As in the
/// catalog, an exercise is its name and implement: a barbell and a dumbbell
/// "Bicep Curl" each have their own. The types are "" for an exercise with none.
struct ExerciseSides: Codable, Equatable {
    let exerciseName: String
    let resistanceType: String
    let weightType: String
    let laterality: Laterality

    enum CodingKeys: String, CodingKey {
        case laterality
        case exerciseName   = "exercise_name"
        case resistanceType = "resistance_type"
        case weightType     = "weight_type"
    }

    init(exerciseName: String, resistanceType: String?, weightType: String?, laterality: Laterality) {
        self.exerciseName = exerciseName.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        self.resistanceType = resistanceType ?? ""
        self.weightType = weightType ?? ""
        self.laterality = laterality
    }

    init(exercise: WorkoutExercise, laterality: Laterality) {
        self.init(exerciseName: exercise.exerciseName, resistanceType: exercise.resistanceType,
                  weightType: exercise.weightType, laterality: laterality)
    }

    /// What tells one exercise from another.
    var key: String { [exerciseName, resistanceType, weightType].joined(separator: "|") }
}

/// The user's choices of sides, so an exercise they changed in one session
/// starts that way in the next, whichever workout it is in. They are kept on
/// disk, so a session starts with them at once and offline, and sent to the
/// API, so they follow the account. A choice that couldn't be sent stays
/// marked and is sent on the next change or refresh. They belong to one
/// account and are cleared whenever the token in use changes.
@MainActor
final class ExerciseSidesStore {
    static let shared = ExerciseSidesStore(
        // A UI test starts with no choices, and leaves none for the next.
        fileURL: ProcessInfo.processInfo.arguments.contains("--ui-testing") ? nil : FileManager.default
            .urls(for: .applicationSupportDirectory, in: .userDomainMask).first?
            .appendingPathComponent("exercise-sides.json"),
        fetch: { try await APIClient.shared.fetchExerciseSides() },
        send: { try await APIClient.shared.setExerciseSides($0) }
    )

    private struct Saved: Codable {
        var choices: [String: ExerciseSides] = [:]
        var unsent: Set<String> = []
    }

    private let fileURL: URL?
    private let fetch: () async throws -> [ExerciseSides]
    private let send: (ExerciseSides) async throws -> Void
    private var saved: Saved
    /// Bumped by every local change, so a list fetched before one never replaces it.
    private var revision = 0
    private var isSending = false

    init(fileURL: URL?,
         fetch: @escaping () async throws -> [ExerciseSides],
         send: @escaping (ExerciseSides) async throws -> Void) {
        self.fileURL = fileURL
        self.fetch = fetch
        self.send = send
        saved = fileURL.flatMap { try? Data(contentsOf: $0) }
            .flatMap { try? JSONDecoder().decode(Saved.self, from: $0) } ?? Saved()
    }

    /// `exercise` on the sides the user chose for it, if any. One the workout
    /// pins to its left or right side keeps it: a plan that lists each side
    /// apart must not end up with the same side twice.
    func applied(to exercise: WorkoutExercise) -> WorkoutExercise {
        guard !exercise.needsSlotPick, !exercise.laterality.isSingleSide,
              let choice = saved.choices[ExerciseSides(exercise: exercise, laterality: .bilateral).key]
        else { return exercise }
        var copy = exercise
        copy.laterality = choice.laterality
        return copy
    }

    /// Saves the sides chosen for `exercise` in a session, replacing any earlier choice.
    func choose(_ laterality: Laterality, for exercise: WorkoutExercise) {
        let choice = ExerciseSides(exercise: exercise, laterality: laterality)
        saved.choices[choice.key] = choice
        saved.unsent.insert(choice.key)
        revision += 1
        persist()
        Task { await sendUnsent() }
    }

    /// An edit to a workout's own sides is newer than a choice made before it,
    /// so it replaces one; with none saved, the workout says it already. A
    /// side pinned in one workout is that workout's alone.
    func planEdited(to laterality: Laterality, for exercise: WorkoutExercise) {
        guard !laterality.isSingleSide,
              saved.choices[ExerciseSides(exercise: exercise, laterality: laterality).key] != nil else { return }
        choose(laterality, for: exercise)
    }

    /// Sends what is waiting, then takes the account's list.
    func refresh() async {
        await sendUnsent()
        let before = revision
        guard let list = try? await fetch(), revision == before else { return }
        let waiting = saved.choices.filter { saved.unsent.contains($0.key) }
        saved.choices = Dictionary(list.map { ($0.key, $0) }, uniquingKeysWith: { _, last in last })
            .merging(waiting) { _, local in local }
        persist()
    }

    /// Sends the waiting choices one at a time, so quick taps on the same
    /// exercise arrive in order and the last one wins.
    func sendUnsent() async {
        guard !isSending else { return }
        isSending = true
        defer { isSending = false }
        while let key = saved.unsent.first {
            guard let choice = saved.choices[key] else {
                saved.unsent.remove(key)
                continue
            }
            do {
                try await send(choice)
            } catch APIError.httpError(400, _) {
                // Refused: sending it again can't help.
            } catch {
                return
            }
            // Changed again while it was sending: send the newer one.
            if saved.choices[key] == choice { saved.unsent.remove(key) }
            persist()
        }
    }

    func removeAll() {
        saved = Saved()
        revision += 1
        if let fileURL { try? FileManager.default.removeItem(at: fileURL) }
    }

    private func persist() {
        guard let fileURL else { return }
        try? FileManager.default.createDirectory(at: fileURL.deletingLastPathComponent(), withIntermediateDirectories: true)
        try? JSONEncoder().encode(saved).write(
            to: fileURL, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
    }
}
