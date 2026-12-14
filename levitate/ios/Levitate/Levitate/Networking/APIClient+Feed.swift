import AuthKit
import Foundation

// MARK: - Activity posts and the feed (#2554, #2555)

extension APIClient {
    func fetchFeed(cursor: String?, limit: Int) async throws -> PostPage {
        var components = URLComponents()
        components.queryItems = [URLQueryItem(name: "limit", value: "\(limit)")]
        if let cursor {
            components.queryItems?.append(URLQueryItem(name: "cursor", value: cursor))
        }
        return try await get("/feed?\(components.percentEncodedQuery ?? "")")
    }

    /// Answers the post with the fist bump on it.
    func fistBump(postID: UUID) async throws -> ActivityPost {
        try await post("/posts/\(postID.uuidString.lowercased())/reaction")
    }

    func removeFistBump(postID: UUID) async throws {
        try await delete("/posts/\(postID.uuidString.lowercased())/reaction")
    }

    func fetchPost(id: UUID) async throws -> ActivityPost {
        try await get("/posts/\(id.uuidString.lowercased())")
    }

    func fetchComments(postID: UUID) async throws -> [PostComment] {
        try await get("/posts/\(postID.uuidString.lowercased())/comments")
    }

    func addComment(postID: UUID, body: String) async throws -> PostComment {
        struct Body: Encodable { let body: String }
        return try await post("/posts/\(postID.uuidString.lowercased())/comments", body: Body(body: body))
    }

    func deleteComment(id: UUID) async throws {
        try await delete("/comments/\(id.uuidString.lowercased())")
    }
}

/// What the Friends feed, the Home card and a post's detail read and write,
/// so UI tests can run them against `FeedUITestStub`.
protocol FeedSource {
    func feed(cursor: String?, limit: Int) async throws -> PostPage
    func fistBump(_ postID: UUID) async throws -> ActivityPost
    func removeFistBump(_ postID: UUID) async throws
    func post(id: UUID) async throws -> ActivityPost
    func comments(postID: UUID) async throws -> [PostComment]
    func addComment(postID: UUID, body: String) async throws -> PostComment
    func deleteComment(_ id: UUID) async throws
    func reportComment(_ comment: PostComment, reason: String) async throws
    func reportPost(_ post: ActivityPost, reason: String) async throws
}

struct APIFeedSource: FeedSource {
    func feed(cursor: String?, limit: Int) async throws -> PostPage {
        try await APIClient.shared.fetchFeed(cursor: cursor, limit: limit)
    }

    func fistBump(_ postID: UUID) async throws -> ActivityPost {
        try await APIClient.shared.fistBump(postID: postID)
    }

    func removeFistBump(_ postID: UUID) async throws {
        try await APIClient.shared.removeFistBump(postID: postID)
    }

    func post(id: UUID) async throws -> ActivityPost {
        try await APIClient.shared.fetchPost(id: id)
    }

    func comments(postID: UUID) async throws -> [PostComment] {
        try await APIClient.shared.fetchComments(postID: postID)
    }

    func addComment(postID: UUID, body: String) async throws -> PostComment {
        try await APIClient.shared.addComment(postID: postID, body: body)
    }

    func deleteComment(_ id: UUID) async throws {
        try await APIClient.shared.deleteComment(id: id)
    }

    /// A feed comment needs no coaching relationship (#2555).
    func reportComment(_ comment: PostComment, reason: String) async throws {
        try await APIClient.shared.reportUser(
            reportedUserId: comment.author.id.uuidString.lowercased(), relationshipId: "", reason: reason,
            contentType: "comment", contentId: comment.id.uuidString.lowercased()
        )
    }

    /// A post report names the post, so an admin can remove it (#3404).
    func reportPost(_ post: ActivityPost, reason: String) async throws {
        try await APIClient.shared.reportUser(
            reportedUserId: post.author.id.uuidString.lowercased(), relationshipId: "", reason: reason,
            contentType: "post", contentId: post.id.uuidString.lowercased()
        )
    }
}

enum FeedSources {
    /// The API, unless a UI test launched with `--ui-testing-social`.
    static var current: FeedSource {
        SocialUITestStub.isEnabled ? FeedUITestStub.shared : APIFeedSource()
    }
}

// MARK: - Sharing a finished workout (#2558)

extension APIClient {
    /// `POST /workout-logs/{id}/post`: 201 with the new post, or 200 with the
    /// one already made from that log. A private post is only the share
    /// card's link (#2568); posting its log to followers makes it public.
    func shareWorkoutLog(id: String, caption: String?, isPrivate: Bool) async throws -> ActivityPost {
        struct Body: Encodable {
            let caption: String?
            let isPrivate: Bool

            enum CodingKeys: String, CodingKey {
                case caption
                case isPrivate = "private"
            }
        }
        return try await post("/workout-logs/\(id.lowercased())/post", body: Body(caption: caption, isPrivate: isPrivate))
    }

    /// `GET /posts/{id}/public`: a 404 unless the author has public share
    /// cards on.
    func fetchPublicPost(id: UUID) async throws -> PublicPostSummary {
        try await get("/posts/\(id.uuidString.lowercased())/public")
    }
}

/// Where the finish screen posts a workout, so UI tests can post into
/// `FeedUITestStub`'s feed.
protocol WorkoutShareSource {
    func share(logID: String, caption: String?, isPrivate: Bool) async throws -> ActivityPost
}

struct APIWorkoutShareSource: WorkoutShareSource {
    func share(logID: String, caption: String?, isPrivate: Bool) async throws -> ActivityPost {
        try await APIClient.shared.shareWorkoutLog(id: logID, caption: caption, isPrivate: isPrivate)
    }
}

enum WorkoutShareSources {
    /// The API, unless a UI test launched with `--ui-testing-social`.
    static var current: WorkoutShareSource {
        SocialUITestStub.isEnabled ? FeedUITestStub.shared : APIWorkoutShareSource()
    }
}

// MARK: - The weekly board (#2573, #2574)

extension APIClient {
    /// `GET /board/weekly?tz=`: the week starts Monday 00:00 in `timeZone`.
    func fetchWeeklyBoard(timeZone: String) async throws -> WeeklyBoard {
        var components = URLComponents()
        components.queryItems = [URLQueryItem(name: "tz", value: timeZone)]
        return try await get("/board/weekly?\(components.percentEncodedQuery ?? "")")
    }
}

/// Where the Friends tab's 'This Week' card reads the board, so UI tests can
/// run it against `FeedUITestStub`.
protocol BoardSource {
    func weeklyBoard(timeZone: String) async throws -> WeeklyBoard
}

struct APIBoardSource: BoardSource {
    func weeklyBoard(timeZone: String) async throws -> WeeklyBoard {
        try await APIClient.shared.fetchWeeklyBoard(timeZone: timeZone)
    }
}

enum BoardSources {
    /// The API, unless a UI test launched with `--ui-testing-social`.
    static var current: BoardSource {
        SocialUITestStub.isEnabled ? FeedUITestStub.shared : APIBoardSource()
    }
}
