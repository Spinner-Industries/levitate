import Foundation

/// Errors that the API layer surfaces with specific meaning (beyond generic network failures).
public enum APIError: LocalizedError {
    /// The server returned 409 Conflict — e.g. a duplicate name within a space.
    case conflict(String)
    /// The server returned a non-2xx, non-409 HTTP status.
    case httpError(Int, String)
    /// A request URL could not be built — almost always a malformed
    /// `apiBaseURL` in the build's xcconfig, which is worth surfacing as an
    /// error rather than trapping on a force-unwrap at the call site.
    case invalidURL(String)

    public var errorDescription: String? {
        switch self {
        case .conflict(let message): return message
        case .httpError(let code, let body): return "HTTP \(code): \(body)"
        case .invalidURL(let url): return "Invalid URL: \(url)"
        }
    }
}

/// Base HTTP actor that handles auth-related networking.
///
/// The `baseURL` and auth token injection are wired automatically from `AuthKit.config`
/// and `AuthManager`. Add your app's API calls as an `extension APIClient` in your own
/// project — they can call the `public` helpers `get`, `post`, and `delete` below.
///
/// Example app extension:
/// ```swift
/// extension APIClient {
///     func fetchItems() async throws -> [Item] {
///         try await get("/items")
///     }
///     func createItem(name: String) async throws -> Item {
///         struct Body: Encodable { let name: String }
///         return try await post("/items", body: Body(name: name))
///     }
/// }
/// ```
public actor APIClient {

    public static let shared = APIClient()

    // Resolved once at init time from AuthKit.config — set config before first access.
    private let baseURL: String
    private let session: URLSession
    private let appVersion: String
    private let appBuild: String
    private let additionalHeaders: [String: String]

    init() {
        self.baseURL = AuthKit.config.apiBaseURL
        self.session = .shared
        self.appVersion = Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String ?? "unknown"
        self.appBuild = Bundle.main.object(forInfoDictionaryKey: "CFBundleVersion") as? String ?? "unknown"
        self.additionalHeaders = AuthKit.config.additionalHeaders
    }

    public init(
        baseURL: String,
        session: URLSession,
        appVersion: String = Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String ?? "unknown",
        appBuild: String = Bundle.main.object(forInfoDictionaryKey: "CFBundleVersion") as? String ?? "unknown",
        additionalHeaders: [String: String] = [:]
    ) {
        self.baseURL = baseURL
        self.session = session
        self.appVersion = appVersion
        self.appBuild = appBuild
        self.additionalHeaders = additionalHeaders
    }

    private var jwt: String? {
        get async { await AuthManager.shared.currentJWT }
    }

    // MARK: - Auth (used by AuthManager)

    public func exchangeAppleToken(_ identityToken: String, authorizationCode: String) async throws -> String {
        struct Body: Encodable { let identity_token: String; let authorization_code: String }
        struct Response: Decodable { let token: String }
        let response: Response = try await post(
            "/auth/apple",
            body: Body(identity_token: identityToken, authorization_code: authorizationCode),
            authenticated: false
        )
        return response.token
    }

    // MARK: - HTTP helpers
    // These are public so your app's APIClient extensions can call them.

    public func get<T: Decodable>(_ path: String) async throws -> T {
        var request = try makeRequest(url: url(for: path))
        request.httpMethod = "GET"
        if let token = await jwt {
            request.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
        }
        let data = try await send(request)
        return try decode(T.self, from: data, for: request)
    }

    public func post<B: Encodable, T: Decodable>(
        _ path: String,
        body: B,
        authenticated: Bool = true
    ) async throws -> T {
        var request = try makeRequest(url: url(for: path))
        request.httpMethod = "POST"
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.httpBody = try JSONEncoder().encode(body)
        if authenticated, let token = await jwt {
            request.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
        }
        let data = try await send(request)
        return try decode(T.self, from: data, for: request)
    }

    public func post<B: Encodable>(_ path: String, body: B, authenticated: Bool = true) async throws {
        var request = try makeRequest(url: url(for: path))
        request.httpMethod = "POST"
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.httpBody = try JSONEncoder().encode(body)
        if authenticated, let token = await jwt {
            request.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
        }
        _ = try await send(request)
    }

    public func post<T: Decodable>(_ path: String, authenticated: Bool = true) async throws -> T {
        var request = try makeRequest(url: url(for: path))
        request.httpMethod = "POST"
        if authenticated, let token = await jwt {
            request.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
        }
        let data = try await send(request)
        return try decode(T.self, from: data, for: request)
    }

    public func put<B: Encodable, T: Decodable>(_ path: String, body: B) async throws -> T {
        var request = try makeRequest(url: url(for: path))
        request.httpMethod = "PUT"
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.httpBody = try JSONEncoder().encode(body)
        if let token = await jwt {
            request.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
        }
        let data = try await send(request)
        return try decode(T.self, from: data, for: request)
    }

    /// PUTs a body the caller has already encoded, for one that needs its own
    /// `JSONEncoder` settings (dates as ISO 8601, say).
    public func put<T: Decodable>(_ path: String, json: Data) async throws -> T {
        var request = try makeRequest(url: url(for: path))
        request.httpMethod = "PUT"
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.httpBody = json
        if let token = await jwt {
            request.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
        }
        let data = try await send(request)
        return try decode(T.self, from: data, for: request)
    }

    public func delete(_ path: String) async throws {
        var request = try makeRequest(url: url(for: path))
        request.httpMethod = "DELETE"
        if let token = await jwt {
            request.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
        }
        _ = try await send(request)
    }

    /// `baseURL + path`, throwing `APIError.invalidURL` for one `URL` can't
    /// parse — a malformed base URL, or a path carrying un-encoded text.
    private func url(for path: String) throws -> URL {
        guard let url = URL(string: baseURL + path) else {
            throw APIError.invalidURL(baseURL + path)
        }
        return url
    }

    public func makeRequest(url: URL) -> URLRequest {
        var request = URLRequest(url: url)
        request.setValue(appVersion, forHTTPHeaderField: "X-App-Version")
        request.setValue(appBuild, forHTTPHeaderField: "X-App-Build")
        // The device's date, so anything the server decides per day (e.g.
        // Levitate's slot suggestions) turns over at the user's midnight.
        request.setValue(Self.localDate(Date(), timeZone: .current), forHTTPHeaderField: "X-Local-Date")
        // Fresh per request; the API echoes it and logs it as request_id, so a
        // failure the app saw can be found in the server logs.
        request.setValue(UUID().uuidString, forHTTPHeaderField: "X-Request-Id")
        for (field, value) in additionalHeaders {
            request.setValue(value, forHTTPHeaderField: field)
        }
        return request
    }

    /// `date` as YYYY-MM-DD in `timeZone`.
    public static func localDate(_ date: Date, timeZone: TimeZone) -> String {
        var calendar = Calendar(identifier: .gregorian)
        calendar.timeZone = timeZone
        let parts = calendar.dateComponents([.year, .month, .day], from: date)
        return String(format: "%04d-%02d-%02d", parts.year ?? 0, parts.month ?? 0, parts.day ?? 0)
    }

    /// Sends `request` and validates the status, reporting a failure to
    /// `AuthKit.requestFailureObserver`. Cancellation is not a failure: SwiftUI
    /// cancels a view's requests whenever it disappears.
    private func send(_ request: URLRequest) async throws -> Data {
        let started = Date()
        let result: (Data, URLResponse)
        do {
            result = try await session.data(for: request)
        } catch {
            if !(error is CancellationError) && (error as? URLError)?.code != .cancelled {
                report(request, response: nil, started: started,
                       reason: .transport(code: (error as? URLError)?.code.rawValue ?? -1))
            }
            throw error
        }
        let (data, response) = result
        do {
            try validate(response, data: data)
        } catch {
            report(request, response: response, started: started,
                   reason: .http(status: (response as? HTTPURLResponse)?.statusCode ?? 0))
            throw error
        }
        return data
    }

    private func decode<T: Decodable>(_ type: T.Type, from data: Data, for request: URLRequest) throws -> T {
        do {
            return try JSONDecoder().decode(type, from: data)
        } catch let error as DecodingError {
            report(request, response: nil, started: nil, reason: .decoding(APIRequestFailure.DecodingFailure(type: type, error: error)))
            throw error
        }
    }

    private func report(_ request: URLRequest, response: URLResponse?, started: Date?, reason: APIRequestFailure.Reason) {
        guard let observer = AuthKit.requestFailureObserver, let url = request.url else { return }
        let echoed = (response as? HTTPURLResponse)?.value(forHTTPHeaderField: "X-Request-Id")
        observer(APIRequestFailure(
            method: request.httpMethod ?? "GET",
            url: url,
            requestID: echoed ?? request.value(forHTTPHeaderField: "X-Request-Id"),
            duration: started.map { Date().timeIntervalSince($0) },
            reason: reason
        ))
    }

    private func validate(_ response: URLResponse, data: Data) throws {
        guard let http = response as? HTTPURLResponse else {
            throw URLError(.badServerResponse)
        }
        if http.statusCode == 409 {
            let msg = errorMessage(from: data)
            throw APIError.conflict(msg.isEmpty ? "Name already exists." : msg)
        }
        guard (200..<300).contains(http.statusCode) else {
            throw APIError.httpError(http.statusCode, errorMessage(from: data))
        }
    }

    private func errorMessage(from data: Data) -> String {
        if let json = try? JSONSerialization.jsonObject(with: data) as? [String: String],
           let message = json["error"] {
            return message
        }
        return String(data: data, encoding: .utf8)?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
    }
}
