import XCTest
import UIKit
@testable import Levitate

@MainActor
final class CrashReportTests: XCTestCase {
    private let occurred = Date(timeIntervalSince1970: 1_792_591_380) // 2026-10-21T14:03:00Z

    private func object(_ data: Data) throws -> [String: Any] {
        try XCTUnwrap(JSONSerialization.jsonObject(with: data) as? [String: Any])
    }

    func testDiagnosticPayloadBecomesOneReportPerCrashAndHang() throws {
        let reports = CrashReport.reports(fromDiagnosticPayload: CrashReportFixtures.diagnosticPayload, occurredAt: occurred)
        XCTAssertEqual(reports.map(\.kind), [.crash, .hang], "CPU-exception and disk-write diagnostics are not sent")
        XCTAssertEqual(Set(reports.map(\.id)).count, 2)

        let crash = reports[0]
        XCTAssertEqual(crash.appVersion, "1.1.0")
        XCTAssertEqual(crash.appBuild, "701", "the build that crashed, from the diagnostic")
        XCTAssertEqual(crash.osVersion, "iPhone OS 26.1 (23B85)")
        XCTAssertEqual(crash.deviceModel, "iPhone17,1")
        XCTAssertEqual(crash.occurredAt, occurred)
        let payload = try object(crash.payload)
        XCTAssertNotNil(payload["callStackTree"])
        XCTAssertEqual((payload["diagnosticMetaData"] as? [String: Any])?["signal"] as? Int, 11)
        XCTAssertNil(payload["truncated"])

        let hang = reports[1]
        XCTAssertEqual(hang.appBuild, "700")
        XCTAssertEqual(hang.deviceModel, "iPhone16,2")
        XCTAssertEqual((try object(hang.payload)["diagnosticMetaData"] as? [String: Any])?["hangDuration"] as? String, "3.25 sec")
    }

    func testDiagnosticWithoutMetaDataFallsBackToThisDevice() throws {
        let payload = Data(#"{"crashDiagnostics":[{"callStackTree":{"callStacks":[]}}]}"#.utf8)
        let report = try XCTUnwrap(CrashReport.reports(fromDiagnosticPayload: payload, occurredAt: nil).first)
        XCTAssertEqual(report.appBuild, Bundle.main.object(forInfoDictionaryKey: "CFBundleVersion") as? String ?? "unknown")
        XCTAssertEqual(report.osVersion, UIDevice.current.systemVersion)
        XCTAssertEqual(report.deviceModel, BugReport.deviceModelIdentifier)
        XCTAssertNil(report.occurredAt)
    }

    func testUnreadableDiagnosticPayloadMakesNoReports() {
        XCTAssertTrue(CrashReport.reports(fromDiagnosticPayload: Data("not json".utf8), occurredAt: occurred).isEmpty)
        XCTAssertTrue(CrashReport.reports(fromDiagnosticPayload: Data(#"{"crashDiagnostics":"x"}"#.utf8), occurredAt: occurred).isEmpty)
    }

    func testMetricPayloadSendsOnlyExitMetrics() throws {
        let begin = occurred.addingTimeInterval(-86_400)
        let report = try XCTUnwrap(CrashReport.exitMetricsReport(
            fromMetricPayload: CrashReportFixtures.metricPayload, timeStampBegin: begin, timeStampEnd: occurred))
        XCTAssertEqual(report.kind, .exitMetrics)
        XCTAssertEqual(report.appVersion, "1.1.0")
        XCTAssertEqual(report.appBuild, "701")
        XCTAssertEqual(report.deviceModel, "iPhone17,1")
        XCTAssertEqual(report.occurredAt, occurred)

        let payload = try object(report.payload)
        XCTAssertEqual(Set(payload.keys), ["applicationExitMetrics", "timeStampBegin", "timeStampEnd"],
                       "no performance data leaves the device")
        XCTAssertEqual(payload["timeStampEnd"] as? String, "2026-10-21T14:03:00Z")
        let exits = try XCTUnwrap(payload["applicationExitMetrics"] as? [String: Any])
        XCTAssertEqual((exits["foregroundExitData"] as? [String: Any])?["cumulativeMemoryResourceLimitExitCount"] as? Int, 2)
    }

    func testMetricPayloadWithoutExitMetricsMakesNoReport() {
        let payload = Data(#"{"cpuMetrics":{"cumulativeCPUTime":"1 sec"}}"#.utf8)
        XCTAssertNil(CrashReport.exitMetricsReport(fromMetricPayload: payload, timeStampBegin: occurred, timeStampEnd: occurred))
    }

    /// A crash payload padded past the limit with threads the crash didn't
    /// happen on.
    private func oversizedCrash(attributedFrames: Int = 1) throws -> Data {
        var crash = try object(Data(CrashReportFixtures.crashDiagnostic.utf8))
        var tree = try XCTUnwrap(crash["callStackTree"] as? [String: Any])
        var stacks = try XCTUnwrap(tree["callStacks"] as? [[String: Any]])
        let filler: [String: Any] = ["binaryName": String(repeating: "x", count: 1024), "binaryUUID": "AA",
                                     "offsetIntoBinaryTextSegment": 1, "sampleCount": 1, "address": 1]
        let idle: [String: Any] = ["threadAttributed": false,
                                   "callStackRootFrames": Array(repeating: filler, count: 300)]
        stacks.append(idle)
        if attributedFrames > 1 {
            stacks[1]["callStackRootFrames"] = Array(repeating: filler, count: attributedFrames)
        }
        tree["callStacks"] = stacks
        crash["callStackTree"] = tree
        let data = try JSONSerialization.data(withJSONObject: crash)
        XCTAssertGreaterThan(data.count, CrashReport.maxPayloadBytes)
        return data
    }

    func testOversizedPayloadKeepsOnlyTheAttributedThread() throws {
        let fitted = try XCTUnwrap(CrashReport.fitted(oversizedCrash()))
        XCTAssertLessThanOrEqual(fitted.count, CrashReport.maxPayloadBytes)
        let payload = try object(fitted)
        XCTAssertEqual(payload["truncated"] as? Bool, true)
        let stacks = try XCTUnwrap((payload["callStackTree"] as? [String: Any])?["callStacks"] as? [[String: Any]])
        XCTAssertEqual(stacks.count, 1)
        XCTAssertEqual(stacks.first?["threadAttributed"] as? Bool, true)
        XCTAssertNotNil(payload["diagnosticMetaData"])
    }

    func testPayloadStillTooLargeAfterTruncationIsDropped() throws {
        XCTAssertNil(CrashReport.fitted(try oversizedCrash(attributedFrames: 300)))
        let report = CrashReport.make(kind: .crash, payload: try oversizedCrash(attributedFrames: 300), occurredAt: occurred)
        XCTAssertNil(report)
    }

    func testPayloadUnderTheLimitIsSentAsIs() {
        let payload = Data(CrashReportFixtures.crashDiagnostic.utf8)
        XCTAssertEqual(CrashReport.fitted(payload), payload)
    }

    func testRequestBodyCarriesTheReportAndItsPayload() throws {
        let report = try XCTUnwrap(CrashReport.reports(fromDiagnosticPayload: CrashReportFixtures.diagnosticPayload,
                                                       occurredAt: occurred).first)
        let body = try object(report.requestBody())
        XCTAssertEqual(body["kind"] as? String, "crash")
        XCTAssertEqual(body["app_build"] as? String, "701")
        XCTAssertEqual(body["app_version"] as? String, "1.1.0")
        XCTAssertEqual(body["os_version"] as? String, "iPhone OS 26.1 (23B85)")
        XCTAssertEqual(body["device_model"] as? String, "iPhone17,1")
        XCTAssertEqual(body["occurred_at"] as? String, "2026-10-21T14:03:00Z")
        XCTAssertNotNil(body["environment"] as? String)
        let payload = try XCTUnwrap(body["payload"] as? [String: Any], "payload is a JSON object, not a string")
        let tree = try XCTUnwrap(payload["callStackTree"] as? [String: Any])
        let stacks = try XCTUnwrap(tree["callStacks"] as? [[String: Any]])
        let frame = try XCTUnwrap((stacks[1]["callStackRootFrames"] as? [[String: Any]])?.first)
        XCTAssertEqual((frame["address"] as? NSNumber)?.int64Value, 4_307_129_016, "large integers survive")
    }

    func testReportSurvivesTheQueuesTripToDisk() throws {
        let report = try XCTUnwrap(CrashReport.reports(fromDiagnosticPayload: CrashReportFixtures.diagnosticPayload,
                                                       occurredAt: occurred).first)
        let decoded = try CrashReport.decoder.decode(CrashReport.self, from: CrashReport.encoder.encode(report))
        XCTAssertEqual(decoded, report)
    }
}
