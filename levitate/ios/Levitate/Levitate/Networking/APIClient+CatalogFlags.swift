import AuthKit
import Foundation

extension APIClient {
    func fetchAdminCatalogFlags() async throws -> [CatalogFlag] {
        try await get("/admin/catalog-flags")
    }

    @discardableResult
    func resolveAdminCatalogFlag(id: String, action: String) async throws -> CatalogFlag {
        struct Body: Encodable { let action: String }
        return try await put("/admin/catalog-flags/\(id)", body: Body(action: action))
    }

    /// A 409 (this user already has an open flag on the exercise) throws `APIError.conflict`.
    @discardableResult
    func flagExercise(id: String, category: CatalogFlagCategory, reason: String) async throws -> CatalogFlag {
        struct Body: Encodable { let category: String; let reason: String }
        return try await post("/exercises/\(id)/flag", body: Body(category: category.rawValue, reason: reason))
    }
}
