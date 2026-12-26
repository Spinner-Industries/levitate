import Foundation

/// Stands in for the admin user endpoints when UI tests drive Settings → Admin
/// → Users. `--ui-testing-admin-users` also signs the UI-test session in as an
/// admin (see `UserSession`), so the Admin section shows.
///
/// One shared instance keeps grants made on the detail screen visible to the
/// list, as the API would, and `sentGrants` records every PUT body.
final class AdminUsersUITestStub: AdminUserSource {
    static let launchArgument = "--ui-testing-admin-users"

    static var isEnabled: Bool {
        ProcessInfo.processInfo.arguments.contains(launchArgument)
    }

    static let shared = AdminUsersUITestStub()

    /// Each `setEntitlements` body, in order.
    private(set) var sentGrants: [[AdminEntitlementGrant]] = []

    private var details: [AdminUserDetail] = [
        AdminUserDetail(user: AdminUser(
            id: "ui-ada", name: "Ada Lifter", email: "ada@ui-testing.invalid", role: .user,
            signInMethod: "password", suspendedAt: nil, suspensionReason: nil, effectiveEntitlements: []
        ), entitlementRows: []),
        AdminUserDetail(user: AdminUser(
            id: "ui-ben", name: "Ben Buyer", email: "ben@ui-testing.invalid", role: .user,
            signInMethod: "apple", suspendedAt: nil, suspensionReason: nil,
            effectiveEntitlements: [AdminEntitlement(axis: "ai", tier: "limited", expiresAt: nil, source: "purchase")]
        ), entitlementRows: [AdminEntitlement(axis: "ai", tier: "limited", expiresAt: nil, source: "purchase")]),
    ]

    func listUsers(query: String) async throws -> AdminUserPage {
        let users = details.map(\.user).filter {
            query.isEmpty || "\($0.name) \($0.email)".localizedCaseInsensitiveContains(query)
        }
        return AdminUserPage(users: users, total: users.count)
    }

    func fetchUser(id: String) async throws -> AdminUserDetail {
        guard let detail = details.first(where: { $0.user.id == id }) else { throw URLError(.fileDoesNotExist) }
        return detail
    }

    func setEntitlements(id: String, grants: [AdminEntitlementGrant]) async throws -> AdminUserDetail {
        sentGrants.append(grants)
        return try update(id) { rows in
            for grant in grants {
                rows.removeAll { $0.axis == grant.axis && $0.source == "admin" }
                rows.append(AdminEntitlement(axis: grant.axis, tier: grant.tier, expiresAt: grant.expiresAt, source: "admin"))
            }
        }
    }

    func removeEntitlement(id: String, axis: String) async throws -> AdminUserDetail {
        try update(id) { rows in rows.removeAll { $0.axis == axis && $0.source == "admin" } }
    }

    /// Applies `change` to the user's rows and recomputes the effective tier
    /// per axis the way the API does: the highest-ranked row wins. The level
    /// follows as the API derives it: any coaching is Coach, features Plus.
    private func update(_ id: String, _ change: (inout [AdminEntitlement]) -> Void) throws -> AdminUserDetail {
        guard let index = details.firstIndex(where: { $0.user.id == id }) else { throw URLError(.fileDoesNotExist) }
        var detail = details[index]
        change(&detail.entitlementRows)
        detail.user.effectiveEntitlements = EntitlementAxis.all.compactMap { axis in
            detail.entitlementRows.filter { $0.axis == axis.id }
                .max { (axis.tiers.firstIndex(of: $0.tier) ?? -1) < (axis.tiers.firstIndex(of: $1.tier) ?? -1) }
        }
        details[index] = detail
        return detail
    }
}
