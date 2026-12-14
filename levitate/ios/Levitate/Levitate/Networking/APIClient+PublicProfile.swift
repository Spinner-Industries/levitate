import AuthKit
import Foundation

extension APIClient {
    /// `PATCH /me` with an encoded `PublicProfileUpdate`; answers the encoded
    /// `UserProfile`. Encoding stays with the caller, on the main actor.
    func updatePublicProfile(json: Data) async throws -> Data {
        try await sendRaw("PATCH", "/me", contentType: "application/json", body: json)
    }

    /// `PUT /me/avatar` with a JPEG from `AvatarImage.jpegData(from:)`.
    func uploadAvatar(jpeg: Data) async throws {
        _ = try await sendRaw("PUT", "/me/avatar", contentType: "image/jpeg", body: jpeg)
    }

    func deleteAvatar() async throws {
        try await delete("/me/avatar")
    }

    func searchUsers(query: String) async throws -> [PublicProfile] {
        var components = URLComponents()
        components.queryItems = [URLQueryItem(name: "q", value: query)]
        // URLComponents leaves "+" alone, and the API would read it as a space.
        let encoded = (components.percentEncodedQuery ?? "").replacingOccurrences(of: "+", with: "%2B")
        return try await get("/users/search?\(encoded)")
    }

    func fetchPublicProfile(id: UUID) async throws -> PublicProfile {
        try await get("/users/\(id.uuidString.lowercased())")
    }

    func fetchAvatar(userID: UUID) async throws -> Data {
        try await sendRaw("GET", "/users/\(userID.uuidString.lowercased())/avatar", contentType: nil, body: nil)
    }

    /// A request AuthKit has no helper for (PATCH, a non-JSON body, a non-JSON
    /// response), with the same auth and the same 409 → `APIError.conflict`.
    func sendRaw(_ method: String, _ path: String, contentType: String?, body: Data?) async throws -> Data {
        guard let url = URL(string: AuthKit.config.apiBaseURL + path) else {
            throw APIError.invalidURL(AuthKit.config.apiBaseURL + path)
        }
        var request = makeRequest(url: url)
        request.httpMethod = method
        if let contentType {
            request.setValue(contentType, forHTTPHeaderField: "Content-Type")
        }
        request.httpBody = body
        if let token = await MainActor.run(body: { AuthManager.shared.currentJWT }) {
            request.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
        }
        let (data, response) = try await URLSession.shared.data(for: request)
        let status = (response as? HTTPURLResponse)?.statusCode ?? 0
        let message = String(data: data, encoding: .utf8)?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        if status == 409 {
            throw APIError.conflict(message)
        }
        guard (200..<300).contains(status) else {
            throw APIError.httpError(status, message)
        }
        return data
    }
}

/// What the public-profile screens read and write, so UI tests can run them
/// without a backend (`--ui-testing-social`).
protocol PublicProfileSource {
    func update(_ update: PublicProfileUpdate) async throws -> UserProfile
    func uploadAvatar(jpeg: Data) async throws
    func deleteAvatar() async throws
    func fetchOwnProfile() async throws -> UserProfile
    /// Whether `handle` (normalized) is free for the user `ownID`.
    func isHandleAvailable(_ handle: String, ownID: UUID) async throws -> Bool
    func avatar(userID: UUID) async throws -> Data
}

struct APIPublicProfileSource: PublicProfileSource {
    func update(_ update: PublicProfileUpdate) async throws -> UserProfile {
        let data = try await APIClient.shared.updatePublicProfile(json: JSONEncoder().encode(update))
        return try JSONDecoder().decode(UserProfile.self, from: data)
    }

    func uploadAvatar(jpeg: Data) async throws {
        try await APIClient.shared.uploadAvatar(jpeg: jpeg)
    }

    func deleteAvatar() async throws {
        try await APIClient.shared.deleteAvatar()
    }

    func fetchOwnProfile() async throws -> UserProfile {
        try await APIClient.shared.fetchUserProfile()
    }

    /// There is no availability endpoint: search sorts an exact handle match
    /// first, so a taken handle is in the results. A user hidden from search
    /// (a block either way) still holds theirs, and saving then answers 409.
    func isHandleAvailable(_ handle: String, ownID: UUID) async throws -> Bool {
        let results = try await APIClient.shared.searchUsers(query: handle)
        return !results.contains { $0.handle == handle && $0.id != ownID }
    }

    func avatar(userID: UUID) async throws -> Data {
        try await APIClient.shared.fetchAvatar(userID: userID)
    }
}

enum PublicProfileSources {
    /// The API, unless a UI test launched with `--ui-testing-social`.
    static var current: PublicProfileSource {
        SocialUITestStub.isEnabled ? SocialUITestStub.shared : APIPublicProfileSource()
    }
}

// MARK: - Follows (#2547)

extension APIClient {
    func follow(userID: UUID) async throws -> Follow {
        try await post("/users/\(userID.uuidString.lowercased())/follow")
    }

    func unfollow(userID: UUID) async throws {
        try await delete("/users/\(userID.uuidString.lowercased())/follow")
    }

    func fetchFollowRequests() async throws -> [FollowRequest] {
        try await get("/follow-requests")
    }

    func acceptFollowRequest(id: UUID) async throws -> Follow {
        try await post("/follow-requests/\(id.uuidString.lowercased())/accept")
    }

    func declineFollowRequest(id: UUID) async throws {
        struct Empty: Encodable {}
        try await post("/follow-requests/\(id.uuidString.lowercased())/decline", body: Empty())
    }

    /// `kind` is "followers" or "following".
    func fetchFollowPage(userID: UUID, kind: String, limit: Int, offset: Int) async throws -> FollowPage {
        try await get("/users/\(userID.uuidString.lowercased())/\(kind)?limit=\(limit)&offset=\(offset)")
    }
}

/// What the social screens (someone's profile, requests, follow lists, Find
/// People) read and write, so UI tests can run them against
/// `SocialUITestStub`'s copy of the staging persona graph.
protocol SocialSource {
    func profile(id: UUID) async throws -> PublicProfile
    func search(_ query: String) async throws -> [PublicProfile]
    func follow(_ userID: UUID) async throws -> Follow
    func unfollow(_ userID: UUID) async throws
    func followRequests() async throws -> [FollowRequest]
    func accept(requestID: UUID) async throws -> Follow
    func decline(requestID: UUID) async throws
    func page(_ kind: FollowListKind, of userID: UUID, limit: Int, offset: Int) async throws -> FollowPage
    func block(_ userID: UUID) async throws
    func blockedUsers() async throws -> [BlockedUser]
    func unblock(_ userID: UUID) async throws
    func report(_ userID: UUID, surface: ReportSurface, reason: String) async throws
}

enum FollowListKind: String, Sendable {
    case followers
    case following

    var title: String {
        switch self {
        case .followers: return "Followers"
        case .following: return "Following"
        }
    }
}

struct APISocialSource: SocialSource {
    func profile(id: UUID) async throws -> PublicProfile {
        try await APIClient.shared.fetchPublicProfile(id: id)
    }

    func search(_ query: String) async throws -> [PublicProfile] {
        try await APIClient.shared.searchUsers(query: query)
    }

    func follow(_ userID: UUID) async throws -> Follow {
        try await APIClient.shared.follow(userID: userID)
    }

    func unfollow(_ userID: UUID) async throws {
        try await APIClient.shared.unfollow(userID: userID)
    }

    func followRequests() async throws -> [FollowRequest] {
        try await APIClient.shared.fetchFollowRequests()
    }

    func accept(requestID: UUID) async throws -> Follow {
        try await APIClient.shared.acceptFollowRequest(id: requestID)
    }

    func decline(requestID: UUID) async throws {
        try await APIClient.shared.declineFollowRequest(id: requestID)
    }

    func page(_ kind: FollowListKind, of userID: UUID, limit: Int, offset: Int) async throws -> FollowPage {
        try await APIClient.shared.fetchFollowPage(userID: userID, kind: kind.rawValue, limit: limit, offset: offset)
    }

    func block(_ userID: UUID) async throws {
        try await APIClient.shared.blockUser(blockedUserId: userID.uuidString.lowercased())
    }

    func blockedUsers() async throws -> [BlockedUser] {
        try await APIClient.shared.fetchBlockedUsers()
    }

    func unblock(_ userID: UUID) async throws {
        try await APIClient.shared.unblockUser(blockedUserId: userID.uuidString.lowercased())
    }

    /// A profile report has no coaching relationship; the API needs one only
    /// for reports about a piece of content.
    func report(_ userID: UUID, surface: ReportSurface, reason: String) async throws {
        try await APIClient.shared.reportUser(
            reportedUserId: userID.uuidString.lowercased(), relationshipId: "", reason: reason, surface: surface.rawValue
        )
    }
}

enum SocialSources {
    /// The API, unless a UI test launched with `--ui-testing-social`.
    static var current: SocialSource {
        SocialUITestStub.isEnabled ? SocialUITestStub.shared : APISocialSource()
    }
}
