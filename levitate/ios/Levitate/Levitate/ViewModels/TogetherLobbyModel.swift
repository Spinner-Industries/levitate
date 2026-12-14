import AuthKit
import Combine
import Foundation

/// A together session's lobby (ADR 063, #2675), for the host or a joiner.
/// The host's lobby opens the session from a workout, posting its flat step
/// list; a joiner's joins by code or invite. Both read the session every two
/// seconds until it runs, then open App Leads on the participant's own copy
/// of the workout. Joining a session that is already running opens it at
/// once.
@MainActor
final class TogetherLobbyModel: ObservableObject {
    enum Role {
        /// Hosting a session on this workout.
        case host(WorkoutDetail)
        case join(TogetherJoinTarget)
    }

    enum State: Equatable {
        case connecting
        case lobby
        case failed(String)
    }

    /// How often the lobby reads the session.
    static let pollInterval: Duration = .seconds(2)

    @Published private(set) var state: State = .connecting
    @Published private(set) var session: TogetherSession?
    @Published private(set) var isStarting = false
    /// Why the last invite or Start didn't go through; the lobby stays.
    @Published private(set) var failure: String?
    /// The participant's own workout, ready for App Leads, once the session runs.
    @Published var launch: WorkoutSessionLaunch?

    let role: Role
    private let source: TogetherSource
    /// The workout this user runs: the host's own, or the joiner's copy.
    private var workoutID: String?

    init(role: Role, source: TogetherSource = TogetherSources.current) {
        self.role = role
        self.source = source
    }

    var isHost: Bool {
        if case .host = role { return true }
        return false
    }

    /// The QR's link: the web join page, or the app when it is installed.
    var joinURL: URL? { session.map { TogetherCode.url(for: $0.code) } }

    /// The host can start once the lobby is open; the others wait for them.
    var canStart: Bool { isHost && session?.status == "lobby" && !isStarting }

    func connect() async {
        guard state != .lobby else { return }
        state = .connecting
        do {
            switch role {
            case .host(let detail):
                let steps = TogetherSteps.build(detail)
                session = try await source.create(workoutID: detail.id, steps: steps, invites: [])
                workoutID = detail.id
            case .join(let target):
                let result = try await source.join(target)
                session = result.session
                workoutID = result.workoutID
            }
            state = .lobby
            await openRunIfActive()
        } catch {
            state = .failed(TogetherRules.failureMessage(for: error))
        }
    }

    /// Reads the session every two seconds while the lobby shows.
    func poll() async {
        while !Task.isCancelled, launch == nil {
            try? await Task.sleep(for: Self.pollInterval)
            guard !Task.isCancelled else { return }
            await refresh()
        }
    }

    func refresh() async {
        guard let id = session?.id, let latest = try? await source.session(id) else { return }
        session = latest
        if !latest.isLive {
            state = .failed("This session has ended.")
            return
        }
        await openRunIfActive()
    }

    func invite(_ userIDs: [UUID]) async {
        guard let id = session?.id, !userIDs.isEmpty else { return }
        failure = nil
        do {
            session = try await source.invite(id, userIDs: userIDs)
        } catch {
            failure = "Couldn't invite: \(TogetherRules.failureMessage(for: error))"
        }
    }

    func start() async {
        guard let id = session?.id, canStart else { return }
        isStarting = true
        defer { isStarting = false }
        failure = nil
        do {
            session = try await source.start(id)
            await openRunIfActive()
        } catch {
            failure = "Couldn't start: \(TogetherRules.failureMessage(for: error))"
        }
    }

    /// Leaving is best effort: the lobby closes either way.
    func leave() async {
        guard let id = session?.id, launch == nil else { return }
        try? await source.leave(id)
    }

    private func openRunIfActive() async {
        guard launch == nil, session?.status == "active" else { return }
        do {
            let detail: WorkoutDetail
            if case .host(let hosted) = role {
                detail = hosted
            } else {
                guard let id = workoutID ?? session?.myWorkoutID else { return }
                detail = try await source.workoutDetail(id: id)
            }
            launch = .single(detail, mode: "appLeads")
        } catch {
            failure = "Couldn't open your workout: \(TogetherRules.failureMessage(for: error))"
        }
    }
}

/// The host's friend picker: mutual follows, as an invite requires (ADR
/// 064), less anyone already in the session.
@MainActor
final class TogetherFriendPickerModel: ObservableObject {
    @Published private(set) var friends: [PublicProfile] = []
    @Published private(set) var isLoading = true
    @Published var selected: Set<UUID> = []

    private let ownID: UUID
    private let excluded: Set<UUID>
    private let social: SocialSource

    init(ownID: UUID, excluded: Set<UUID>, social: SocialSource = SocialSources.current) {
        self.ownID = ownID
        self.excluded = excluded
        self.social = social
    }

    func load() async {
        defer { isLoading = false }
        do {
            async let following = allPages(.following)
            async let followers = allPages(.followers)
            friends = try await WorkoutShareRules.connections(following: following, followers: followers)
                .filter { !excluded.contains($0.id) }
        } catch {
            friends = []
        }
    }

    private func allPages(_ kind: FollowListKind) async throws -> [PublicProfile] {
        var users: [PublicProfile] = []
        while true {
            let page = try await social.page(kind, of: ownID, limit: SendWorkoutModel.pageSize, offset: users.count)
            users += page.users
            if page.users.isEmpty || users.count >= page.total { return users }
        }
    }

    func toggle(_ person: PublicProfile) {
        if selected.contains(person.id) {
            selected.remove(person.id)
        } else {
            selected.insert(person.id)
        }
    }
}

/// The Home banner (#2675): together sessions the user was invited to, for
/// anyone who missed the push.
@MainActor
final class TogetherInvitesModel: ObservableObject {
    @Published private(set) var invites: [TogetherInvite] = []

    private let source: TogetherSource

    init(source: TogetherSource = TogetherSources.current) {
        self.source = source
    }

    /// A failed load keeps what was shown: the banner is a nudge, not a screen.
    func load() async {
        if let invites = try? await source.invites() {
            self.invites = invites
        }
    }
}
