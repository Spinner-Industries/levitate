import Foundation
import Security

/// A tier an admin's invite gives whoever redeems it (ADR 060).
struct InviteGrant: Codable, Sendable, Equatable {
    var axis: String
    var tier: String

    /// How the admin invite list names a grant.
    var title: String {
        switch axis {
        // pro is retired and reads as Plus (ADR 064).
        case "features": return "Levitate Plus"
        case "ai": return tier == "full" ? "AI Coach (Full)" : "AI Coach (Limited)"
        case "coaching": return "Coaching (\(tier) clients)"
        default: return "\(axis.capitalized) \(tier)"
        }
    }
}

/// `POST /invites/redeem`: the inviter, now followed both ways, and the
/// grants applied.
struct RedeemedInvite: Codable, Sendable, Equatable {
    var code: String
    var inviter: PublicProfile
    var grants: [InviteGrant]
}

/// Invite codes and the links that carry them, matching the API's
/// `db.ValidInviteCode`: eight characters, no 0, O, 1 or I.
enum InviteCode {
    private static let alphabet = Set("ABCDEFGHJKLMNPQRSTUVWXYZ23456789")

    /// The code as the API stores it — trimmed and upper-cased — or nil when
    /// `raw` cannot be one.
    static func normalize(_ raw: String) -> String? {
        let code = raw.trimmingCharacters(in: .whitespacesAndNewlines).uppercased()
        guard code.count == 8, code.allSatisfy(alphabet.contains) else { return nil }
        return code
    }

    /// The code in an invite link, `https://<host>/i/<code>`, or nil for any
    /// other URL.
    static func code(from url: URL, hosts: Set<String> = WebHost.linkHosts) -> String? {
        guard url.scheme == "https", let host = url.host?.lowercased(), hosts.contains(host) else { return nil }
        let parts = url.pathComponents.filter { $0 != "/" }
        guard parts.count == 2, parts[0] == "i" else { return nil }
        return normalize(parts[1])
    }
}

/// Where an invite code from a link or the code field waits until someone is
/// signed in to redeem it.
protocol PendingInviteStore {
    func load() -> String?
    func save(_ code: String)
    func clear()
}

/// The keychain, so a code survives the sign-in in between and a relaunch.
struct KeychainPendingInviteStore: PendingInviteStore {
    static let liveAccount = "ScotSpinner.Levitate.pendingInvite"
    static let uiTestingAccount = "ScotSpinner.Levitate.pendingInvite.uiTesting"

    let account: String

    func load() -> String? {
        let query: [String: Any] = [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrAccount as String: account,
            kSecReturnData as String: true,
            kSecMatchLimit as String: kSecMatchLimitOne,
        ]
        var item: AnyObject?
        guard SecItemCopyMatching(query as CFDictionary, &item) == errSecSuccess,
              let data = item as? Data else { return nil }
        return String(data: data, encoding: .utf8)
    }

    func save(_ code: String) {
        clear()
        let query: [String: Any] = [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrAccount as String: account,
            kSecValueData as String: Data(code.utf8),
            kSecAttrAccessible as String: kSecAttrAccessibleAfterFirstUnlock,
        ]
        SecItemAdd(query as CFDictionary, nil)
    }

    func clear() {
        let query: [String: Any] = [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrAccount as String: account,
        ]
        SecItemDelete(query as CFDictionary)
    }
}

/// One of the user's invites from `GET /invites` (#2562).
struct Invite: Codable, Sendable, Identifiable, Equatable {
    var code: String
    var grants: [InviteGrant]
    var maxUses: Int
    var uses: Int
    var expiresAt: String
    var createdAt: String
    var redemptions: [InviteRedemption]

    var id: String { code }

    enum CodingKeys: String, CodingKey {
        case code, grants, uses, redemptions
        case maxUses = "max_uses"
        case expiresAt = "expires_at"
        case createdAt = "created_at"
    }

    /// The universal link for this build's host, which the landing page and
    /// the app both answer.
    var link: URL {
        Self.link(for: code)
    }

    static func link(for code: String, host: String = WebHost.current) -> URL {
        WebHost.url("/i/\(code)", host: host)
    }

    /// The short message the share sheet carries with the link.
    var shareMessage: String {
        "Join me on Levitate! Open this link, or enter code \(code) in the app."
    }

    /// "1 of 5 used".
    var usesText: String { "\(uses) of \(maxUses) used" }

    func isExpired(now: Date = Date()) -> Bool {
        guard let date = ServerDate.parse(expiresAt) else { return false }
        return date <= now
    }

    /// Whether the code still works: unexpired, with a use left.
    func isActive(now: Date = Date()) -> Bool {
        !isExpired(now: now) && uses < maxUses
    }
}

struct InviteRedemption: Codable, Sendable, Equatable {
    var redeemedAt: String
    var user: PublicProfile

    enum CodingKeys: String, CodingKey {
        case user
        case redeemedAt = "redeemed_at"
    }
}

/// The body of `POST /invites`. Grants are admin-only; the API answers 403
/// to anyone else who sends them.
struct NewInvite: Encodable, Equatable {
    var maxUses: Int = 1
    var featuresTier: String?
    var coachingSeats: String?

    var grants: [InviteGrant] {
        var grants: [InviteGrant] = []
        if let featuresTier { grants.append(InviteGrant(axis: "features", tier: featuresTier)) }
        if let coachingSeats { grants.append(InviteGrant(axis: "coaching", tier: coachingSeats)) }
        return grants
    }

    enum CodingKeys: String, CodingKey {
        case grants
        case maxUses = "max_uses"
    }

    func encode(to encoder: Encoder) throws {
        var container = encoder.container(keyedBy: CodingKeys.self)
        try container.encode(maxUses, forKey: .maxUses)
        if !grants.isEmpty { try container.encode(grants, forKey: .grants) }
    }
}
