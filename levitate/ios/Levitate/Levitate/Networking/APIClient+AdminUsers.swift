import Foundation
import AuthKit

extension APIClient {
    /// Users whose name or email matches `query`, newest first, with their
    /// effective tiers.
    func fetchAdminUsers(query: String = "") async throws -> AdminUserPage {
        let trimmed = query.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return try await get("/admin/users") }
        let encoded = trimmed.addingPercentEncoding(withAllowedCharacters: Self.adminQueryAllowed) ?? ""
        return try await get("/admin/users?q=\(encoded)")
    }

    // Encode all but unreserved characters so "&" or "+" in a search stays in it.
    nonisolated private static let adminQueryAllowed = CharacterSet(
        charactersIn: "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-._~"
    )

    func fetchAdminUser(id: String) async throws -> AdminUserDetail {
        try await get("/admin/users/\(id)")
    }

    /// Upserts admin-sourced tiers; rows from purchases and invites are untouched.
    func setAdminUserEntitlements(id: String, grants: [AdminEntitlementGrant]) async throws -> AdminUserDetail {
        try await put("/admin/users/\(id)/entitlements", body: grants)
    }

    /// Deletes only the admin-sourced row on `axis`.
    func removeAdminUserEntitlement(id: String, axis: String) async throws -> AdminUserDetail {
        try await delete("/admin/users/\(id)/entitlements/\(axis)")
        return try await fetchAdminUser(id: id)
    }
}

/// Where the admin Users views get users: the API, or a stub under UI tests.
protocol AdminUserSource {
    func listUsers(query: String) async throws -> AdminUserPage
    func fetchUser(id: String) async throws -> AdminUserDetail
    func setEntitlements(id: String, grants: [AdminEntitlementGrant]) async throws -> AdminUserDetail
    func removeEntitlement(id: String, axis: String) async throws -> AdminUserDetail
}

struct APIAdminUserSource: AdminUserSource {
    func listUsers(query: String) async throws -> AdminUserPage {
        try await APIClient.shared.fetchAdminUsers(query: query)
    }

    func fetchUser(id: String) async throws -> AdminUserDetail {
        try await APIClient.shared.fetchAdminUser(id: id)
    }

    func setEntitlements(id: String, grants: [AdminEntitlementGrant]) async throws -> AdminUserDetail {
        try await APIClient.shared.setAdminUserEntitlements(id: id, grants: grants)
    }

    func removeEntitlement(id: String, axis: String) async throws -> AdminUserDetail {
        try await APIClient.shared.removeAdminUserEntitlement(id: id, axis: axis)
    }
}

enum AdminUserSources {
    /// The API, unless a UI test launched with `--ui-testing-admin-users`.
    static var current: AdminUserSource {
        AdminUsersUITestStub.isEnabled ? AdminUsersUITestStub.shared : APIAdminUserSource()
    }
}
