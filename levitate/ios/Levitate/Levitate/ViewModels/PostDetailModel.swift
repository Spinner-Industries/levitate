import AuthKit
import Combine
import Foundation

/// One post's detail and its comments (#2557): the full card, the comment
/// list and composer, deleting a comment (one's own, or any on one's own
/// post), and reporting or blocking from the post.
@MainActor
final class PostDetailModel: ObservableObject {
    @Published private(set) var post: ActivityPost
    @Published private(set) var comments = LoadState<[PostComment]>()
    /// The post is gone, or a block now stands between the user and its author.
    @Published private(set) var isUnavailable = false
    @Published var draft = ""
    @Published private(set) var isSending = false
    /// Why the last comment didn't send, in words the composer shows.
    @Published var sendError: String?
    @Published var actionError: Error?
    private var isReacting = false

    private let source: FeedSource
    private let social: SocialSource
    /// Tells the feed when the post changes here (a fist bump, a comment).
    private let onChange: (ActivityPost) -> Void

    init(post: ActivityPost, source: FeedSource = FeedSources.current, social: SocialSource = SocialSources.current,
         onChange: @escaping (ActivityPost) -> Void = { _ in }) {
        self.post = post
        self.source = source
        self.social = social
        self.onChange = onChange
    }

    var canSend: Bool { !isSending && CommentRules.sendable(draft) != nil }

    /// Characters left once the draft is near the limit, else nil.
    var charactersLeft: Int? {
        let count = draft.trimmingCharacters(in: .whitespacesAndNewlines).count
        return count >= CommentRules.warnLength ? CommentRules.maxLength - count : nil
    }

    /// Fresh counts for the card, then the comments.
    func load() async {
        do {
            setPost(try await source.post(id: post.id))
        } catch APIError.httpError(404, _) {
            isUnavailable = true
            return
        } catch {}
        comments.begin()
        do {
            comments.finish(.success(try await source.comments(postID: post.id)))
        } catch APIError.httpError(404, _) {
            isUnavailable = true
        } catch {
            comments.finish(.failure(error))
        }
    }

    /// Sends the draft. It clears once the comment is in the list; a turned-down
    /// comment keeps the draft and says why.
    func send() async {
        guard !isSending, let body = CommentRules.sendable(draft) else { return }
        isSending = true
        defer { isSending = false }
        sendError = nil
        do {
            let comment = try await source.addComment(postID: post.id, body: body)
            comments.edit { $0.append(comment) }
            draft = ""
            var updated = post
            updated.commentCount += 1
            setPost(updated)
            await PushNotifications.shared.askAfterSocialAction()
        } catch {
            sendError = CommentRules.failureMessage(for: error)
        }
    }

    func delete(_ comment: PostComment) async {
        do {
            try await source.deleteComment(comment.id)
        } catch APIError.httpError(404, _) {
            // Already gone: drop it here too.
        } catch {
            actionError = error
            return
        }
        comments.edit { $0.removeAll { $0.id == comment.id } }
        var updated = post
        updated.commentCount = max(0, updated.commentCount - 1)
        setPost(updated)
    }

    func toggleFistBump() async {
        guard !isReacting else { return }
        isReacting = true
        defer { isReacting = false }
        let before = post
        let adding = !before.hasFistBumped
        setPost(before.settingFistBump(adding))
        do {
            if adding {
                setPost(try await source.fistBump(before.id))
                await PushNotifications.shared.askAfterSocialAction()
            } else {
                try await source.removeFistBump(before.id)
            }
        } catch {
            setPost(before)
            actionError = error
        }
    }

    func reportComment(_ comment: PostComment, reason: String) async throws {
        try await source.reportComment(comment, reason: reason)
    }

    func reportPost(reason: String) async throws {
        try await source.reportPost(post, reason: reason)
    }

    /// Blocks `userID`, true once done. Their comments leave the list; blocking
    /// the author leaves the whole post, which the view then closes.
    func block(_ userID: UUID) async -> Bool {
        do {
            try await social.block(userID)
        } catch {
            actionError = error
            return false
        }
        comments.update { $0.removeAll { $0.author.id == userID } }
        return true
    }

    private func setPost(_ updated: ActivityPost) {
        post = updated
        onChange(updated)
    }
}
