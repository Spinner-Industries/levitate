import Foundation
import UIKit

/// A MetricKit crash, hang or app-exit report (ADR 048), as queued on the
/// device and sent to `PUT /crash-reports/{id}`. The id is generated here so a
/// retry can never store the report twice.
struct CrashReport: Codable, Equatable, Identifiable {
    enum Kind: String, Codable {
        case crash
        case hang
        case exitMetrics = "exit_metrics"
    }

    /// The largest payload sent; the API caps the whole body at 300 KB.
    static let maxPayloadBytes = 256 * 1024

    let id: UUID
    /// When the report was made, for the queue's 30-day age-out.
    let createdAt: Date
    let kind: Kind
    let appVersion: String
    let appBuild: String
    let osVersion: String
    let deviceModel: String
    let environment: String
    let occurredAt: Date?
    /// The JSON object sent as `payload`: one diagnostic's
    /// jsonRepresentation(), or the exit counts and their time range.
    let payload: Data

    enum CodingKeys: String, CodingKey {
        case id, kind, environment, payload
        case createdAt = "created_at"
        case appVersion = "app_version"
        case appBuild = "app_build"
        case osVersion = "os_version"
        case deviceModel = "device_model"
        case occurredAt = "occurred_at"
    }

    /// The app and device a report came from, as MetricKit's metadata names
    /// them. Anything missing is filled in from this device.
    struct Source {
        var appVersion: String?
        var appBuild: String?
        var osVersion: String?
        var deviceModel: String?
    }

    /// A report of `payload`, or nil if it isn't a JSON object or is too large
    /// even after `fitted(_:)`.
    static func make(kind: Kind, payload: Data, occurredAt: Date?, source: Source = Source(), now: Date = Date()) -> CrashReport? {
        guard (try? JSONSerialization.jsonObject(with: payload)) is [String: Any],
              let payload = fitted(payload) else { return nil }
        return CrashReport(
            id: UUID(),
            // Whole seconds: `.iso8601` drops the fraction, so only these
            // survive the queue's trip to disk intact.
            createdAt: wholeSeconds(now),
            kind: kind,
            appVersion: source.appVersion ?? Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String ?? "unknown",
            appBuild: source.appBuild ?? Bundle.main.object(forInfoDictionaryKey: "CFBundleVersion") as? String ?? "unknown",
            osVersion: source.osVersion ?? UIDevice.current.systemVersion,
            deviceModel: source.deviceModel ?? BugReport.deviceModelIdentifier,
            environment: AppEnvironment.current.isStaging ? "staging" : "production",
            occurredAt: occurredAt.map(wholeSeconds),
            payload: payload
        )
    }

    /// One report per crash and per hang in an MXDiagnosticPayload's
    /// jsonRepresentation(). CPU-exception and disk-write diagnostics are
    /// left out.
    static func reports(fromDiagnosticPayload json: Data, occurredAt: Date?, now: Date = Date()) -> [CrashReport] {
        guard let object = try? JSONSerialization.jsonObject(with: json) as? [String: Any] else { return [] }
        let sections: [(key: String, kind: Kind)] = [("crashDiagnostics", .crash), ("hangDiagnostics", .hang)]
        return sections.flatMap { section in
            (object[section.key] as? [[String: Any]] ?? []).compactMap { diagnostic -> CrashReport? in
                guard let payload = try? JSONSerialization.data(withJSONObject: diagnostic, options: .withoutEscapingSlashes)
                else { return nil }
                let meta = diagnostic["diagnosticMetaData"] as? [String: Any] ?? [:]
                return make(kind: section.kind, payload: payload, occurredAt: occurredAt, source: Source(
                    appVersion: meta["appVersion"] as? String, appBuild: meta["appBuildVersion"] as? String,
                    osVersion: meta["osVersion"] as? String, deviceModel: meta["deviceType"] as? String
                ), now: now)
            }
        }
    }

    /// The exit_metrics report for an MXMetricPayload's jsonRepresentation():
    /// only its applicationExitMetrics and time range. Every other section is
    /// performance data, which the privacy label says the app doesn't collect.
    static func exitMetricsReport(
        fromMetricPayload json: Data, timeStampBegin: Date, timeStampEnd: Date, now: Date = Date()
    ) -> CrashReport? {
        guard let object = try? JSONSerialization.jsonObject(with: json) as? [String: Any],
              let exits = object["applicationExitMetrics"] as? [String: Any] else { return nil }
        let formatter = ISO8601DateFormatter()
        let body: [String: Any] = [
            "applicationExitMetrics": exits,
            "timeStampBegin": formatter.string(from: timeStampBegin),
            "timeStampEnd": formatter.string(from: timeStampEnd),
        ]
        guard let payload = try? JSONSerialization.data(withJSONObject: body, options: .withoutEscapingSlashes)
        else { return nil }
        let meta = object["metaData"] as? [String: Any] ?? [:]
        return make(kind: .exitMetrics, payload: payload, occurredAt: timeStampEnd, source: Source(
            appVersion: object["appVersion"] as? String, appBuild: meta["appBuildVersion"] as? String,
            osVersion: meta["osVersion"] as? String, deviceModel: meta["deviceType"] as? String
        ), now: now)
    }

    /// `payload` if it fits `maxPayloadBytes`; otherwise cut to the thread
    /// marked threadAttributed, with `"truncated": true`, or nil if that
    /// still doesn't fit.
    static func fitted(_ payload: Data) -> Data? {
        guard payload.count > maxPayloadBytes else { return payload }
        guard var object = try? JSONSerialization.jsonObject(with: payload) as? [String: Any],
              var tree = object["callStackTree"] as? [String: Any],
              let stacks = tree["callStacks"] as? [[String: Any]] else { return nil }
        tree["callStacks"] = stacks.filter { $0["threadAttributed"] as? Bool == true }
        object["callStackTree"] = tree
        object["truncated"] = true
        guard let cut = try? JSONSerialization.data(withJSONObject: object, options: .withoutEscapingSlashes),
              cut.count <= maxPayloadBytes else { return nil }
        return cut
    }

    /// The body `PUT /crash-reports/{id}` takes, with the payload as a JSON
    /// object rather than the base64 the queue stores it as.
    func requestBody() throws -> Data {
        let formatter = ISO8601DateFormatter()
        let payloadObject = try JSONSerialization.jsonObject(with: payload)
        var body: [String: Any] = [
            "id": id.uuidString.lowercased(),
            "kind": kind.rawValue,
            "app_version": appVersion,
            "app_build": appBuild,
            "os_version": osVersion,
            "device_model": deviceModel,
            "environment": environment,
            "payload": payloadObject,
        ]
        if let occurredAt {
            body["occurred_at"] = formatter.string(from: occurredAt)
        }
        return try JSONSerialization.data(withJSONObject: body, options: .withoutEscapingSlashes)
    }

    private static func wholeSeconds(_ date: Date) -> Date {
        Date(timeIntervalSince1970: date.timeIntervalSince1970.rounded(.down))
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
