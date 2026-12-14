import Foundation

/// A request `APIClient` could not complete: a transport error, a non-2xx
/// status, or a response that did not decode. Delivered to
/// `AuthKit.requestFailureObserver`.
///
/// It deliberately carries no headers, bodies or tokens. `url` still has its
/// query string and ids; an observer that keeps it must redact it.
public struct APIRequestFailure: Sendable, Equatable {
    public enum Reason: Sendable, Equatable {
        /// The request never got a response. `code` is the `URLError` code,
        /// or -1 for any other error.
        case transport(code: Int)
        /// The server answered with a non-2xx status.
        case http(status: Int)
        /// A 2xx response did not decode into the expected type.
        case decoding(DecodingFailure)
    }

    /// What went wrong decoding, as type and key names only. A
    /// `DecodingError`'s debug description can quote the offending value, so
    /// it is not kept.
    public struct DecodingFailure: Sendable, Equatable {
        /// `typeMismatch`, `valueNotFound`, `keyNotFound` or `dataCorrupted`.
        public let kind: String
        /// The type `APIClient` was decoding, e.g. `Array<Workout>`.
        public let type: String
        /// Keys and array indices down to the failure, e.g. `["0", "sets"]`.
        public let codingPath: [String]

        public init(kind: String, type: String, codingPath: [String]) {
            self.kind = kind
            self.type = type
            self.codingPath = codingPath
        }

        init<T>(type: T.Type, error: DecodingError) {
            self.type = String(describing: type)
            let path: [CodingKey]
            switch error {
            case .typeMismatch(_, let context):
                kind = "typeMismatch"
                path = context.codingPath
            case .valueNotFound(_, let context):
                kind = "valueNotFound"
                path = context.codingPath
            case .keyNotFound(let key, let context):
                kind = "keyNotFound"
                path = context.codingPath + [key]
            case .dataCorrupted(let context):
                kind = "dataCorrupted"
                path = context.codingPath
            @unknown default:
                kind = "unknown"
                path = []
            }
            codingPath = path.map { $0.intValue.map(String.init) ?? $0.stringValue }
        }
    }

    public let method: String
    public let url: URL
    /// The `X-Request-Id` the API echoed, or the one the request was sent with.
    public let requestID: String?
    /// Seconds from sending to failing; nil for a decode failure.
    public let duration: TimeInterval?
    public let reason: Reason

    public init(method: String, url: URL, requestID: String?, duration: TimeInterval?, reason: Reason) {
        self.method = method
        self.url = url
        self.requestID = requestID
        self.duration = duration
        self.reason = reason
    }
}
