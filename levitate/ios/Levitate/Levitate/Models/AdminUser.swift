import Foundation

/// One `user_entitlements` row, or an effective tier, as the admin user
/// endpoints return it (ADR 060).
struct AdminEntitlement: Codable, Hashable {
    var axis: String
    var tier: String
    var expiresAt: String?
    var source: String
    var updatedAt: String?

    enum CodingKeys: String, CodingKey {
        case axis, tier, source
        case expiresAt = "expires_at"
        case updatedAt = "updated_at"
    }
}

/// One row of `GET /admin/users`.
struct AdminUser: Codable, Identifiable, Hashable {
    let id: String
    var name: String
    var email: String
    var role: UserRole
    var signInMethod: String
    var suspendedAt: String?
    var suspensionReason: String?
    var effectiveEntitlements: [AdminEntitlement]

    enum CodingKeys: String, CodingKey {
        case id, name, email, role
        case signInMethod = "sign_in_method"
        case suspendedAt = "suspended_at"
        case suspensionReason = "suspension_reason"
        case effectiveEntitlements = "effective_entitlements"
    }

    /// The list row's line: "Features plus · Coaching seats 10", in axis
    /// order, or "No grants". Grants unlock nothing (ADR 069).
    var tierSummary: String {
        let parts = EntitlementAxis.all.compactMap { axis in
            effectiveEntitlements.first { $0.axis == axis.id }.map { "\(axis.label) \($0.tier)" }
        }
        return parts.isEmpty ? "No grants" : parts.joined(separator: " · ")
    }
}

struct AdminUserPage: Codable {
    var users: [AdminUser]
    var total: Int
}

/// `GET /admin/users/{id}`: the list row plus every stored entitlement row.
struct AdminUserDetail: Codable {
    var user: AdminUser
    var entitlementRows: [AdminEntitlement]

    enum CodingKeys: String, CodingKey {
        case entitlementRows = "entitlement_rows"
    }

    init(user: AdminUser, entitlementRows: [AdminEntitlement]) {
        self.user = user
        self.entitlementRows = entitlementRows
    }

    init(from decoder: Decoder) throws {
        user = try AdminUser(from: decoder)
        entitlementRows = try decoder.container(keyedBy: CodingKeys.self).decode([AdminEntitlement].self, forKey: .entitlementRows)
    }

    func encode(to encoder: Encoder) throws {
        try user.encode(to: encoder)
        var container = encoder.container(keyedBy: CodingKeys.self)
        try container.encode(entitlementRows, forKey: .entitlementRows)
    }

    func effective(_ axis: String) -> AdminEntitlement? {
        user.effectiveEntitlements.first { $0.axis == axis }
    }

    /// The admin-granted row on `axis`, the only one the editor changes.
    func adminGrant(_ axis: String) -> AdminEntitlement? {
        entitlementRows.first { $0.axis == axis && $0.source == "admin" }
    }
}

/// The axes and tiers an admin can grant, matching the API's allow-list and
/// the web panel.
struct EntitlementAxis: Identifiable, Hashable {
    let id: String
    let label: String
    let tiers: [String]

    static let all = [
        EntitlementAxis(id: "features", label: "Features", tiers: ["plus"]),
        EntitlementAxis(id: "ai", label: "AI", tiers: ["limited", "full"]),
        EntitlementAxis(id: "coaching", label: "Coaching seats", tiers: ["4", "10", "25"]),
    ]
}

/// One item of the `PUT /admin/users/{id}/entitlements` body.
struct AdminEntitlementGrant: Codable, Equatable {
    var axis: String
    var tier: String
    var expiresAt: String?

    enum CodingKeys: String, CodingKey {
        case axis, tier
        case expiresAt = "expires_at"
    }

    /// The end of `date`'s day in `calendar`, as the UTC timestamp the web
    /// panel sends for the same day: "2027-01-31T23:59:59Z".
    static func expiry(endOf date: Date, calendar: Calendar = .current) -> String {
        let day = calendar.dateComponents([.year, .month, .day], from: date)
        return String(format: "%04d-%02d-%02dT23:59:59Z", day.year ?? 0, day.month ?? 0, day.day ?? 0)
    }

    /// The day an expiry falls on, in `calendar`, for the date picker.
    static func day(of expiry: String, calendar: Calendar = .current) -> Date? {
        let parts = expiry.prefix(10).split(separator: "-").compactMap { Int($0) }
        guard parts.count == 3 else { return nil }
        return calendar.date(from: DateComponents(year: parts[0], month: parts[1], day: parts[2]))
    }
}
