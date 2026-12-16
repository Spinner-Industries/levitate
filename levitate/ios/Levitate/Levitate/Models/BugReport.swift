import Foundation
import UIKit

/// An in-app bug report, as queued on the device and sent to
/// `PUT /bug-reports/{id}`. The id is generated here so a retry can never
/// store the report twice.
struct BugReport: Codable, Equatable, Identifiable {
    static let descriptionLimits = 10...4000
    static let expectedLimit = 1000

    /// A problem with the app, or an idea for it.
    enum Kind: String, Codable, CaseIterable {
        case bug, idea

        var label: String {
            switch self {
            case .bug: return "Bug"
            case .idea: return "Idea"
            }
        }

        /// The question above the description.
        var prompt: String {
            switch self {
            case .bug: return "What went wrong?"
            case .idea: return "What would you like the app to do?"
            }
        }

        /// Only a bug asks what the person expected to happen.
        var asksWhatWasExpected: Bool { self == .bug }
    }

    let id: UUID
    let createdAt: Date
    var kind: Kind
    var description: String
    /// What the person expected to happen; nil when they didn't say.
    var expected: String?
    let appVersion: String
    let build: String
    let osVersion: String
    let deviceModel: String
    let environment: String
    let screen: String
    let log: [DiagnosticsEntry]
    /// JPEG; encoded as base64 like the API expects.
    var screenshot: Data?

    enum CodingKeys: String, CodingKey {
        case id, kind, description, expected, environment, screen, log, screenshot, build
        case createdAt = "created_at"
        case appVersion = "app_version"
        case osVersion = "os_version"
        case deviceModel = "device_model"
    }

    /// The description's length as the API counts it: Unicode code points,
    /// not the characters the user sees. A flag or a skin-toned emoji is one
    /// character but several code points, so `count` would let through a
    /// description the API rejects with 400, and the queue drops that.
    static func descriptionLength(_ text: String) -> Int {
        text.unicodeScalars.count
    }

    static func isValidDescription(_ text: String) -> Bool {
        descriptionLimits.contains(descriptionLength(text.trimmingCharacters(in: .whitespacesAndNewlines)))
    }

    /// `text` cut to whole characters that fit the API's code-point limit.
    static func truncatedDescription(_ text: String) -> String {
        truncated(text, limit: descriptionLimits.upperBound)
    }

    /// `text` cut to whole characters that fit within `limit` code points.
    static func truncated(_ text: String, limit: Int) -> String {
        var length = 0
        let fits = text.prefix { character in
            length += character.unicodeScalars.count
            return length <= limit
        }
        return String(fits)
    }

    /// A report of this device and app as it is now. `log` and `screen` come
    /// from the diagnostics log by default. An idea never carries `expected`:
    /// its field is hidden, so anything left in it was typed for a bug.
    static func make(
        kind: Kind = .bug,
        description: String,
        expected: String? = nil,
        screenshot: Data?,
        log: [DiagnosticsEntry] = DiagnosticsLog.shared.entries,
        screen: String? = DiagnosticsLog.shared.currentScreen,
        now: Date = Date()
    ) -> BugReport {
        let expected = expected?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        return BugReport(
            id: UUID(),
            // Whole seconds: `.iso8601` drops the fraction, so this is the
            // only value that survives the offline queue's trip to disk intact.
            createdAt: Date(timeIntervalSince1970: now.timeIntervalSince1970.rounded(.down)),
            kind: kind,
            description: description.trimmingCharacters(in: .whitespacesAndNewlines),
            expected: kind.asksWhatWasExpected && !expected.isEmpty ? expected : nil,
            appVersion: Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String ?? "unknown",
            build: Bundle.main.object(forInfoDictionaryKey: "CFBundleVersion") as? String ?? "unknown",
            osVersion: UIDevice.current.systemVersion,
            deviceModel: deviceModelIdentifier,
            environment: AppEnvironment.current.isStaging ? "staging" : "production",
            screen: screen ?? "",
            log: log,
            screenshot: screenshot
        )
    }

    /// e.g. `iPhone17,1`. The simulator reports its host's architecture, so it
    /// names the device it is simulating instead.
    static var deviceModelIdentifier: String {
        if let simulated = ProcessInfo.processInfo.environment["SIMULATOR_MODEL_IDENTIFIER"] {
            return simulated
        }
        var info = utsname()
        uname(&info)
        return withUnsafeBytes(of: &info.machine) { bytes in
            String(decoding: bytes.prefix { $0 != 0 }, as: UTF8.self)
        }
    }

    /// The fields the "What's included" disclosure lists, in order. The log
    /// entries are listed separately, one per line.
    var includedItems: [(label: String, value: String)] {
        [
            ("Type", kind.label),
            ("What you expected", expected ?? "Not included"),
            ("App version", "\(appVersion) (\(build))"),
            ("iOS version", osVersion),
            ("Device", deviceModel),
            ("Environment", environment),
            ("Screen", screen.isEmpty ? "Unknown" : screen),
            ("Time", createdAt.formatted(date: .abbreviated, time: .standard)),
            ("Screenshot", screenshot == nil ? "Not included" : "Included"),
            ("Diagnostics log", log.count == 1 ? "1 entry" : "\(log.count) entries"),
        ]
    }

    static let encoder: JSONEncoder = {
        let encoder = JSONEncoder()
        encoder.dateEncodingStrategy = .iso8601
        return encoder
    }()

    static let decoder: JSONDecoder = {
        let decoder = JSONDecoder()
        decoder.dateDecodingStrategy = .iso8601
        return decoder
    }()
}

extension BugReport {
    /// Reports queued by an app version from before `kind` have none; they
    /// were all bugs.
    init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        id = try container.decode(UUID.self, forKey: .id)
        createdAt = try container.decode(Date.self, forKey: .createdAt)
        kind = try container.decodeIfPresent(Kind.self, forKey: .kind) ?? .bug
        description = try container.decode(String.self, forKey: .description)
        expected = try container.decodeIfPresent(String.self, forKey: .expected)
        appVersion = try container.decode(String.self, forKey: .appVersion)
        build = try container.decode(String.self, forKey: .build)
        osVersion = try container.decode(String.self, forKey: .osVersion)
        deviceModel = try container.decode(String.self, forKey: .deviceModel)
        environment = try container.decode(String.self, forKey: .environment)
        screen = try container.decode(String.self, forKey: .screen)
        log = try container.decode([DiagnosticsEntry].self, forKey: .log)
        screenshot = try container.decodeIfPresent(Data.self, forKey: .screenshot)
    }
}

extension DiagnosticsEntry {
    /// One readable line for the "What's included" list. The time is shown
    /// beside it.
    var summary: String {
        switch kind {
        case .screen:
            return "Opened \(screen ?? "a screen")"
        case .request:
            var line = "\(method ?? "?") \(path ?? "?") → \(status.map(String.init) ?? error ?? "failed")"
            if let durationMs { line += " · \(durationMs) ms" }
            if let requestID { line += " · \(requestID)" }
            return line
        case .decode:
            return "Couldn't read \(method ?? "?") \(path ?? "?"): \(error ?? "unknown")"
        case .sync:
            return "\(operation ?? "Save") failed: \(error ?? "unknown")"
        case .audio:
            return "\(operation ?? "Sound") failed: \(error ?? "unknown")"
        }
    }
}
