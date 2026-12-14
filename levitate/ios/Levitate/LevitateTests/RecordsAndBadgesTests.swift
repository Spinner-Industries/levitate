import XCTest
@testable import Levitate

@MainActor
final class RecordsAndBadgesTests: XCTestCase {
    // MARK: - Grouping

    func testGroupsByFamilyThenMovementByName() {
        let earned = [
            badge("workouts", 25), badge("workouts", 10),
            badge("movement_sessions", 10, subject: "name:squat", name: "Squat"),
            // History since deleted: no progress row, but the tier still shows.
            badge("movement_sessions", 10, subject: "name:deadlift", name: "Deadlift")
        ]
        let progress = [
            progressRow("workouts", 30, next: 50),
            progressRow("streak_weeks", 1, next: 2),
            progressRow("tonnage_kg", 1500, next: 10_000),
            progressRow("movement_sessions", 12, next: 25, subject: "name:squat", name: "Squat"),
            progressRow("movement_sessions", 3, next: 10, subject: "name:bench", name: "Bench")
        ]

        let groups = RecordsAndBadgesModel.groups(earned: earned, progress: progress)

        XCTAssertEqual(groups.map(\.id), [
            "workouts", "streak_weeks", "tonnage_kg",
            "movement_sessions:name:bench", "movement_sessions:name:deadlift", "movement_sessions:name:squat"
        ])
        XCTAssertEqual(groups.map(\.title), ["Workouts", "Week streak", "Lifted", "Bench", "Deadlift", "Squat"])
        XCTAssertEqual(groups[0].earned.map(\.tier), [10, 25])
        XCTAssertEqual(try XCTUnwrap(groups[0].fraction), 0.6, accuracy: 1e-9)
        XCTAssertEqual(groups[5].earned.map(\.tier), [10])
        XCTAssertEqual(groups[5].nextTier, 25)
        XCTAssertNil(groups[4].progress)
        XCTAssertNil(RecordsAndBadgesModel.nextBadge(groups[4]))
    }

    func testFullyEarnedFamilyHasNoNextTier() {
        let groups = RecordsAndBadgesModel.groups(
            earned: [10, 25, 50, 100].map { badge("movement_sessions", $0, subject: "name:squat", name: "Squat") },
            progress: [progressRow("movement_sessions", 140, next: nil, subject: "name:squat", name: "Squat")]
        )
        let squat = try? XCTUnwrap(groups.last)

        XCTAssertEqual(squat?.title, "Squat")
        XCTAssertNil(squat?.nextTier)
        XCTAssertNil(squat?.fraction)
        XCTAssertNil(squat.flatMap { RecordsAndBadgesModel.progressText($0, weightUnit: "kg") })
    }

    func testNextBadgeIsTheLockedTier() throws {
        let group = try XCTUnwrap(RecordsAndBadgesModel.groups(earned: [], progress: [progressRow("streak_weeks", 3, next: 4)])
            .first { $0.id == "streak_weeks" })

        XCTAssertEqual(RecordsAndBadgesModel.nextBadge(group)?.tierText(weightUnit: "lb"), "4 weeks")
        XCTAssertEqual(RecordsAndBadgesModel.progressText(group, weightUnit: "lb"), "3 of 4 weeks")
    }

    // MARK: - Display-unit formatting

    func testKilogramThresholdsInTheDisplayUnit() throws {
        XCTAssertEqual(EarnedBadge.kilogramsText(10_000, weightUnit: "kg"), "10k kg")
        XCTAssertEqual(EarnedBadge.kilogramsText(10_000, weightUnit: "lb"), "≈22k lb")
        XCTAssertEqual(EarnedBadge.kilogramsText(250_000, weightUnit: "lb"), "≈551k lb")

        let tonnage = try XCTUnwrap(RecordsAndBadgesModel.groups(earned: [], progress: [progressRow("tonnage_kg", 1500, next: 10_000)])
            .first { $0.id == "tonnage_kg" })
        XCTAssertEqual(RecordsAndBadgesModel.progressText(tonnage, weightUnit: "kg"), "1.5k of 10k kg")
        XCTAssertEqual(RecordsAndBadgesModel.progressText(tonnage, weightUnit: "lb"), "≈3.3k of ≈22k lb")
    }

    func testRecordValuesInTheDisplayUnit() {
        XCTAssertEqual(RecordsAndBadgesModel.weightText(100, weightUnit: "kg"), "100 kg")
        XCTAssertEqual(RecordsAndBadgesModel.weightText(100, weightUnit: "lb"), "220.5 lb")
        XCTAssertEqual(RecordsAndBadgesModel.volumeText(450, weightUnit: "kg"), "450 kg")
        XCTAssertEqual(RecordsAndBadgesModel.volumeText(226.796185, weightUnit: "lb"), "500 lb")
        XCTAssertEqual(RecordsAndBadgesModel.durationText(75), "1:15")
        XCTAssertEqual(RecordsAndBadgesModel.durationText(3723), "1:02:03")
        XCTAssertEqual(RecordsAndBadgesModel.distanceText(5000, weightUnit: "kg"), "5 km")
        XCTAssertEqual(RecordsAndBadgesModel.distanceText(800, weightUnit: "kg"), "800 m")
        XCTAssertEqual(RecordsAndBadgesModel.distanceText(5000, weightUnit: "lb"), "3.1 mi")
        XCTAssertEqual(RecordsAndBadgesModel.distanceText(800, weightUnit: "lb"), "875 yd")
    }

    func testRecordRowsNewestFirstWithOnlyTheRecordsHeld() {
        let records = [
            ExerciseRecords(historyKey: "name:bench", movementName: "Bench",
                            weight: value(100, "2026-10-01T10:00:00Z"),
                            e1rm: value(116.4, "2026-09-01T10:00:00Z"),
                            repLadder: [RepLadderEntry(weightKg: 100, reps: 5)]),
            ExerciseRecords(historyKey: "name:run", movementName: "Run",
                            distance: value(5000, "2026-10-20T10:00:00Z")),
            // A ladder alone holds no record line, so the exercise isn't listed.
            ExerciseRecords(historyKey: "name:dip", movementName: "Dip",
                            repLadder: [RepLadderEntry(weightKg: 0, reps: 12)])
        ]

        let rows = RecordsAndBadgesModel.rows(records, weightUnit: "kg")

        XCTAssertEqual(rows.map(\.name), ["Run", "Bench"])
        XCTAssertEqual(rows[1].lines.map(\.label), ["Max weight", "Est. 1RM"])
        XCTAssertEqual(rows[1].lines.map(\.value), ["100 kg", "116.4 kg"])
        XCTAssertEqual(rows[1].latest, ServerDate.parse("2026-10-01T10:00:00Z"))
        XCTAssertEqual(RecordsAndBadgesModel.rows(records, weightUnit: "lb")[1].lines[0].value, "220.5 lb")
    }

    func testDatesShowTheYearOnlyOutsideThisYear() throws {
        let now = try XCTUnwrap(ServerDate.parse("2026-10-23T12:00:00Z"))
        let thisYear = try XCTUnwrap(ServerDate.parse("2026-10-01T12:00:00Z"))
        let lastYear = try XCTUnwrap(ServerDate.parse("2025-10-01T12:00:00Z"))

        XCTAssertFalse(RecordsAndBadgesModel.dateText(thisYear, now: now).contains("2026"))
        XCTAssertTrue(RecordsAndBadgesModel.dateText(lastYear, now: now).contains("2025"))
    }

    // MARK: - Loading and the empty state

    func testEmptyForAUserWithNoHistory() async {
        let model = RecordsAndBadgesModel(
            loadBadges: { BadgesSummary(earned: [], progress: [
                self.progressRow("workouts", 0, next: 10), self.progressRow("streak_weeks", 0, next: 2),
                self.progressRow("tonnage_kg", 0, next: 10_000)
            ]) },
            loadRecords: { [] }
        )

        await model.load()

        XCTAssertTrue(model.isEmpty)
        XCTAssertNil(model.errorMessage)
        XCTAssertEqual(model.badgeGroups.count, 3)
    }

    func testNotEmptyOnceAnythingIsLogged() async {
        let model = RecordsAndBadgesModel(
            loadBadges: { BadgesSummary(earned: [], progress: [self.progressRow("workouts", 1, next: 10)]) },
            loadRecords: { [] }
        )

        await model.load()

        XCTAssertFalse(model.isEmpty)
    }

    func testLoadFailureShowsAnError() async {
        struct Failure: Error {}
        let model = RecordsAndBadgesModel(loadBadges: { throw Failure() }, loadRecords: { [] })

        await model.load()

        XCTAssertEqual(model.errorMessage, "Failed to load records and badges.")
        XCTAssertFalse(model.isLoading)
    }

    func testDecodesBadgesPayload() throws {
        let json = """
        {"earned":[{"badge_key":"workouts","subject":"","subject_name":"","tier":10,"earned_at":"2026-10-01T10:00:00Z"}],
         "progress":[{"badge_key":"workouts","current":12,"next_tier":25,"tiers":[10,25,50]},
                     {"badge_key":"movement_sessions","subject":"name:squat","subject_name":"Squat","current":100,"next_tier":null,"tiers":[10,25,50,100]}]}
        """
        let summary = try JSONDecoder().decode(BadgesSummary.self, from: Data(json.utf8))

        XCTAssertEqual(summary.earned.first?.tier, 10)
        XCTAssertEqual(summary.progress[0].nextTier, 25)
        XCTAssertNil(summary.progress[0].subject)
        XCTAssertNil(summary.progress[1].nextTier)
        XCTAssertEqual(summary.progress[1].subjectName, "Squat")
    }

    // MARK: - Helpers

    private func badge(_ key: String, _ tier: Int, subject: String = "", name: String = "") -> EarnedBadge {
        EarnedBadge(badgeKey: key, subject: subject, subjectName: name, tier: tier, earnedAt: "2026-10-01T10:00:00Z")
    }

    private func progressRow(_ key: String, _ current: Double, next: Int?, subject: String? = nil, name: String? = nil) -> BadgeProgress {
        BadgeProgress(badgeKey: key, subject: subject, subjectName: name, current: current, nextTier: next, tiers: [])
    }

    private func value(_ v: Double, _ date: String) -> PersonalRecordValue {
        PersonalRecordValue(value: v, unit: "kg", achievedAt: date)
    }
}
