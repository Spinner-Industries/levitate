import AuthKit
import Combine
import Foundation

/// Another user's profile (#2550): the profile, its Follow button, and the
/// block and report actions.
@MainActor
final class UserProfileModel: ObservableObject {
    enum State: Equatable {
        case loading
        case loaded(PublicProfile)
        /// Gone, suspended, or on either side of a block.
        case notFound
        case failed
    }

    @Published private(set) var state: State = .loading
    @Published private(set) var isUpdatingFollow = false
    @Published var errorMessage: String?

    let userID: UUID
    private let source: SocialSource

    init(userID: UUID, source: SocialSource = SocialSources.current) {
        self.userID = userID
        self.source = source
    }

    var profile: PublicProfile? {
        if case .loaded(let profile) = state { return profile }
        return nil
    }

    func load() async {
        do {
            state = .loaded(try await source.profile(id: userID))
        } catch APIError.httpError(404, _) {
            state = .notFound
        } catch {
            if profile == nil { state = .failed }
        }
    }

    /// Follow → follow (pending or active, per the other user's approval
    /// setting); Requested or Following → withdraw. The view confirms an
    /// unfollow before calling this.
    func tapFollowButton() async {
        guard let profile, !isUpdatingFollow else { return }
        isUpdatingFollow = true
        defer { isUpdatingFollow = false }
        errorMessage = nil
        do {
            switch profile.followButtonState {
            case .follow:
                let follow = try await source.follow(userID)
                state = .loaded(profile.applyingFollow(status: follow.status))
                await PushNotifications.shared.askAfterSocialAction()
            case .requested, .following:
                try await source.unfollow(userID)
                state = .loaded(profile.applyingFollow(status: nil))
            }
        } catch APIError.httpError(404, _) {
            state = .notFound
        } catch {
            errorMessage = "That didn't go through. Try again."
        }
    }

    /// Blocks the user; true once done, so the view can leave the profile.
    func block() async -> Bool {
        do {
            try await source.block(userID)
            return true
        } catch {
            errorMessage = "They couldn't be blocked. Try again."
            return false
        }
    }

    func report(_ surface: ReportSurface = .profile, reason: String) async throws {
        try await source.report(userID, surface: surface, reason: reason)
    }
}

/// The Requests inbox: incoming follow requests to accept or decline.
@MainActor
final class FollowRequestsModel: ObservableObject {
    @Published private(set) var requests: [FollowRequest] = []
    @Published private(set) var isLoaded = false
    @Published var errorMessage: String?

    private let source: SocialSource

    init(source: SocialSource = SocialSources.current) {
        self.source = source
    }

    func load() async {
        do {
            requests = try await source.followRequests()
            isLoaded = true
        } catch {
            errorMessage = "Requests couldn't be loaded."
        }
    }

    func accept(_ request: FollowRequest) async {
        await answer(request) { _ = try await self.source.accept(requestID: request.id) }
    }

    func decline(_ request: FollowRequest) async {
        await answer(request) { try await self.source.decline(requestID: request.id) }
    }

    /// The row goes once the API has answered. A request already gone (the
    /// other user withdrew it) goes too.
    private func answer(_ request: FollowRequest, _ call: () async throws -> Void) async {
        errorMessage = nil
        do {
            try await call()
        } catch APIError.httpError(404, _) {
        } catch {
            errorMessage = "That didn't go through. Try again."
            return
        }
        requests.removeAll { $0.id == request.id }
    }
}

/// Profile → Blocked (#3406): the people the user has blocked, to unblock.
@MainActor
final class BlockedUsersModel: ObservableObject {
    @Published private(set) var blocked: [BlockedUser] = []
    @Published private(set) var isLoaded = false
    @Published var errorMessage: String?

    private let source: SocialSource

    init(source: SocialSource = SocialSources.current) {
        self.source = source
    }

    func load() async {
        do {
            blocked = try await source.blockedUsers()
            isLoaded = true
            errorMessage = nil
        } catch {
            errorMessage = "Blocked people couldn't be loaded."
        }
    }

    /// The row goes once the API has answered. A block already gone goes too.
    func unblock(_ entry: BlockedUser) async {
        errorMessage = nil
        do {
            try await source.unblock(entry.user.id)
        } catch APIError.httpError(404, _) {
        } catch {
            errorMessage = "They couldn't be unblocked. Try again."
            return
        }
        blocked.removeAll { $0.id == entry.id }
    }
}

/// Followers or Following, a page at a time.
@MainActor
final class FollowListModel: ObservableObject {
    static let pageSize = 50

    enum State: Equatable {
        case loading
        case loaded
        /// The profile requires approval and the viewer doesn't follow it.
        case isPrivate
        case failed
    }

    @Published private(set) var users: [PublicProfile] = []
    @Published private(set) var total = 0
    @Published private(set) var state: State = .loading
    private var isLoadingPage = false

    let userID: UUID
    let kind: FollowListKind
    private let source: SocialSource

    init(userID: UUID, kind: FollowListKind, source: SocialSource = SocialSources.current) {
        self.userID = userID
        self.kind = kind
        self.source = source
    }

    var hasMore: Bool { users.count < total }

    func loadFirstPage() async {
        users = []
        total = 0
        await loadPage()
    }

    /// The view calls this when the last row appears.
    func loadMore() async {
        guard hasMore else { return }
        await loadPage()
    }

    private func loadPage() async {
        guard !isLoadingPage else { return }
        isLoadingPage = true
        defer { isLoadingPage = false }
        do {
            let page = try await source.page(kind, of: userID, limit: Self.pageSize, offset: users.count)
            let seen = Set(users.map(\.id))
            users += page.users.filter { !seen.contains($0.id) }
            total = page.total
            state = .loaded
        } catch APIError.httpError(403, _) {
            state = .isPrivate
        } catch {
            if users.isEmpty { state = .failed }
        }
    }
}

/// Find People: search by handle or name.
@MainActor
final class FindPeopleModel: ObservableObject {
    @Published var query = ""
    @Published private(set) var results: [PublicProfile] = []
    @Published private(set) var hasSearched = false
    @Published private(set) var failed = false

    private let source: SocialSource

    init(source: SocialSource = SocialSources.current) {
        self.source = source
    }

    /// The view calls this from `.task(id: query)` after a short pause, so a
    /// newer keystroke cancels an older search.
    func search() async {
        let trimmed = query.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty, trimmed != "@" else {
            results = []
            hasSearched = false
            return
        }
        do {
            let found = try await source.search(trimmed)
            guard !Task.isCancelled else { return }
            results = found
            failed = false
        } catch {
            guard !Task.isCancelled else { return }
            failed = true
        }
        hasSearched = true
    }
}
