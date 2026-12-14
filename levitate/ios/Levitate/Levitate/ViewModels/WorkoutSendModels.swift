import AuthKit
import Combine
import Foundation

/// 'Send to a Friend' on a workout (#2567): pick one of the people the user
/// follows or who follows them, add a message, send.
@MainActor
final class SendWorkoutModel: ObservableObject {
    enum State: Equatable {
        case loading
        case loaded
        case failed
    }

    /// Follow lists are read this many at a time.
    static let pageSize = 50

    @Published private(set) var state: State = .loading
    @Published private(set) var connections: [PublicProfile] = []
    @Published var query = ""
    @Published var recipient: PublicProfile?
    @Published var message = ""
    @Published private(set) var isSending = false
    /// Why the last send didn't go through; the sheet stays so the user can
    /// try again.
    @Published private(set) var failure: String?
    /// Set once the workout is sent: the sheet then says to whom.
    @Published private(set) var sentTo: PublicProfile?

    let workoutID: String
    private let ownID: UUID
    private let social: SocialSource
    private let shares: WorkoutSendSource

    init(workoutID: String, ownID: UUID,
         social: SocialSource = SocialSources.current, shares: WorkoutSendSource = WorkoutSendSources.current) {
        self.workoutID = workoutID
        self.ownID = ownID
        self.social = social
        self.shares = shares
    }

    var results: [PublicProfile] { WorkoutShareRules.matching(connections, query: query) }

    var messageTooLong: Bool {
        (WorkoutShareRules.message(message)?.count ?? 0) > WorkoutShareRules.messageMaxLength
    }

    var canSend: Bool { recipient != nil && !isSending && !messageTooLong }

    func load() async {
        do {
            async let following = allPages(.following)
            async let followers = allPages(.followers)
            connections = try await WorkoutShareRules.connections(following: following, followers: followers)
            state = .loaded
        } catch {
            if connections.isEmpty { state = .failed }
        }
    }

    private func allPages(_ kind: FollowListKind) async throws -> [PublicProfile] {
        var users: [PublicProfile] = []
        while true {
            let page = try await social.page(kind, of: ownID, limit: Self.pageSize, offset: users.count)
            users += page.users
            if page.users.isEmpty || users.count >= page.total { return users }
        }
    }

    /// Picks `person`, or clears the pick when they are already picked.
    func toggle(_ person: PublicProfile) {
        recipient = recipient?.id == person.id ? nil : person
        failure = nil
    }

    func send() async {
        guard let recipient, canSend else { return }
        isSending = true
        defer { isSending = false }
        failure = nil
        do {
            _ = try await shares.send(workoutID: workoutID, to: recipient.id, message: WorkoutShareRules.message(message))
            sentTo = recipient
            await PushNotifications.shared.askAfterSocialAction()
        } catch {
            failure = "Couldn't send: \(WorkoutShareRules.failureMessage(for: error))"
        }
    }
}

/// The Train tab's inbox banner (#2567): workouts friends sent, each accepted
/// into the user's routines or dismissed.
@MainActor
final class ShareInboxModel: ObservableObject {
    @Published private(set) var shares: [WorkoutShare] = []
    /// Shares with an accept or dismiss under way; their buttons are off.
    @Published private(set) var busy: Set<UUID> = []
    @Published var failure: String?

    private let source: WorkoutSendSource

    init(source: WorkoutSendSource = WorkoutSendSources.current) {
        self.source = source
    }

    /// A failed load keeps what was shown: the banner is a nudge, not a screen.
    func load() async {
        if let shares = try? await source.inbox() {
            self.shares = shares
        }
    }

    /// Copies the share's workout into the user's routines and answers the
    /// copy; nil when it didn't go through, with `failure` saying why. A share
    /// that is gone (404) leaves the banner.
    func accept(_ share: WorkoutShare) async -> Workout? {
        guard busy.insert(share.id).inserted else { return nil }
        defer { busy.remove(share.id) }
        failure = nil
        do {
            let workout = try await source.accept(share.id)
            shares.removeAll { $0.id == share.id }
            return workout
        } catch {
            if case .httpError(404, _)? = error as? APIError {
                shares.removeAll { $0.id == share.id }
            }
            failure = "Couldn't add \(share.workoutName): \(WorkoutShareRules.failureMessage(for: error))"
            return nil
        }
    }

    func dismiss(_ share: WorkoutShare) async {
        guard busy.insert(share.id).inserted else { return }
        defer { busy.remove(share.id) }
        failure = nil
        do {
            try await source.dismiss(share.id)
            shares.removeAll { $0.id == share.id }
        } catch {
            if case .httpError(404, _)? = error as? APIError {
                shares.removeAll { $0.id == share.id }
                return
            }
            failure = "Couldn't dismiss \(share.workoutName): \(WorkoutShareRules.failureMessage(for: error))"
        }
    }
}
