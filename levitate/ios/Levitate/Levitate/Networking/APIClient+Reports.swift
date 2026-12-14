import AuthKit
import Foundation

extension APIClient {
    func fetchHistoryReport(_ query: HistoryReportQuery) async throws -> HistoryReport {
        try await get(query.path)
    }

    /// Downloads a CSV export straight to a temporary file named `filename`, so
    /// a large export is never held in memory.
    func downloadReportCSV(path: String, filename: String) async throws -> URL {
        let url = URL(string: AuthKit.config.apiBaseURL + path)!
        var request = makeRequest(url: url)
        request.httpMethod = "GET"
        let token: String? = await MainActor.run { AuthManager.shared.currentJWT }
        if let token {
            request.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
        }
        let (downloaded, response) = try await URLSession.shared.download(for: request)
        guard let http = response as? HTTPURLResponse, (200..<300).contains(http.statusCode) else {
            let status = (response as? HTTPURLResponse)?.statusCode ?? 0
            let body = (try? String(contentsOf: downloaded, encoding: .utf8))?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
            throw APIError.httpError(status, body)
        }
        let destination = FileManager.default.temporaryDirectory.appendingPathComponent(filename)
        try? FileManager.default.removeItem(at: destination)
        try FileManager.default.moveItem(at: downloaded, to: destination)
        return destination
    }
}
