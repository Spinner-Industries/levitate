import XCTest
import Foundation
@testable import Levitate

final class ProgressionEnrollmentTests: XCTestCase {

    /// The API sends the DATE column as a UTC-midnight timestamp, which the
    /// "yyyy-MM-dd" parser rejected, so the raw timestamp was shown.
    func testEnrollmentStartDateFormatsTheServerTimestamp() throws {
        let json = """
        {"id": "e", "progression_id": "p", "assigned_by_user_id": null,
         "start_date": "2026-11-16T00:00:00Z", "status": "active", "last_scheduled_week": 0,
         "created_at": "2026-11-13T00:00:00Z", "updated_at": "2026-11-13T00:00:00Z"}
        """
        let enrollment = try JSONDecoder().decode(ProgressionEnrollment.self, from: Data(json.utf8))
        XCTAssertFalse(enrollment.formattedStartDate.contains("T00:00:00Z"))
        XCTAssertTrue(enrollment.formattedStartDate.contains("16"))
    }
}
