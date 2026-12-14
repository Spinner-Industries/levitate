import XCTest
@testable import Levitate

/// ADR 031 Task 17: decoding a deload and choosing the one Home shows.
final class DeloadTests: XCTestCase {
    private func deload(id: String = "d1", signal: String = "load_spike", status: String, disposition: String? = nil) throws -> Deload {
        let disp = disposition.map { "\"\($0)\"" } ?? "null"
        let json = """
        {"id":"\(id)","user_id":"u1","signal":"\(signal)",
         "reason":"Your training load over the last 7 days (300) is at least 150% of your average over the 28 days before (200 per 7 days).",
         "reduction_percent":40,"starts_at":"2026-10-09T15:00:00Z","ends_at":"2026-10-16T15:00:00Z",
         "disposition":\(disp),"decided_at":null,"created_at":"2026-10-09T15:00:00Z","status":"\(status)"}
        """
        return try JSONDecoder().decode(Deload.self, from: Data(json.utf8))
    }

    func testDecodesTheSignalAndDates() throws {
        let d = try deload(status: "offered")
        XCTAssertEqual(d.signal, "load_spike")
        XCTAssertTrue(d.reason.contains("training load"))
        XCTAssertEqual(d.reductionPercent, 40)
        XCTAssertNil(d.disposition)
        XCTAssertTrue(d.isOffered)
        XCTAssertNotNil(d.endDate)
    }

    func testSignalTitles() throws {
        XCTAssertEqual(try deload(signal: "load_spike", status: "offered").signalTitle, "Training load spiked")
        XCTAssertEqual(try deload(signal: "target_misses", status: "offered").signalTitle, "Missing your targets")
        XCTAssertEqual(try deload(signal: "form_breakdown", status: "offered").signalTitle, "Form breaking down")
    }

    func testCurrentIsTheOpenOrActiveDeload() throws {
        XCTAssertEqual(Deload.current([try deload(id: "a", status: "active", disposition: "accepted")])?.id, "a")
        XCTAssertEqual(Deload.current([try deload(id: "o", status: "offered")])?.id, "o")
        XCTAssertNil(Deload.current([
            try deload(id: "x", status: "dismissed", disposition: "dismissed"),
            try deload(id: "y", status: "completed", disposition: "accepted"),
            try deload(id: "z", status: "expired"),
        ]))
        XCTAssertNil(Deload.current([]))
    }
}
