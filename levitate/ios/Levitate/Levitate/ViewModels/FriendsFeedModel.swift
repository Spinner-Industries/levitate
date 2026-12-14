import Combine
import Foundation

/// Progress → Friends (#2556): the posts of the people the user follows and
/// their own, newest first, a page at a time.
@MainActor
final class FriendsFeedModel: ObservableObject {
    static let pageSize = 20

    @Published private(set) var state = LoadState<[ActivityPost]>()
    /// The cursor for the next page, or nil when there is no more.
    @Published private(set) var nextCursor: String?
    @Published var actionError: Error?
    private var isLoadingPage = false
    /// Posts whose fist bump is on its way to the API, so a second tap waits.
    private var reacting: Set<UUID> = []

    private let source: FeedSource

    init(source: FeedSource = FeedSources.current) {
        self.source = source
    }

    var hasMore: Bool { nextCursor != nil }

    /// The first page, for the first appearance and pull-to-refresh. Posts
    /// already on screen stay until the new page replaces them.
    func refresh() async {
        state.begin()
        do {
            let page = try await source.feed(cursor: nil, limit: Self.pageSize)
            nextCursor = page.nextCursor
            state.finish(.success(page.posts))
        } catch {
            state.finish(.failure(error))
        }
    }

    /// The view calls this when the last post appears. A failed page leaves
    /// the cursor, so the next appearance tries again.
    func loadMore() async {
        guard let cursor = nextCursor, !isLoadingPage else { return }
        isLoadingPage = true
        defer { isLoadingPage = false }
        guard let page = try? await source.feed(cursor: cursor, limit: Self.pageSize) else { return }
        state.edit { posts in
            let seen = Set(posts.map(\.id))
            posts += page.posts.filter { !seen.contains($0.id) }
        }
        nextCursor = page.nextCursor
    }

    /// Adds or takes away the user's fist bump. The button and count change
    /// at once; a failure puts them back and raises `actionError`.
    func toggleFistBump(_ post: ActivityPost) async {
        guard !reacting.contains(post.id) else { return }
        reacting.insert(post.id)
        defer { reacting.remove(post.id) }
        let adding = !post.hasFistBumped
        replace(post.settingFistBump(adding))
        do {
            if adding {
                replace(try await source.fistBump(post.id))
                await PushNotifications.shared.askAfterSocialAction()
            } else {
                try await source.removeFistBump(post.id)
            }
        } catch {
            replace(post)
            actionError = error
        }
    }

    /// Takes a post as its detail screen left it (a fist bump, a comment).
    func update(_ post: ActivityPost) {
        replace(post)
    }

    /// Drops the posts of someone the user just blocked.
    func removePosts(by authorID: UUID) {
        state.edit { $0.removeAll { $0.author.id == authorID } }
    }

    private func replace(_ post: ActivityPost) {
        state.update { posts in
            if let index = posts.firstIndex(where: { $0.id == post.id }) {
                posts[index] = post
            }
        }
    }
}
