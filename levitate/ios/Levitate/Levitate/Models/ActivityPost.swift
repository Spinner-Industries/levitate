import AuthKit
import Foundation

/// A completed workout shared to followers, as `GET /feed`, `/posts/{id}` and
/// `/users/{id}/posts` return it (ADR 060). The summary is computed from the
/// workout log each time it's read.
struct ActivityPost: Codable, Sendable, Identifiable, Hashable {
    var id: UUID
    var workoutLogID: UUID
    var caption: String?
    var createdAt: String
    var author: PostAuthor
    var summary: PostSummary
    var reactionCount: Int
    var commentCount: Int
    /// The signed-in user's reaction ("fist_bump"), or nil for none.
    var viewerReaction: String?
    /// Everyone else who saved a log from the same together session (ADR
    /// 063, #2678), as the viewer may see them. Nil from older servers.
    var trainedWith: [PostAuthor]? = nil

    enum CodingKeys: String, CodingKey {
        case id, caption, author, summary
        case workoutLogID = "workout_log_id"
        case createdAt = "created_at"
        case reactionCount = "reaction_count"
        case commentCount = "comment_count"
        case viewerReaction = "viewer_reaction"
        case trainedWith = "trained_with"
    }

    /// Who the author trained with; empty for a solo session.
    var partners: [PostAuthor] { trainedWith ?? [] }

    static let fistBump = "fist_bump"

    var hasFistBumped: Bool { viewerReaction == Self.fistBump }

    /// The post with the signed-in user's fist bump added or taken away, for
    /// the button to show before the API answers.
    func settingFistBump(_ on: Bool) -> ActivityPost {
        guard on != hasFistBumped else { return self }
        var post = self
        post.viewerReaction = on ? Self.fistBump : nil
        post.reactionCount = max(0, reactionCount + (on ? 1 : -1))
        return post
    }
}

struct PostAuthor: Codable, Sendable, Hashable {
    var id: UUID
    var handle: String?
    var displayName: String?
    var avatarUpdatedAt: String?

    enum CodingKeys: String, CodingKey {
        case id, handle
        case displayName = "display_name"
        case avatarUpdatedAt = "avatar_updated_at"
    }

    /// The display name, else the handle, as `PersonRow` names people.
    var name: String { displayName ?? handle.map { "@\($0)" } ?? "Someone" }
}

struct PostSummary: Codable, Sendable, Hashable {
    var workoutName: String
    var durationSeconds: Int
    var setCount: Int
    var volumeLb: Double
    var volumeKg: Double
    var records: [PostRecord]
    /// Primary muscle groups ("Chest") and their body regions ("chest"), which
    /// the muscle map draws.
    var muscleGroups: [String]
    var muscleRegions: [String]

    enum CodingKeys: String, CodingKey {
        case records
        case workoutName = "workout_name"
        case durationSeconds = "duration_seconds"
        case setCount = "set_count"
        case volumeLb = "volume_lb"
        case volumeKg = "volume_kg"
        case muscleGroups = "muscle_groups"
        case muscleRegions = "muscle_regions"
    }

    init(workoutName: String, durationSeconds: Int, setCount: Int, volumeLb: Double, volumeKg: Double,
         records: [PostRecord], muscleGroups: [String], muscleRegions: [String]) {
        self.workoutName = workoutName
        self.durationSeconds = durationSeconds
        self.setCount = setCount
        self.volumeLb = volumeLb
        self.volumeKg = volumeKg
        self.records = records
        self.muscleGroups = muscleGroups
        self.muscleRegions = muscleRegions
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        workoutName = try c.decode(String.self, forKey: .workoutName)
        durationSeconds = try c.decode(Int.self, forKey: .durationSeconds)
        setCount = try c.decode(Int.self, forKey: .setCount)
        volumeLb = try c.decode(Double.self, forKey: .volumeLb)
        volumeKg = try c.decode(Double.self, forKey: .volumeKg)
        records = try c.decodeIfPresent([PostRecord].self, forKey: .records) ?? []
        muscleGroups = try c.decodeIfPresent([String].self, forKey: .muscleGroups) ?? []
        muscleRegions = try c.decodeIfPresent([String].self, forKey: .muscleRegions) ?? []
    }
}

/// A record the session set: `kind` is weight, e1rm, volume, duration or
/// distance; `value` is in kg, seconds or metres per `unit`.
struct PostRecord: Codable, Sendable, Hashable {
    var historyKey: String
    var movementName: String
    var kind: String
    var value: Double
    var unit: String

    enum CodingKeys: String, CodingKey {
        case kind, value, unit
        case historyKey = "history_key"
        case movementName = "movement_name"
    }
}

struct PostPage: Codable, Sendable, Equatable {
    var posts: [ActivityPost]
    var nextCursor: String?

    enum CodingKeys: String, CodingKey {
        case posts
        case nextCursor = "next_cursor"
    }
}

/// A comment on a post, as `GET|POST /posts/{id}/comments` return it.
/// `canDelete` is true for the user's own comments and every comment on their
/// own post.
struct PostComment: Codable, Sendable, Identifiable, Hashable {
    var id: UUID
    var postID: UUID
    var body: String
    var createdAt: String
    var author: PostAuthor
    var canDelete: Bool

    enum CodingKeys: String, CodingKey {
        case id, body, author
        case postID = "post_id"
        case createdAt = "created_at"
        case canDelete = "can_delete"
    }
}

/// What the comment composer checks before a round trip, and how it words
/// what the API turned down.
enum CommentRules {
    static let maxLength = 500
    /// The composer shows a countdown from here on.
    static let warnLength = 450

    /// The body to send, or nil when there is nothing to send or too much.
    static func sendable(_ draft: String) -> String? {
        let body = draft.trimmingCharacters(in: .whitespacesAndNewlines)
        return body.isEmpty || body.count > maxLength ? nil : body
    }

    /// The API answers a rejected comment or caption with a reason written for
    /// people ("comment contains prohibited content"): a 400 from the handler,
    /// a 422 from the UGC filter on the request body. That is shown as a
    /// sentence; anything else is the usual failure text.
    static func failureMessage(for error: Error) -> String {
        if case .httpError(let status, let reason)? = error as? APIError, status == 400 || status == 422, !reason.isEmpty {
            let sentence = reason.prefix(1).uppercased() + reason.dropFirst()
            return sentence.hasSuffix(".") ? sentence : sentence + "."
        }
        return LoadFailure.message(for: error)
    }
}

/// The text a post cell shows.
enum PostFormat {
    /// "now", "5m", "3h", "2d", then the date.
    static func timeText(_ createdAt: String, now: Date = .now) -> String {
        guard let date = ServerDate.parse(createdAt) else { return "" }
        let seconds = max(0, now.timeIntervalSince(date))
        switch seconds {
        case ..<60: return "now"
        case ..<3600: return "\(Int(seconds / 60))m"
        case ..<86_400: return "\(Int(seconds / 3600))h"
        case ..<(7 * 86_400): return "\(Int(seconds / 86_400))d"
        default: return RecordsAndBadgesModel.dateText(date, now: now)
        }
    }

    /// "45 min", "1 h 5 min".
    static func durationText(_ seconds: Int) -> String {
        let minutes = max(0, seconds) / 60
        let hours = minutes / 60, rest = minutes % 60
        if hours == 0 { return "\(minutes) min" }
        return rest == 0 ? "\(hours) h" : "\(hours) h \(rest) min"
    }

    /// The session's volume in the display unit, whole and grouped.
    static func volumeText(_ summary: PostSummary, weightUnit: String) -> String {
        let kg = weightUnit.lowercased() == "kg"
        let value = kg ? summary.volumeKg : summary.volumeLb
        return "\(value.formatted(.number.precision(.fractionLength(0)))) \(kg ? "kg" : "lb")"
    }

    static func recordTitle(_ kind: String) -> String {
        switch kind {
        case "weight": return "Max weight"
        case "e1rm": return "Est. 1RM"
        case "volume": return "Session volume"
        case "duration": return "Longest time"
        case "distance": return "Longest distance"
        default: return "Record"
        }
    }

    /// The record's value in the display unit: "110 kg", "1:30", "2 km".
    static func recordValue(_ record: PostRecord, weightUnit: String) -> String {
        switch record.kind {
        case "volume": return RecordsAndBadgesModel.volumeText(record.value, weightUnit: weightUnit)
        case "duration": return RecordsAndBadgesModel.durationText(record.value)
        case "distance": return RecordsAndBadgesModel.distanceText(record.value, weightUnit: weightUnit)
        default: return RecordsAndBadgesModel.weightText(record.value, weightUnit: weightUnit)
        }
    }
}
