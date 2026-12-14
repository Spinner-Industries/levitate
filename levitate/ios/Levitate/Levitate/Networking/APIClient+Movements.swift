import AuthKit
import Foundation

extension APIClient {
    func fetchMovements() async throws -> [Movement] {
        try await get("/movements")
    }

    func fetchMuscles() async throws -> [Muscle] {
        try await get("/muscles")
    }

    func adminCreateMovement(
        name: String,
        category: String,
        muscleLinks: [MuscleLink],
        icon: String,
        notes: String?,
        photoData: Data? = nil
    ) async throws -> Movement {
        struct MuscleLinkBody: Encodable {
            let name: String
            let is_primary: Bool
        }
        struct Body: Encodable {
            let name: String
            let category: String
            let muscle_links: [MuscleLinkBody]
            let icon: String
            let notes: String?
            let photo: String?
        }
        let links = muscleLinks.map { MuscleLinkBody(name: $0.name, is_primary: $0.isPrimary) }
        let photoBase64 = photoData.map { $0.base64EncodedString() }
        return try await post(
            "/admin/movements",
            body: Body(name: name, category: category, muscle_links: links, icon: icon, notes: notes, photo: photoBase64)
        )
    }

    func adminUpdateMovement(
        id: String,
        name: String,
        category: String,
        muscleLinks: [MuscleLink],
        icon: String,
        notes: String?,
        photoData: Data?,
        updatePhoto: Bool
    ) async throws -> Movement {
        struct MuscleLinkBody: Encodable {
            let name: String
            let is_primary: Bool
        }
        struct Body: Encodable {
            let name: String
            let category: String
            let muscle_links: [MuscleLinkBody]
            let icon: String
            let notes: String?
            let photo: String?  // nil = no change, "" = clear, "base64..." = new photo
        }
        let links = muscleLinks.map { MuscleLinkBody(name: $0.name, is_primary: $0.isPrimary) }
        let photoBase64: String?
        if updatePhoto {
            photoBase64 = photoData.map { $0.base64EncodedString() } ?? ""
        } else {
            photoBase64 = nil
        }
        return try await put(
            "/admin/movements/\(id)",
            body: Body(name: name, category: category, muscle_links: links, icon: icon, notes: notes, photo: photoBase64)
        )
    }

    // MARK: - User custom movements

    func fetchMyMovements() async throws -> [Movement] {
        try await get("/my-movements")
    }

    func createMovement(
        name: String,
        category: String,
        muscleLinks: [MuscleLink],
        icon: String,
        notes: String?,
        photoData: Data? = nil
    ) async throws -> Movement {
        struct MuscleLinkBody: Encodable {
            let name: String
            let is_primary: Bool
        }
        struct Body: Encodable {
            let name: String
            let category: String
            let muscle_links: [MuscleLinkBody]
            let icon: String
            let notes: String?
            let photo: String?
        }
        let links = muscleLinks.map { MuscleLinkBody(name: $0.name, is_primary: $0.isPrimary) }
        return try await post(
            "/my-movements",
            body: Body(name: name, category: category, muscle_links: links,
                       icon: icon, notes: notes, photo: photoData?.base64EncodedString())
        )
    }

    func updateMyMovement(
        id: String,
        name: String,
        category: String,
        muscleLinks: [MuscleLink],
        icon: String,
        notes: String?,
        photoData: Data?,
        updatePhoto: Bool
    ) async throws -> Movement {
        struct MuscleLinkBody: Encodable {
            let name: String
            let is_primary: Bool
        }
        struct Body: Encodable {
            let name: String
            let category: String
            let muscle_links: [MuscleLinkBody]
            let icon: String
            let notes: String?
            let photo: String?
        }
        let links = muscleLinks.map { MuscleLinkBody(name: $0.name, is_primary: $0.isPrimary) }
        let photoBase64: String?
        if updatePhoto {
            photoBase64 = photoData.map { $0.base64EncodedString() } ?? ""
        } else {
            photoBase64 = nil
        }
        return try await put(
            "/my-movements/\(id)",
            body: Body(name: name, category: category, muscle_links: links,
                       icon: icon, notes: notes, photo: photoBase64)
        )
    }

    func submitMovement(id: String) async throws -> Movement {
        struct Empty: Encodable {}
        return try await put("/my-movements/\(id)/submit", body: Empty())
    }

    func deleteMyMovement(id: String) async throws {
        try await delete("/my-movements/\(id)")
    }

    func adminDeleteMovement(id: String) async throws {
        try await delete("/admin/movements/\(id)")
    }

    func adminFetchCatalogMovements() async throws -> [Movement] {
        try await get("/admin/movements")
    }

    func adminFetchMovement(id: String) async throws -> Movement {
        try await get("/admin/movements/\(id)")
    }

    @discardableResult
    func adminSoftDeleteMovement(id: String) async throws -> Movement {
        struct Empty: Encodable {}
        return try await put("/admin/movements/\(id)/soft-delete", body: Empty())
    }

    @discardableResult
    func flagMovement(id: String, reason: String) async throws -> CatalogFlag {
        struct Body: Encodable { let reason: String }
        return try await post("/movements/\(id)/flag", body: Body(reason: reason))
    }
}
