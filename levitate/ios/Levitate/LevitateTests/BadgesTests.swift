import XCTest
@testable import Levitate

final class BadgesTests: XCTestCase {
    func testDecodesCreateResponseWithBadges() throws {
        let log = try decodeLog(badges: """
        ,"badges_earned":[{"badge_key":"workouts","subject":"","subject_name":"","tier":10,"earned_at":"2026-10-23T10:00:00Z"},
          {"badge_key":"movement_sessions","subject":"name:squat","subject_name":"Squat","tier":10,"earned_at":"2026-10-23T10:00:00Z"}]
        """)

        XCTAssertEqual(log.badgesEarned?.count, 2)
        XCTAssertEqual(log.badgesEarned?.first?.family, .workouts)
        XCTAssertEqual(log.badgesEarned?.last?.subjectName, "Squat")
    }

    func testDecodesCreateResponseFromAnOlderServer() throws {
        let log = try decodeLog(badges: "")

        XCTAssertNil(log.badgesEarned)
        XCTAssertEqual(EarnedBadge.union([log]), [])
    }

    func testDecodesAnEmptyBadgeList() throws {
        XCTAssertEqual(try decodeLog(badges: #","badges_earned":[]"#).badgesEarned, [])
    }

    func testUnionAcrossLogsDedupesAndOrdersByFamily() throws {
        let first = try decodeLog(badges: """
        ,"badges_earned":[{"badge_key":"tonnage_kg","subject":"","subject_name":"","tier":10000},
          {"badge_key":"workouts","subject":"","subject_name":"","tier":10}]
        """)
        let second = try decodeLog(badges: """
        ,"badges_earned":[{"badge_key":"workouts","subject":"","subject_name":"","tier":10},
          {"badge_key":"streak_weeks","subject":"","subject_name":"","tier":2}]
        """)

        XCTAssertEqual(EarnedBadge.union([first, second]).map(\.badgeKey), ["workouts", "streak_weeks", "tonnage_kg"])
    }

    func testTierTextFormatsThresholdsInTheDisplayUnit() {
        XCTAssertEqual(badge("workouts", 10).tierText(weightUnit: "lb"), "10")
        XCTAssertEqual(badge("streak_weeks", 4).tierText(weightUnit: "kg"), "4 weeks")
        XCTAssertEqual(badge("movement_sessions", 25).tierText(weightUnit: "kg"), "25 sessions")
        XCTAssertEqual(badge("tonnage_kg", 10_000).tierText(weightUnit: "kg"), "10k kg")
        XCTAssertEqual(badge("tonnage_kg", 10_000).tierText(weightUnit: "lb"), "≈22k lb")
        XCTAssertEqual(badge("tonnage_kg", 1_000_000).tierText(weightUnit: "lb"), "≈2.2M lb")
        XCTAssertEqual(badge("tonnage_kg", 1_000_000).tierText(weightUnit: "kg"), "1M kg")
    }

    func testCompactFormatter() {
        XCTAssertEqual(EarnedBadge.compact(950), "950")
        XCTAssertEqual(EarnedBadge.compact(4500), "4.5k")
        XCTAssertEqual(EarnedBadge.compact(22_046), "22k")
    }

    func testTitlesAndSpokenLabels() {
        XCTAssertEqual(badge("workouts", 10).title, "Workouts")
        XCTAssertEqual(badge("workouts", 10).accessibilityLabel(weightUnit: "lb"), "10 workouts badge")
        let squat = EarnedBadge(badgeKey: "movement_sessions", subject: "name:squat", subjectName: "Squat", tier: 10)
        XCTAssertEqual(squat.title, "Squat")
        XCTAssertEqual(squat.accessibilityLabel(weightUnit: "lb"), "Squat, 10 sessions badge")
        XCTAssertEqual(badge("tonnage_kg", 10_000).accessibilityLabel(weightUnit: "lb"), "Lifted about 22 thousand pounds badge")
        XCTAssertEqual(badge("someday_family", 3).title, "Badge")
    }

    private func badge(_ key: String, _ tier: Int) -> EarnedBadge {
        EarnedBadge(badgeKey: key, tier: tier)
    }

    private func decodeLog(badges: String) throws -> WorkoutLog {
        let json = """
        {"id":"log-1","workout_id":null,"scheduled_workout_id":null,"gym_id":null,
         "date":"2026-10-23T10:00:00Z","duration_seconds":600,"session_mode":"youLead",
         "notes":null,"created_at":"2026-10-23T10:00:00Z"\(badges)}
        """
        return try JSONDecoder().decode(WorkoutLog.self, from: Data(json.utf8))
    }
}
