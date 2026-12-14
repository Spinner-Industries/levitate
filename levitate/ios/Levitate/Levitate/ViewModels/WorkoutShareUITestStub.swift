import AuthKit
import Foundation

/// Stands in for the workout-share API, and the Train tab's workout list,
/// when UI tests run with `--ui-testing-social` (see `SocialUITestStub`).
///
/// Bea Basic has "Bea's Leg Day" and Pat Pro "Pat's Push Day", and Pat has
/// already sent his to Bea with "Try this one!": signed in as Bea, the Train
/// inbox shows it. Accepting adds a copy to her Workouts, keeping the name
/// unless she already has a workout by it; the copy's origin is "shared", so
/// it cannot be sent on. A workout goes only to a mutual follow, as the API
/// requires (ADR 064). It also answers the workout detail, which the Send to
/// a Friend menu item needs.
///
/// Like the follow graph, shares and copies are saved in UserDefaults and kept
/// across a relaunch with `--ui-testing-social-keep`, so a test can send as one
/// persona and accept as another.
@MainActor
final class WorkoutShareUITestStub: WorkoutSendSource {
    static let shared = WorkoutShareUITestStub()

    static let beaWorkout = workout(id: "00000000-0000-0000-0000-0000000000b2", name: "Bea's Leg Day")
    static let patWorkout = workout(id: "00000000-0000-0000-0000-0000000000b3", name: "Pat's Push Day")
    /// Pat's share to Bea, pending at launch.
    static let seededShareID = UUID(uuidString: "00000000-0000-0000-0000-0000000000a1")!

    private struct State: Codable {
        var shares: [WorkoutShare]
        /// Each user's own workouts, by user id.
        var workouts: [UUID: [Workout]]
        /// The ids of copies made by accepting a share.
        var sharedCopies: [String] = []
    }

    private static let stateKey = "WorkoutShareUITestStub.state_v1"

    private var state: State

    init() {
        if ProcessInfo.processInfo.arguments.contains(SocialUITestStub.keepArgument),
           let data = UserDefaults.standard.data(forKey: Self.stateKey),
           let saved = try? JSONDecoder().decode(State.self, from: data) {
            state = saved
        } else {
            state = Self.seededState()
            save()
        }
    }

    static func workout(id: String, name: String) -> Workout {
        Workout(
            id: id, name: name, workoutType: "personalized", defaultSessionMode: "youLead",
            defaultRestDuration: 90, setupDuration: 0, editPermission: "full", notes: nil,
            sportId: nil, sportName: nil, exerciseCount: 4, rootId: id, version: 1,
            createdAt: "2026-01-01T00:00:00Z", updatedAt: "2026-01-01T00:00:00Z"
        )
    }

    private static func seededState() -> State {
        let bea = SocialUITestStub.personas[0], pat = SocialUITestStub.personas[1]
        let share = WorkoutShare(
            id: seededShareID, workoutID: patWorkout.id, workoutName: patWorkout.name,
            exerciseCount: patWorkout.exerciseCount, toUserID: bea.id, message: "Try this one!",
            status: "pending", createdAt: "2026-11-15T12:00:00Z",
            from: PostAuthor(id: pat.id, handle: pat.handle, displayName: pat.displayName,
                             avatarUpdatedAt: "2026-01-01T00:00:00Z")
        )
        return State(shares: [share], workouts: [bea.id: [beaWorkout], pat.id: [patWorkout]], sharedCopies: [])
    }

    private func save() {
        if let data = try? JSONEncoder().encode(state) {
            UserDefaults.standard.set(data, forKey: Self.stateKey)
        }
    }

    private var profile: UserProfile { SocialUITestStub.shared.signedInProfile }
    private var me: UUID { profile.id }

    private func notFound() -> APIError { APIError.httpError(404, "not found") }

    /// A workout's detail as `GET /workouts/{id}` returns it, with its
    /// author and origin, and no exercises (one under the together stub).
    func detail(id: String) -> WorkoutDetail? {
        for (owner, list) in state.workouts {
            guard let workout = list.first(where: { $0.id == id }) else { continue }
            return WorkoutDetail(
                id: workout.id, name: workout.name, workoutType: workout.workoutType,
                defaultSessionMode: workout.defaultSessionMode, defaultRestDuration: workout.defaultRestDuration,
                editPermission: workout.editPermission, notes: nil, sportId: nil, sportName: nil,
                setupDuration: workout.setupDuration, exerciseCount: 0, rootId: workout.rootId,
                version: workout.version, createdBy: owner.uuidString.lowercased(), sections: [],
                // The together stub starts a session from the detail, which
                // needs an exercise for its Start button.
                exercises: TogetherUITestStub.isEnabled ? [TogetherUITestStub.exercise(workoutID: workout.id)] : [],
                supersets: [], origin: state.sharedCopies.contains(id) ? "shared" : "user"
            )
        }
        return nil
    }

    /// The signed-in user's Train → Workouts.
    func library() -> MyWorkoutsLibrary {
        MyWorkoutsLibrary(personalized: state.workouts[me] ?? [], professional: [])
    }

    func send(workoutID: String, to userID: UUID, message: String?) async throws -> WorkoutShare {
        guard let workout = state.workouts.values.joined().first(where: { $0.id == workoutID }) else { throw notFound() }
        guard !state.sharedCopies.contains(workoutID) else {
            throw APIError.httpError(403, "a workout someone sent you cannot be sent on or published")
        }
        guard SocialUITestStub.shared.isMutual(me, userID) else {
            throw APIError.httpError(403, "workouts can only be sent to people who follow you and whom you follow")
        }
        if let pending = state.shares.first(where: {
            $0.workoutID == workoutID && $0.from.id == me && $0.toUserID == userID && $0.status == "pending"
        }) {
            return pending
        }
        let share = WorkoutShare(
            id: UUID(), workoutID: workoutID, workoutName: workout.name, exerciseCount: workout.exerciseCount,
            toUserID: userID, message: message, status: "pending",
            createdAt: ISO8601DateFormatter().string(from: .now),
            from: PostAuthor(id: me, handle: profile.handle, displayName: profile.displayName,
                             avatarUpdatedAt: profile.avatarUpdatedAt)
        )
        state.shares.append(share)
        save()
        return share
    }

    func inbox() async throws -> [WorkoutShare] {
        state.shares.filter { $0.toUserID == me && $0.status == "pending" }.reversed()
    }

    func accept(_ shareID: UUID) async throws -> Workout {
        guard let index = state.shares.firstIndex(where: { $0.id == shareID && $0.toUserID == me && $0.status == "pending" }) else {
            throw notFound()
        }
        let name = state.shares[index].workoutName
        let mine = state.workouts[me] ?? []
        let taken = { (candidate: String) in mine.contains { $0.name.caseInsensitiveCompare(candidate) == .orderedSame } }
        guard let copyName = [name, "Copy of \(name)"].first(where: { !taken($0) }) else {
            throw APIError.conflict("You already have a workout with that name in your routines.")
        }
        let copy = Self.workout(id: UUID().uuidString.lowercased(), name: copyName)
        state.workouts[me, default: []].insert(copy, at: 0)
        state.sharedCopies.append(copy.id)
        state.shares[index].status = "accepted"
        save()
        return copy
    }

    func dismiss(_ shareID: UUID) async throws {
        guard let index = state.shares.firstIndex(where: { $0.id == shareID && $0.toUserID == me && $0.status == "pending" }) else {
            throw notFound()
        }
        state.shares[index].status = "dismissed"
        save()
    }
}
