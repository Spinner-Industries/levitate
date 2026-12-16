import Foundation
import AuthKit
import SwiftUI

/// One line of the diagnostics log a bug report carries. Every field
/// is either a developer-chosen name or something the app measured; nothing
/// here can hold a body, a header, a token, a query string or typed text.
struct DiagnosticsEntry: Codable, Equatable {
    enum Kind: String, Codable {
        case screen, request, decode, sync, audio
    }

    let at: Date
    var kind: Kind
    var screen: String?
    var method: String?
    /// The request path with ids replaced by `:id` and no query string.
    var path: String?
    var status: Int?
    var requestID: String?
    var durationMs: Int?
    /// A code or type name, never an error's message (see `DiagnosticsLog.describe`).
    var error: String?
    var operation: String?

    enum CodingKeys: String, CodingKey {
        case at, kind, screen, method, path, status, error, operation
        case requestID = "request_id"
        case durationMs = "duration_ms"
    }
}

/// A ring of recent screens and failures, kept in memory and mirrored to a
/// small file so it survives a relaunch after a crash. It holds at most
/// `maxEntries` entries, `maxBytes` of JSON, and nothing older than `maxAge`;
/// the oldest entries go first.
final class DiagnosticsLog {
    static let maxEntries = 200
    static let maxBytes = 64 * 1024
    static let maxAge: TimeInterval = 30 * 60
    /// Caps a path or request ID so one entry cannot crowd out the rest.
    static let maxFieldLength = 200

    static let shared = DiagnosticsLog(fileURL: defaultFileURL)

    private static var defaultFileURL: URL? {
        guard let directory = FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask).first else {
            return nil
        }
        return directory.appendingPathComponent("diagnostics-log.json")
    }

    private let fileURL: URL?
    private let now: () -> Date
    private var stored: [DiagnosticsEntry] = []

    /// The screen of the most recent breadcrumb, however old.
    private(set) var currentScreen: String?

    init(fileURL: URL?, now: @escaping () -> Date = Date.init) {
        self.fileURL = fileURL
        self.now = now
        if let fileURL, let data = try? Data(contentsOf: fileURL),
           let entries = try? Self.decoder.decode([DiagnosticsEntry].self, from: data) {
            stored = entries
            currentScreen = entries.last(where: { $0.kind == .screen })?.screen
            prune()
        }
    }

    /// The entries still inside the limits, oldest first.
    var entries: [DiagnosticsEntry] {
        prune()
        return stored
    }

    /// The entries as the JSON array a bug report sends.
    func encodedLog() -> Data {
        prune()
        return (try? Self.encoder.encode(stored)) ?? Data("[]".utf8)
    }

    /// Records a screen breadcrumb. The name is a literal so it can never be
    /// something the user typed.
    func recordScreen(_ name: StaticString) {
        let screen = "\(name)"
        currentScreen = screen
        append(DiagnosticsEntry(at: now(), kind: .screen, screen: screen))
    }

    func record(_ failure: APIRequestFailure) {
        var entry = DiagnosticsEntry(at: now(), kind: .request)
        entry.method = failure.method
        entry.path = Self.redactedPath(failure.url)
        entry.requestID = failure.requestID.map { String($0.prefix(Self.maxFieldLength)) }
        entry.durationMs = failure.duration.map { Int(($0 * 1000).rounded()) }
        switch failure.reason {
        case .http(let status):
            entry.status = status
        case .transport(let code):
            entry.error = "url_error_\(code)"
        case .decoding(let decoding):
            entry.kind = .decode
            entry.error = Self.describe(decoding)
        }
        append(entry)
    }

    /// Records a failed save or sync. `operation` is a literal, and the error
    /// is reduced to a code or type name.
    func recordSyncError(_ operation: StaticString, error: Error) {
        append(DiagnosticsEntry(at: now(), kind: .sync, error: Self.describe(error), operation: "\(operation)"))
    }

    /// Records a sound that could not play. `operation` is a literal, and the
    /// error is reduced to its domain and code.
    func recordAudioError(_ operation: StaticString, error: Error) {
        let error = error as NSError
        let code = String("\(error.domain)_\(error.code)".prefix(Self.maxFieldLength))
        append(DiagnosticsEntry(at: now(), kind: .audio, error: code, operation: "\(operation)"))
    }

    // MARK: - Redaction

    /// `url`'s path with every segment that could identify something — a
    /// UUID, a number, a long hex string, or anything that isn't a plain
    /// lowercase route word — replaced by `:id`. The query and fragment are
    /// dropped.
    static func redactedPath(_ url: URL) -> String {
        let segments = url.path.split(separator: "/", omittingEmptySubsequences: false).map { segment -> String in
            let value = String(segment)
            if value.isEmpty || isRouteWord(value) { return value }
            return ":id"
        }
        return String(segments.joined(separator: "/").prefix(maxFieldLength))
    }

    private static func isRouteWord(_ segment: String) -> Bool {
        guard UUID(uuidString: segment) == nil, segment.count <= 40,
              let first = segment.first, "abcdefghijklmnopqrstuvwxyz".contains(first) else {
            return false
        }
        let allowed = CharacterSet(charactersIn: "abcdefghijklmnopqrstuvwxyz0123456789-_")
        guard segment.unicodeScalars.allSatisfy({ allowed.contains($0) }) else { return false }
        let hexDigits = CharacterSet(charactersIn: "0123456789abcdef-")
        let looksLikeHexID = segment.count >= 16 && segment.unicodeScalars.allSatisfy { hexDigits.contains($0) }
        return !looksLikeHexID
    }

    /// An error as a code or type name. Messages are never kept: an
    /// `APIError.httpError` carries the response body, and a `DecodingError`'s
    /// description can quote the value it choked on.
    static func describe(_ error: Error) -> String {
        switch error {
        case APIError.httpError(let status, _):
            return "http_\(status)"
        case APIError.conflict:
            return "http_409"
        case APIError.invalidURL:
            return "invalid_url"
        case let error as URLError:
            return "url_error_\(error.code.rawValue)"
        case let error as DecodingError:
            switch error {
            case .typeMismatch: return "decoding_type_mismatch"
            case .valueNotFound: return "decoding_value_not_found"
            case .keyNotFound: return "decoding_key_not_found"
            case .dataCorrupted: return "decoding_data_corrupted"
            @unknown default: return "decoding_error"
            }
        case is CancellationError:
            return "cancelled"
        default:
            return String(describing: type(of: error))
        }
    }

    static func describe(_ failure: APIRequestFailure.DecodingFailure) -> String {
        let path = failure.codingPath.isEmpty ? "" : " at " + failure.codingPath.joined(separator: ".")
        return String("\(failure.kind) \(failure.type)\(path)".prefix(maxFieldLength))
    }

    // MARK: - Storage

    private static let encoder: JSONEncoder = {
        let encoder = JSONEncoder()
        encoder.dateEncodingStrategy = .iso8601
        return encoder
    }()

    private static let decoder: JSONDecoder = {
        let decoder = JSONDecoder()
        decoder.dateDecodingStrategy = .iso8601
        return decoder
    }()

    private func append(_ entry: DiagnosticsEntry) {
        stored.append(entry)
        prune()
        persist()
    }

    private func prune() {
        let cutoff = now().addingTimeInterval(-Self.maxAge)
        stored.removeAll { $0.at < cutoff }
        if stored.count > Self.maxEntries {
            stored.removeFirst(stored.count - Self.maxEntries)
        }
        while !stored.isEmpty, ((try? Self.encoder.encode(stored))?.count ?? 0) > Self.maxBytes {
            stored.removeFirst()
        }
    }

    private func persist() {
        guard let fileURL else { return }
        do {
            try FileManager.default.createDirectory(at: fileURL.deletingLastPathComponent(),
                                                    withIntermediateDirectories: true)
            try Self.encoder.encode(stored).write(
                to: fileURL, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
        } catch {
            // The in-memory log still works; only crash survival is lost.
        }
    }
}

extension View {
    /// Records a screen breadcrumb in the diagnostics log when the view appears.
    func diagnosticsScreen(_ name: StaticString) -> some View {
        onAppear { DiagnosticsLog.shared.recordScreen(name) }
    }
}
