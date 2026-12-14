import AuthKit
import Foundation

extension APIClient {
    func fetchAdminUserReports() async throws -> [UserReport] {
        try await get("/admin/user-reports")
    }

    func fetchAdminBlockedAccounts() async throws -> [BlockedAccount] {
        try await get("/admin/user-blocks")
    }

    func resolveAdminUserReport(id: String, action: String) async throws -> UserReport {
        struct Body: Encodable { let action: String }
        return try await put("/admin/user-reports/\(id)", body: Body(action: action))
    }
}
