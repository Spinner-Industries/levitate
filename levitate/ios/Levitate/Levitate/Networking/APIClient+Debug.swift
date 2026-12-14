import AuthKit
import Foundation

struct DebugUser: Decodable, Sendable {
    let id: String
    let email: String
    let name: String
    let role: String
    let entitlements: [DebugUserEntitlement]
}

struct DebugUserEntitlement: Decodable, Sendable {
    let axis: String
    let tier: String
}

struct DebugUsersResponse: Decodable, Sendable {
    let users: [DebugUser]
    let total: Int
    let limit: Int
    let offset: Int
}

/// File scope, not nested in `debugPost` — Swift does not allow a type to be
/// declared inside a generic function.
private struct DebugTokenResponse: Decodable { let token: String }

extension APIClient {
    func impersonate(persona: String, debugSecret: String) async throws -> String {
        struct Body: Encodable { let persona: String }
        return try await debugPost("/debug/impersonate", body: Body(persona: persona), secret: debugSecret)
    }

    func impersonate(userID: String, debugSecret: String) async throws -> String {
        struct Body: Encodable { let user_id: String }
        return try await debugPost("/debug/impersonate", body: Body(user_id: userID), secret: debugSecret)
    }

    func fetchDebugUsers(
        query: String = "",
        limit: Int = 50,
        offset: Int = 0,
        debugSecret: String
    ) async throws -> DebugUsersResponse {
        let base = AuthKit.config.apiBaseURL + "/debug/users"
        guard var components = URLComponents(string: base) else {
            throw APIError.invalidURL(base)
        }
        var items: [URLQueryItem] = [
            URLQueryItem(name: "limit", value: "\(limit)"),
            URLQueryItem(name: "offset", value: "\(offset)"),
        ]
        if !query.isEmpty {
            items.insert(URLQueryItem(name: "query", value: query), at: 0)
        }
        components.queryItems = items
        guard let url = components.url else {
            throw APIError.invalidURL(base)
        }
        var request = makeRequest(url: url)
        request.setValue(debugSecret, forHTTPHeaderField: "Authorization")
        let (data, response) = try await URLSession.shared.data(for: request)
        try debugValidate(response, data: data)
        return try JSONDecoder().decode(DebugUsersResponse.self, from: data)
    }

    private func debugPost<B: Encodable>(_ path: String, body: B, secret: String) async throws -> String {
        let urlString = AuthKit.config.apiBaseURL + path
        guard let url = URL(string: urlString) else {
            throw APIError.invalidURL(urlString)
        }
        var request = makeRequest(url: url)
        request.httpMethod = "POST"
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.setValue(secret, forHTTPHeaderField: "Authorization")
        request.httpBody = try JSONEncoder().encode(body)
        let (data, response) = try await URLSession.shared.data(for: request)
        try debugValidate(response, data: data)
        return try JSONDecoder().decode(DebugTokenResponse.self, from: data).token
    }

    private func debugValidate(_ response: URLResponse, data: Data) throws {
        guard let http = response as? HTTPURLResponse,
              (200..<300).contains(http.statusCode) else {
            let code = (response as? HTTPURLResponse)?.statusCode ?? 0
            let msg = String(data: data, encoding: .utf8)?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
            throw APIError.httpError(code, msg)
        }
    }
}
