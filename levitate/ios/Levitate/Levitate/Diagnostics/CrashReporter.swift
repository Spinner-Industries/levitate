import Foundation
import MetricKit

/// Turns MetricKit's deliveries into crash reports (ADR 048). MetricKit holds
/// a diagnostic until a subscriber exists and hands it over on a later launch,
/// so `start()` runs once, as early in launch as possible.
///
/// MetricKit calls back on a background queue; only `Data` and `Date` cross
/// to the main actor, where the reports are built and queued.
@MainActor
final class CrashReporter: NSObject, MXMetricManagerSubscriber {
    static let shared = CrashReporter()

    private var isStarted = false

    func start() {
        guard !isStarted else { return }
        isStarted = true
        MXMetricManager.shared.add(self)
    }

    /// One report per crash and per hang. CPU-exception and disk-write
    /// diagnostics are ignored.
    nonisolated func didReceive(_ payloads: [MXDiagnosticPayload]) {
        let deliveries = payloads.map { (json: $0.jsonRepresentation(), end: $0.timeStampEnd) }
        Task { @MainActor in
            for delivery in deliveries {
                for report in CrashReport.reports(fromDiagnosticPayload: delivery.json, occurredAt: delivery.end) {
                    _ = await CrashReportQueue.shared.submit(report)
                }
            }
        }
    }

    /// One exit_metrics report per daily payload, carrying only the exit
    /// counts.
    nonisolated func didReceive(_ payloads: [MXMetricPayload]) {
        let deliveries = payloads.map {
            (json: $0.jsonRepresentation(), begin: $0.timeStampBegin, end: $0.timeStampEnd)
        }
        Task { @MainActor in
            for delivery in deliveries {
                guard let report = CrashReport.exitMetricsReport(
                    fromMetricPayload: delivery.json, timeStampBegin: delivery.begin, timeStampEnd: delivery.end)
                else { continue }
                _ = await CrashReportQueue.shared.submit(report)
            }
        }
    }
}
