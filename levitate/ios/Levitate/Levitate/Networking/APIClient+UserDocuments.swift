import AuthKit
import Foundation

extension APIClient {
    func listUserDocuments() async throws -> [UserDocument] {
        try await get("/user-documents")
    }

    func uploadUserDocument(
        name: String,
        fileName: String,
        contentType: String,
        data: Data
    ) async throws -> UserDocument {
        struct Body: Encodable {
            let name: String
            let file_name: String
            let content_type: String
            let data: String
        }
        return try await post(
            "/user-documents",
            body: Body(
                name: name,
                file_name: fileName,
                content_type: contentType,
                data: data.base64EncodedString()
            )
        )
    }

    func deleteUserDocument(id: String) async throws {
        try await delete("/user-documents/\(id)")
    }

    func downloadUserDocumentContent(id: String) async throws -> (Data, String) {
        let url = URL(string: AuthKit.config.apiBaseURL + "/user-documents/\(id)/content")!
        var request = makeRequest(url: url)
        request.httpMethod = "GET"
        let token: String? = await MainActor.run { AuthManager.shared.currentJWT }
        if let token {
            request.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
        }
        let (data, response) = try await URLSession.shared.data(for: request)
        guard let http = response as? HTTPURLResponse, (200..<300).contains(http.statusCode) else {
            let status = (response as? HTTPURLResponse)?.statusCode ?? 0
            let body = String(data: data, encoding: .utf8)?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
            throw APIError.httpError(status, body)
        }
        let contentType = http.value(forHTTPHeaderField: "Content-Type") ?? "application/octet-stream"
        return (data, contentType)
    }
}
