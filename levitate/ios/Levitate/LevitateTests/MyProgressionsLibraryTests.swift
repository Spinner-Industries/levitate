import XCTest
@testable import Levitate

/// A program started from one of your own progressions is listed under
/// Enrolled Programs at once, and only once.
@MainActor
final class MyProgressionsLibraryTests: XCTestCase {
    func testAStartedProgramIsListedFirst() throws {
        var library = MyProgressionsLibrary(enrolled: [try item(enrollmentId: "enrollment-1")])
        library.addEnrollment(try item(enrollmentId: "enrollment-2"))
        XCTAssertEqual(library.enrolled.map(\.id), ["enrollment-2", "enrollment-1"])
    }

    /// The API answers with the existing enrollment when there already is one.
    func testAddingTheSameEnrollmentAgainChangesNothing() throws {
        var library = MyProgressionsLibrary()
        library.addEnrollment(try item(enrollmentId: "enrollment-1"))
        library.addEnrollment(try item(enrollmentId: "enrollment-2"))
        let before = library.enrolled
        library.addEnrollment(try item(enrollmentId: "enrollment-1"))
        XCTAssertEqual(library.enrolled, before)
    }

    private func item(enrollmentId: String) throws -> EnrolledItem {
        let progression = try JSONDecoder().decode(Progression.self, from: Data(#"""
        {"id": "progression-1", "root_id": "progression-1", "version": 1, "name": "Base Block",
         "category": "full body", "difficulty": "Beginner", "total_weeks": 4, "workouts_per_week": 3,
         "source": "user", "structure": "{}", "is_marketplace": false,
         "created_at": "2026-12-01T00:00:00Z", "updated_at": "2026-12-01T00:00:00Z"}
        """#.utf8))
        let enrollment = ProgressionEnrollment(
            id: enrollmentId, progressionId: progression.id, assignedByUserId: nil, startDate: "2026-12-28",
            status: "active", lastScheduledWeek: 0, createdAt: "2026-12-28T00:00:00Z", updatedAt: "2026-12-28T00:00:00Z"
        )
        return EnrolledItem(progression: progression, enrollment: enrollment)
    }
}
