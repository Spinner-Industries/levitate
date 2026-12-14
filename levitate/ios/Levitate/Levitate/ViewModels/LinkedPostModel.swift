import AuthKit
import Combine
import Foundation

/// A post a share-card link asked to open.
struct LinkedPost: Identifiable, Equatable {
    let id: UUID
}

/// Carries a share-card link (`/w/<post id>`, #2568) from wherever it arrived
/// to the tabs, which open the post once someone is signed in.
@MainActor
final class PostLinkModel: ObservableObject {
    /// UI tests open a link at launch with `--ui-testing-open-link=<url>`, or
    /// `--ui-testing-open-link=/w/<id>` for that path on this build's host.
    static let openLinkArgumentPrefix = "--ui-testing-open-link="

    @Published var pending: LinkedPost?
    /// A together session to join, from a join link (`/t/<code>`) or a
    /// tapped invite push (#2675).
    @Published var pendingTogether: TogetherJoinTarget?

    /// Keeps the post in a share-card link, or the code in a together join
    /// link; any other URL is ignored.
    func capture(_ url: URL) {
        if let code = TogetherCode.code(from: url) {
            pendingTogether = .code(code)
            return
        }
        guard let id = PostLink.postID(from: url) else { return }
        pending = LinkedPost(id: id)
    }

    static func live() -> PostLinkModel {
        let model = PostLinkModel()
        if let raw = ProcessInfo.processInfo.arguments.first(where: { $0.hasPrefix(openLinkArgumentPrefix) }) {
            let link = String(raw.dropFirst(openLinkArgumentPrefix.count))
            if let url = link.hasPrefix("/") ? Optional(WebHost.url(link)) : URL(string: link) {
                model.capture(url)
            }
        }
        return model
    }
}

/// A post opened from its link: the post itself when the user may see it in
/// the app; else, when its author has public share cards on, the summary the
/// web page shows; else unavailable.
@MainActor
final class LinkedPostModel: ObservableObject {
    enum State: Equatable {
        case loading
        case post(ActivityPost)
        case summary(PublicPostSummary)
        case unavailable
        case failed
    }

    @Published private(set) var state: State = .loading

    let postID: UUID
    /// Signed-in users open posts in the app; otherwise the summary.
    private let canOpenPosts: Bool
    private let source: FeedSource
    private let publicPost: (UUID) async throws -> PublicPostSummary

    init(postID: UUID, canOpenPosts: Bool, source: FeedSource = FeedSources.current,
         publicPost: ((UUID) async throws -> PublicPostSummary)? = nil) {
        self.postID = postID
        self.canOpenPosts = canOpenPosts
        self.source = source
        // A default argument is evaluated off the main actor, so the live
        // source is picked here instead.
        self.publicPost = publicPost ?? Self.livePublicPost
    }

    static var livePublicPost: (UUID) async throws -> PublicPostSummary {
        if SocialUITestStub.isEnabled {
            return { try await FeedUITestStub.shared.publicPost(id: $0) }
        }
        return { try await APIClient.shared.fetchPublicPost(id: $0) }
    }

    func load() async {
        state = .loading
        if canOpenPosts {
            do {
                state = .post(try await source.post(id: postID))
                return
            } catch APIError.httpError(404, _) {
                // Not the user's to see in the app: try the summary.
            } catch {
                state = .failed
                return
            }
        }
        do {
            state = .summary(try await publicPost(postID))
        } catch APIError.httpError(404, _) {
            state = .unavailable
        } catch {
            state = .failed
        }
    }
}
