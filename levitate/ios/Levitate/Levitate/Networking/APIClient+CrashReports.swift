import AuthKit
import Foundation

extension APIClient {
    /// Stores a MetricKit crash report, `json` being `CrashReport.requestBody()`.
    /// Idempotent: resending a report the API already has succeeds without
    /// storing it again. Past the daily limit it fails with
    /// `APIError.httpError(429, _)`.
    func submitCrashReport(id: UUID, json: Data) async throws {
        struct Ack: Decodable { let id: String }
        let _: Ack = try await put("/crash-reports/\(id.uuidString.lowercased())", json: json)
    }
}
