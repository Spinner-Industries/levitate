import AuthKit
import Foundation

/// Stands in for the feed API when UI tests run with `--ui-testing-social`
/// (see `SocialUITestStub`): three posts by the staging personas, newest
/// first, with Pat Pro's latest already fist-bumped by two other people and
/// commented on by Ada Admin. `--ui-testing-feed-empty` serves a feed with
/// nothing in it. Reactions and comments live for the launch only; a comment
/// containing "objectionable" is turned down as the API's UGC filter would.
///
/// A private post (the share card's link, #2568) is in no feed until its log
/// is shared to followers. `publicOnlyPostID` is a post the signed-in user
/// cannot open in the app whose author has public share cards on, so a link
/// to it shows the public summary.
@MainActor
final class FeedUITestStub: FeedSource, WorkoutShareSource {
    static let emptyArgument = "--ui-testing-feed-empty"
    /// The log `--ui-testing-finish-share`'s finish screen shares (#2558).
    static let finishLogID = "00000000-0000-0000-0000-0000000000e9"
    /// Pat Pro as a post names him.
    static var patAuthor: PostAuthor {
        let pat = SocialUITestStub.personas[1]
        return PostAuthor(id: pat.id, handle: pat.handle, displayName: pat.displayName, avatarUpdatedAt: "2026-01-01T00:00:00Z")
    }
    static let shared = FeedUITestStub()

    static let filteredWord = "objectionable"
    static let publicOnlyPostID = UUID(uuidString: "00000000-0000-0000-0000-0000000000f9")!

    private var posts: [ActivityPost]
    private var privatePostIDs: Set<UUID> = []
    private var commentsByPost: [UUID: [PostComment]] = [:]

    init() {
        posts = ProcessInfo.processInfo.arguments.contains(Self.emptyArgument) ? [] : Self.seededPosts()
        if let first = posts.first {
            let ada = SocialUITestStub.personas[2]
            commentsByPost[first.id] = [PostComment(
                id: UUID(uuidString: "00000000-0000-0000-0000-0000000000d1")!, postID: first.id, body: "Huge lift!",
                createdAt: first.createdAt,
                author: PostAuthor(id: ada.id, handle: ada.handle, displayName: ada.displayName, avatarUpdatedAt: nil),
                canDelete: false
            )]
        }
    }

    private var me: UUID { SocialUITestStub.shared.signedInProfile.id }

    static func seededPosts(now: Date = .now) -> [ActivityPost] {
        let personas = SocialUITestStub.personas
        func author(_ persona: SocialUITestStub.Persona) -> PostAuthor {
            PostAuthor(id: persona.id, handle: persona.handle, displayName: persona.displayName,
                       avatarUpdatedAt: persona.key == "admin" ? nil : "2026-01-01T00:00:00Z")
        }
        func post(_ number: Int, by persona: SocialUITestStub.Persona, hoursAgo: Double, caption: String?,
                  summary: PostSummary, reactions: Int, comments: Int) -> ActivityPost {
            ActivityPost(
                id: UUID(uuidString: String(format: "00000000-0000-0000-0000-0000000000f%d", number))!,
                workoutLogID: UUID(uuidString: String(format: "00000000-0000-0000-0000-0000000000e%d", number))!,
                caption: caption,
                createdAt: ISO8601DateFormatter().string(from: now.addingTimeInterval(-hoursAgo * 3600)),
                author: author(persona),
                summary: summary,
                reactionCount: reactions,
                commentCount: comments,
                viewerReaction: nil
            )
        }
        return [
            post(1, by: personas[1], hoursAgo: 2, caption: "New bench PR!",
                 summary: PostSummary(workoutName: "Push Day", durationSeconds: 3900, setCount: 18,
                                      volumeLb: 12_450, volumeKg: 5647.2,
                                      records: [PostRecord(historyKey: "name:bench press", movementName: "Bench Press",
                                                           kind: "weight", value: 102.5, unit: "kg")],
                                      muscleGroups: ["Arms", "Chest", "Shoulders"],
                                      muscleRegions: ["chest", "frontDeltoid", "triceps"]),
                 reactions: 2, comments: 1),
            post(2, by: personas[0], hoursAgo: 26, caption: nil,
                 summary: PostSummary(workoutName: "Leg Day", durationSeconds: 2700, setCount: 15,
                                      volumeLb: 15_200, volumeKg: 6894.6, records: [],
                                      muscleGroups: ["Hamstrings", "Thighs"],
                                      muscleRegions: ["hamstring", "quadriceps"]),
                 reactions: 0, comments: 0),
            post(3, by: personas[1], hoursAgo: 75, caption: "Easy pull session.",
                 summary: PostSummary(workoutName: "Pull Day", durationSeconds: 3000, setCount: 16,
                                      volumeLb: 9800, volumeKg: 4445.2, records: [],
                                      muscleGroups: ["Back"], muscleRegions: ["upperBack"]),
                 reactions: 1, comments: 0),
        ]
    }

    func feed(cursor: String?, limit: Int) async throws -> PostPage {
        let offset = cursor.flatMap(Int.init) ?? 0
        let visible = posts.filter { !privatePostIDs.contains($0.id) }
        let page = Array(visible.dropFirst(offset).prefix(limit))
        let next = offset + page.count < visible.count ? "\(offset + page.count)" : nil
        return PostPage(posts: page, nextCursor: next)
    }

    func fistBump(_ postID: UUID) async throws -> ActivityPost {
        guard let index = posts.firstIndex(where: { $0.id == postID }) else {
            throw APIError.httpError(404, "not found")
        }
        posts[index] = posts[index].settingFistBump(true)
        return posts[index]
    }

    func removeFistBump(_ postID: UUID) async throws {
        guard let index = posts.firstIndex(where: { $0.id == postID }) else {
            throw APIError.httpError(404, "not found")
        }
        posts[index] = posts[index].settingFistBump(false)
    }

    func post(id: UUID) async throws -> ActivityPost {
        guard let post = posts.first(where: { $0.id == id }) else { throw APIError.httpError(404, "not found") }
        return post
    }

    func comments(postID: UUID) async throws -> [PostComment] {
        let post = try await post(id: postID)
        return (commentsByPost[postID] ?? []).map { comment in
            var comment = comment
            comment.canDelete = comment.author.id == me || post.author.id == me
            return comment
        }
    }

    func addComment(postID: UUID, body: String) async throws -> PostComment {
        guard let index = posts.firstIndex(where: { $0.id == postID }) else { throw APIError.httpError(404, "not found") }
        if body.lowercased().contains(Self.filteredWord) {
            throw APIError.httpError(400, "comment contains prohibited content")
        }
        let profile = SocialUITestStub.shared.signedInProfile
        let comment = PostComment(
            id: UUID(), postID: postID, body: body, createdAt: ISO8601DateFormatter().string(from: .now),
            author: PostAuthor(id: profile.id, handle: profile.handle, displayName: profile.displayName,
                               avatarUpdatedAt: profile.avatarUpdatedAt),
            canDelete: true
        )
        commentsByPost[postID, default: []].append(comment)
        posts[index].commentCount += 1
        return comment
    }

    func deleteComment(_ id: UUID) async throws {
        for (postID, comments) in commentsByPost {
            guard let comment = comments.first(where: { $0.id == id }) else { continue }
            let post = try await post(id: postID)
            guard comment.author.id == me || post.author.id == me else { break }
            commentsByPost[postID]?.removeAll { $0.id == id }
            if let index = posts.firstIndex(where: { $0.id == postID }) {
                posts[index].commentCount -= 1
            }
            return
        }
        throw APIError.httpError(404, "not found")
    }

    func reportComment(_ comment: PostComment, reason: String) async throws {}

    func reportPost(_ post: ActivityPost, reason: String) async throws {}

    /// Posts a log as the signed-in user, newest first; a log already posted
    /// answers its post, as the API does, made public if it was private and
    /// this share is not.
    func share(logID: String, caption: String?, isPrivate: Bool) async throws -> ActivityPost {
        guard let logUUID = UUID(uuidString: logID) else { throw APIError.httpError(404, "not found") }
        if caption?.lowercased().contains(Self.filteredWord) == true {
            throw APIError.httpError(422, "text contains prohibited content")
        }
        if let index = posts.firstIndex(where: { $0.workoutLogID == logUUID }) {
            guard privatePostIDs.contains(posts[index].id), !isPrivate else { return posts[index] }
            var published = posts.remove(at: index)
            privatePostIDs.remove(published.id)
            published.caption = caption ?? published.caption
            published.createdAt = ISO8601DateFormatter().string(from: .now)
            posts.insert(published, at: 0)
            return published
        }
        let profile = SocialUITestStub.shared.signedInProfile
        let post = ActivityPost(
            id: UUID(), workoutLogID: logUUID, caption: caption,
            createdAt: ISO8601DateFormatter().string(from: .now),
            author: PostAuthor(id: profile.id, handle: profile.handle, displayName: profile.displayName,
                               avatarUpdatedAt: profile.avatarUpdatedAt),
            summary: PostSummary(workoutName: "UI Test Workout", durationSeconds: 3000, setCount: 12,
                                 volumeLb: 8000, volumeKg: 3628.7, records: [],
                                 muscleGroups: ["Chest"], muscleRegions: ["chest"]),
            reactionCount: 0, commentCount: 0, viewerReaction: nil,
            // The together stub's session was trained with Pat Pro (#2678).
            trainedWith: TogetherUITestStub.isEnabled ? [Self.patAuthor] : nil
        )
        posts.insert(post, at: 0)
        if isPrivate { privatePostIDs.insert(post.id) }
        return post
    }

    /// `GET /posts/{id}/public`: only `publicOnlyPostID` answers.
    func publicPost(id: UUID) async throws -> PublicPostSummary {
        guard id == Self.publicOnlyPostID else { throw APIError.httpError(404, "not found") }
        let ada = SocialUITestStub.personas[2]
        return PublicPostSummary(id: id, handle: ada.handle, displayName: ada.displayName, workoutName: "Ada's Row Day",
                                 date: "2026-11-14T09:00:00Z", durationSeconds: 2400, volumeLb: 7200, volumeKg: 3265.9)
    }
}

// MARK: - BoardSource (#2574)

extension FeedUITestStub: BoardSource {
    /// This week's numbers per persona: Pat out-trains Bea, so ranks first.
    /// Anyone else (the handle-less test user) has trained not at all.
    static let weekStats: [UUID: (sessions: Int, volumeLb: Double, volumeKg: Double, streakWeeks: Int)] = [
        SocialUITestStub.personas[1].id: (4, 12_450, 5647.2, 6),
        SocialUITestStub.personas[0].id: (3, 9800, 4445.2, 2),
        SocialUITestStub.personas[2].id: (2, 6000, 2721.6, 1),
    ]

    /// The board as the API ranks it: the signed-in user and their friends
    /// who have joined, or no one until the signed-in user has.
    func weeklyBoard(timeZone: String) async throws -> WeeklyBoard {
        let social = SocialUITestStub.shared
        let profile = social.signedInProfile
        guard profile.boardOptIn == true else {
            return WeeklyBoard(weekStart: "2026-11-16", tz: timeZone, optedIn: false, entries: [])
        }
        func entry(id: UUID, handle: String?, displayName: String?, avatarUpdatedAt: String?) -> BoardEntry {
            let stats = Self.weekStats[id] ?? (sessions: 0, volumeLb: 0, volumeKg: 0, streakWeeks: 0)
            return BoardEntry(userID: id, handle: handle, displayName: displayName, avatarUpdatedAt: avatarUpdatedAt,
                              sessions: stats.sessions, volumeLb: stats.volumeLb, volumeKg: stats.volumeKg,
                              streakWeeks: stats.streakWeeks)
        }
        var entries = [entry(id: profile.id, handle: profile.handle, displayName: profile.displayName,
                             avatarUpdatedAt: profile.avatarUpdatedAt)]
        for persona in SocialUITestStub.personas where persona.boardOptIn && persona.id != profile.id && social.isFriend(persona.id) {
            entries.append(entry(id: persona.id, handle: persona.handle, displayName: persona.displayName,
                                 avatarUpdatedAt: persona.key == "admin" ? nil : "2026-01-01T00:00:00Z"))
        }
        entries.sort {
            ($0.sessions, $0.volumeKg, $0.streakWeeks) > ($1.sessions, $1.volumeKg, $1.streakWeeks)
        }
        return WeeklyBoard(weekStart: "2026-11-16", tz: timeZone, optedIn: true, entries: entries)
    }
}
