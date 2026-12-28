import AuthKit
import Foundation
import UIKit

/// Stands in for the profile and follow APIs when UI tests drive the social
/// screens.
///
/// `--ui-testing` opens `MainTabView` with no backend and no profile, so the
/// Profile tab has nothing to edit. Launching with `--ui-testing-social` as
/// well signs in a user who has no handle yet and an avatar already
/// uploaded, and answers from memory. "taken_handle" is the one handle someone
/// else holds.
///
/// The other users are the staging seed's social personas with its follow graph
/// (`seed/staging.go`): Bea Basic and Pat Pro follow each other, Ada Admin
/// follows Pat, and Bea's request to Ada is pending. Pat has Approve Followers
/// off. Bea and Pat are on the weekly board; Ada is not.
/// `--ui-testing-social-user=basic|pro|admin` signs in as that persona
/// instead — the stub's stand-in for staging's impersonation.
///
/// The graph is saved in UserDefaults so a test can relaunch as another
/// persona and see what the last one did: `--ui-testing-social-keep` keeps it,
/// and without that every launch starts from the seed.
@MainActor
final class SocialUITestStub: PublicProfileSource, SocialSource {
    static let launchArgument = "--ui-testing-social"
    static let userArgumentPrefix = "--ui-testing-social-user="
    static let keepArgument = "--ui-testing-social-keep"
    static let takenHandle = "taken_handle"

    static var isEnabled: Bool {
        ProcessInfo.processInfo.arguments.contains(launchArgument)
    }

    static let shared = SocialUITestStub()

    struct Persona {
        let key: String
        let id: UUID
        let handle: String
        let displayName: String
        let bio: String
        let followApproval: Bool
        let boardOptIn: Bool
    }

    static let personas = [
        Persona(key: "basic", id: UUID(uuidString: "00000000-0000-0000-0000-000000000002")!,
                handle: "persona_basic", displayName: "Bea Basic", bio: "Plus member. Friends with Pat Pro.", followApproval: true,
                boardOptIn: true),
        Persona(key: "pro", id: UUID(uuidString: "00000000-0000-0000-0000-000000000003")!,
                handle: "persona_pro", displayName: "Pat Pro", bio: "Anyone can follow me.", followApproval: false,
                boardOptIn: true),
        Persona(key: "admin", id: UUID(uuidString: "00000000-0000-0000-0000-000000000004")!,
                handle: "persona_admin", displayName: "Ada Admin", bio: "Has a follow request waiting.", followApproval: true,
                boardOptIn: false),
    ]

    private struct Edge: Codable {
        let id: UUID
        let follower: UUID
        let followee: UUID
        var status: String
    }

    private static let edgesKey = "SocialUITestStub.edges_v1"
    private static let blocksKey = "SocialUITestStub.blocks_v1"

    private static func seededEdges() -> [Edge] {
        let basic = personas[0].id, pro = personas[1].id, admin = personas[2].id
        return [
            Edge(id: UUID(), follower: basic, followee: pro, status: "active"),
            Edge(id: UUID(), follower: pro, followee: basic, status: "active"),
            Edge(id: UUID(), follower: admin, followee: pro, status: "active"),
            Edge(id: UUID(), follower: basic, followee: admin, status: "pending"),
        ]
    }

    private var edges: [Edge]
    /// Blocks as [blocker, blocked], newest first, saved with the graph.
    private var blocks: [[UUID]] = []
    /// The signed-in user's invites, newest first, for this launch only.
    private var ownInvites: [Invite] = []

    private(set) var signedInProfile: UserProfile

    init() {
        let arguments = ProcessInfo.processInfo.arguments
        let key = arguments.first { $0.hasPrefix(Self.userArgumentPrefix) }?.dropFirst(Self.userArgumentPrefix.count)
        if let persona = Self.personas.first(where: { $0.key == key.map(String.init) }) {
            signedInProfile = Self.userProfile(
                id: persona.id, name: persona.displayName, email: "persona.\(persona.key)@ui-testing.invalid",
                avatarUpdatedAt: persona.key == "admin" ? nil : "2026-01-01T00:00:00Z"
            )
            signedInProfile.handle = persona.handle
            signedInProfile.displayName = persona.displayName
            signedInProfile.bio = persona.bio
            signedInProfile.followApproval = persona.followApproval
            signedInProfile.boardOptIn = persona.boardOptIn
        } else {
            signedInProfile = Self.userProfile(
                id: UUID(uuidString: "00000000-0000-0000-0000-0000000000c1")!,
                name: "UI Test Social User", email: "social-user@ui-testing.invalid",
                avatarUpdatedAt: "2026-01-01T00:00:00Z"
            )
        }
        if arguments.contains(Self.keepArgument),
           let data = UserDefaults.standard.data(forKey: Self.edgesKey),
           let saved = try? JSONDecoder().decode([Edge].self, from: data) {
            edges = saved
            if let data = UserDefaults.standard.data(forKey: Self.blocksKey),
               let saved = try? JSONDecoder().decode([[UUID]].self, from: data) {
                blocks = saved
            }
        } else {
            edges = Self.seededEdges()
            saveEdges()
        }
    }

    private static func userProfile(id: UUID, name: String, email: String, avatarUpdatedAt: String?) -> UserProfile {
        UserProfile(
            id: id,
            name: name,
            email: email,
            role: .user,
            createdAt: "2026-01-01T00:00:00Z",
            termsAcceptedAt: "2026-01-01T00:00:00Z",
            suspendedAt: nil,
            suspensionReason: nil,
            onboardingCompletedAt: "2026-01-01T00:00:00Z",
            followApproval: true,
            activityVisibility: ActivityVisibility.followers.rawValue,
            avatarUpdatedAt: avatarUpdatedAt
        )
    }

    private func saveEdges() {
        if let data = try? JSONEncoder().encode(edges) {
            UserDefaults.standard.set(data, forKey: Self.edgesKey)
        }
        if let data = try? JSONEncoder().encode(blocks) {
            UserDefaults.standard.set(data, forKey: Self.blocksKey)
        }
    }

    func update(_ update: PublicProfileUpdate) async throws -> UserProfile {
        if update.handle == Self.takenHandle {
            throw APIError.conflict("handle is taken")
        }
        if let handle = update.handle { signedInProfile.handle = handle }
        if let name = update.displayName { signedInProfile.displayName = name.isEmpty ? nil : name }
        if let bio = update.bio { signedInProfile.bio = bio.isEmpty ? nil : bio }
        if let approval = update.followApproval { signedInProfile.followApproval = approval }
        if let visibility = update.activityVisibility { signedInProfile.activityVisibility = visibility }
        if let share = update.shareWorkoutsByDefault { signedInProfile.shareWorkoutsByDefault = share }
        if let cards = update.publicCards { signedInProfile.publicCards = cards }
        if let board = update.boardOptIn { signedInProfile.boardOptIn = board }
        if let gymStats = update.includeInGymStats { signedInProfile.includeInGymStats = gymStats }
        return signedInProfile
    }

    func uploadAvatar(jpeg: Data) async throws {
        signedInProfile.avatarUpdatedAt = ISO8601DateFormatter().string(from: Date())
    }

    func deleteAvatar() async throws {
        signedInProfile.avatarUpdatedAt = nil
    }

    func fetchOwnProfile() async throws -> UserProfile { signedInProfile }

    func isHandleAvailable(_ handle: String, ownID: UUID) async throws -> Bool {
        handle != Self.takenHandle && !Self.personas.contains { $0.handle == handle && $0.id != ownID }
    }

    /// A plain coloured square: enough for the header to show an image.
    func avatar(userID: UUID) async throws -> Data {
        let format = UIGraphicsImageRendererFormat()
        format.scale = 1
        let image = UIGraphicsImageRenderer(size: CGSize(width: 64, height: 64), format: format).image { context in
            UIColor.systemTeal.setFill()
            context.fill(CGRect(x: 0, y: 0, width: 64, height: 64))
        }
        return image.pngData() ?? Data()
    }

    // MARK: - SocialSource

    private var me: UUID { signedInProfile.id }

    private func notFound() -> APIError { APIError.httpError(404, "not found") }

    private func isBlocked(_ a: UUID, _ b: UUID) -> Bool {
        blocks.contains([a, b]) || blocks.contains([b, a])
    }

    private func approves(_ id: UUID) -> Bool {
        if id == me { return signedInProfile.followApproval ?? true }
        return Self.personas.first { $0.id == id }?.followApproval ?? true
    }

    private func publicProfile(_ id: UUID) throws -> PublicProfile {
        guard !isBlocked(me, id) else { throw notFound() }
        return try unfilteredProfile(id)
    }

    /// The profile whether or not a block stands between it and the viewer.
    private func unfilteredProfile(_ id: UUID) throws -> PublicProfile {
        let active = edges.filter { $0.status == "active" }
        var result: PublicProfile
        if id == me {
            result = PublicProfile(
                id: id, handle: signedInProfile.handle, displayName: signedInProfile.displayName, bio: signedInProfile.bio,
                followApproval: approves(id), avatarUpdatedAt: signedInProfile.avatarUpdatedAt,
                followerCount: 0, followingCount: 0, followStatus: nil
            )
        } else if let persona = Self.personas.first(where: { $0.id == id }) {
            result = PublicProfile(
                id: id, handle: persona.handle, displayName: persona.displayName, bio: persona.bio,
                followApproval: persona.followApproval,
                avatarUpdatedAt: persona.key == "admin" ? nil : "2026-01-01T00:00:00Z",
                followerCount: 0, followingCount: 0, followStatus: nil
            )
        } else {
            throw notFound()
        }
        result.followerCount = active.filter { $0.followee == id }.count
        result.followingCount = active.filter { $0.follower == id }.count
        result.followStatus = edges.first { $0.follower == me && $0.followee == id }?.status
        return result
    }

    func profile(id: UUID) async throws -> PublicProfile {
        try publicProfile(id)
    }

    func search(_ query: String) async throws -> [PublicProfile] {
        let q = HandleRules.normalize(query)
        var ids = Self.personas.filter {
            $0.handle.hasPrefix(q) || $0.displayName.lowercased().contains(q)
        }.map(\.id)
        if let handle = signedInProfile.handle, handle.hasPrefix(q), !ids.contains(me) {
            ids.append(me)
        }
        return ids.compactMap { try? publicProfile($0) }
    }

    func follow(_ userID: UUID) async throws -> Follow {
        _ = try publicProfile(userID)
        if let existing = edges.first(where: { $0.follower == me && $0.followee == userID }) {
            return Follow(id: existing.id, followerID: me, followeeID: userID, status: existing.status)
        }
        let edge = Edge(id: UUID(), follower: me, followee: userID, status: approves(userID) ? "pending" : "active")
        edges.append(edge)
        saveEdges()
        return Follow(id: edge.id, followerID: me, followeeID: userID, status: edge.status)
    }

    func unfollow(_ userID: UUID) async throws {
        edges.removeAll { $0.follower == me && $0.followee == userID }
        saveEdges()
    }

    func followRequests() async throws -> [FollowRequest] {
        edges.filter { $0.followee == me && $0.status == "pending" }.compactMap { edge in
            (try? publicProfile(edge.follower)).map { FollowRequest(id: edge.id, user: $0) }
        }
    }

    func accept(requestID: UUID) async throws -> Follow {
        guard let index = edges.firstIndex(where: { $0.id == requestID && $0.followee == me && $0.status == "pending" }) else {
            throw notFound()
        }
        edges[index].status = "active"
        saveEdges()
        let edge = edges[index]
        return Follow(id: edge.id, followerID: edge.follower, followeeID: me, status: edge.status)
    }

    func decline(requestID: UUID) async throws {
        guard edges.contains(where: { $0.id == requestID && $0.followee == me && $0.status == "pending" }) else {
            throw notFound()
        }
        edges.removeAll { $0.id == requestID }
        saveEdges()
    }

    func page(_ kind: FollowListKind, of userID: UUID, limit: Int, offset: Int) async throws -> FollowPage {
        _ = try publicProfile(userID)
        let following = edges.contains { $0.follower == me && $0.followee == userID && $0.status == "active" }
        if userID != me && approves(userID) && !following {
            throw APIError.httpError(403, "follow lists are private")
        }
        let ids = edges.filter { $0.status == "active" }.compactMap { edge -> UUID? in
            switch kind {
            case .followers: return edge.followee == userID ? edge.follower : nil
            case .following: return edge.follower == userID ? edge.followee : nil
            }
        }
        let users = ids.compactMap { try? publicProfile($0) }
        return FollowPage(users: Array(users.dropFirst(offset).prefix(limit)), total: users.count)
    }

    /// Whether the signed-in user and `userID` actively follow each other,
    /// as the weekly board counts friends.
    func isFriend(_ userID: UUID) -> Bool {
        !isBlocked(me, userID)
            && edges.contains { $0.follower == me && $0.followee == userID && $0.status == "active" }
            && edges.contains { $0.follower == userID && $0.followee == me && $0.status == "active" }
    }

    func block(_ userID: UUID) async throws {
        if !blocks.contains([me, userID]) { blocks.insert([me, userID], at: 0) }
        edges.removeAll { ($0.follower == me && $0.followee == userID) || ($0.follower == userID && $0.followee == me) }
        saveEdges()
    }

    func blockedUsers() async throws -> [BlockedUser] {
        blocks.filter { $0[0] == me }.compactMap { pair in (try? unfilteredProfile(pair[1])).map { BlockedUser(user: $0) } }
    }

    func unblock(_ userID: UUID) async throws {
        guard blocks.contains([me, userID]) else { throw notFound() }
        blocks.removeAll { $0 == [me, userID] }
        saveEdges()
    }

    func report(_ userID: UUID, surface: ReportSurface, reason: String) async throws {}

    /// Whether `a` and `b` actively follow each other, with no block between
    /// them: who a workout can be sent to.
    func isMutual(_ a: UUID, _ b: UUID) -> Bool {
        !isBlocked(a, b) && [(a, b), (b, a)].allSatisfy { follower, followee in
            edges.contains { $0.status == "active" && $0.follower == follower && $0.followee == followee }
        }
    }
}

// MARK: - InviteSource

extension SocialUITestStub: InviteSource {
    /// The one code the stub treats as expired; every other code is an
    /// invite from Ada Admin carrying Plus.
    static let expiredInviteCode = "EXPRDCDE"

    /// Redeems as the API does: the inviter and the signed-in user follow
    /// each other, whatever was pending between them.
    func redeem(code: String) async throws -> RedeemedInvite {
        if code == Self.expiredInviteCode {
            throw APIError.httpError(410, "invite has expired")
        }
        let inviter = Self.personas[2].id
        if inviter == me {
            throw APIError.httpError(400, "cannot redeem your own invite")
        }
        edges.removeAll { ($0.follower == me && $0.followee == inviter) || ($0.follower == inviter && $0.followee == me) }
        edges.append(Edge(id: UUID(), follower: me, followee: inviter, status: "active"))
        edges.append(Edge(id: UUID(), follower: inviter, followee: me, status: "active"))
        saveEdges()
        return try RedeemedInvite(code: code, inviter: publicProfile(inviter),
                                  grants: [InviteGrant(axis: "features", tier: "plus")])
    }

    func invites() async throws -> [Invite] { ownInvites }

    /// A fresh invite with a code from the API's alphabet, 30 days out.
    func create(_ invite: NewInvite) async throws -> Invite {
        if !invite.grants.isEmpty && signedInProfile.role != .admin {
            throw APIError.httpError(403, "only admins can attach grants to an invite")
        }
        let alphabet = Array("ABCDEFGHJKLMNPQRSTUVWXYZ23456789")
        let code = String((0..<8).map { _ in alphabet.randomElement()! })
        let formatter = ISO8601DateFormatter()
        let created = Invite(
            code: code, grants: invite.grants, maxUses: invite.maxUses, uses: 0,
            expiresAt: formatter.string(from: Date().addingTimeInterval(30 * 24 * 60 * 60)),
            createdAt: formatter.string(from: Date()), redemptions: []
        )
        ownInvites.insert(created, at: 0)
        return created
    }

    func delete(code: String) async throws {
        guard ownInvites.contains(where: { $0.code == code }) else { throw notFound() }
        ownInvites.removeAll { $0.code == code }
    }
}
