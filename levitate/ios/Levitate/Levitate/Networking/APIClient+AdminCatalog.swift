import AuthKit
import Foundation

extension APIClient {
    func fetchAdminCatalogSubmissions() async throws -> CatalogSubmissions {
        try await get("/admin/catalog-submissions")
    }

    // MARK: - Approve / Reject movements

    @discardableResult
    func approveMovement(id: String) async throws -> Movement {
        struct Empty: Encodable {}
        return try await put("/admin/movements/\(id)/approve", body: Empty())
    }

    @discardableResult
    func rejectMovement(id: String, note: String) async throws -> Movement {
        struct Body: Encodable { let note: String }
        return try await put("/admin/movements/\(id)/reject", body: Body(note: note))
    }

    // MARK: - Approve / Reject band types

    @discardableResult
    func approveBandType(id: String) async throws -> BandType {
        struct Empty: Encodable {}
        return try await put("/admin/band-types/\(id)/approve", body: Empty())
    }

    @discardableResult
    func rejectBandType(id: String, note: String) async throws -> BandType {
        struct Body: Encodable { let note: String }
        return try await put("/admin/band-types/\(id)/reject", body: Body(note: note))
    }

    // MARK: - Approve / Reject machine types

    @discardableResult
    func approveMachineType(id: String) async throws -> MachineType {
        struct Empty: Encodable {}
        return try await put("/admin/machine-types/\(id)/approve", body: Empty())
    }

    @discardableResult
    func rejectMachineType(id: String, note: String) async throws -> MachineType {
        struct Body: Encodable { let note: String }
        return try await put("/admin/machine-types/\(id)/reject", body: Body(note: note))
    }
}
