import XCTest
@testable import Levitate

/// One section of a You Lead session run in App Leads.
final class AppLeadsSectionRunTests: XCTestCase {
    func testSlotsForOneSectionKeepItsSupersetAndChoiceGroup() throws {
        let slots = try mainSectionSlots()

        XCTAssertEqual(slots.map(\.id), ["press", "pair", "pick"])
        guard case .superset(let pair, let members) = slots[1] else { return XCTFail("Expected a superset slot") }
        XCTAssertEqual(pair.rounds, 2)
        XCTAssertEqual(members.map(\.id), ["pair-a", "pair-b"])
        guard case .choice(_, let options) = slots[2] else { return XCTFail("Expected a choice slot") }
        XCTAssertEqual(options.map(\.id), ["pick-a", "pick-b"])
        XCTAssertFalse(slots.flatMap(\.members).contains { $0.id == "warm" })
    }

    func testStartsAtFirstSetWhenNothingIsLogged() throws {
        let slots = try mainSectionSlots()

        XCTAssertEqual(AppLeadsSectionRun.startPosition(slots: slots, logs: [:]),
                       .init(slotIndex: 0))
        XCTAssertFalse(AppLeadsSectionRun.isComplete(slots: slots, logs: [:]))
    }

    func testStartSkipsALoggedSingleExerciseButNotAPartlyLoggedOne() throws {
        let slots = try mainSectionSlots()

        XCTAssertEqual(AppLeadsSectionRun.startPosition(slots: slots, logs: ["press": sets(2)]),
                       .init(slotIndex: 0))
        XCTAssertEqual(AppLeadsSectionRun.startPosition(slots: slots, logs: ["press": sets(3)]),
                       .init(slotIndex: 1))
    }

    func testStartResumesASupersetAtItsFirstUnloggedMemberAndRound() throws {
        let slots = try mainSectionSlots()

        XCTAssertEqual(
            AppLeadsSectionRun.startPosition(slots: slots, logs: ["press": sets(3), "pair-a": sets(1)]),
            .init(slotIndex: 1, memberIndex: 1, round: 1))
        XCTAssertEqual(
            AppLeadsSectionRun.startPosition(slots: slots, logs: ["press": sets(3), "pair-a": sets(2), "pair-b": sets(1)]),
            .init(slotIndex: 1, memberIndex: 1, round: 2))
        XCTAssertEqual(
            AppLeadsSectionRun.startPosition(slots: slots, logs: ["press": sets(3), "pair-a": sets(1), "pair-b": sets(1)]),
            .init(slotIndex: 1, memberIndex: 0, round: 2))
    }

    func testStartStaysOnAChoiceGroupUntilItsLoggedOptionIsDone() throws {
        let slots = try mainSectionSlots()
        var logs = ["press": sets(3), "pair-a": sets(2), "pair-b": sets(2)]

        XCTAssertEqual(AppLeadsSectionRun.startPosition(slots: slots, logs: logs), .init(slotIndex: 2))
        XCTAssertEqual(AppLeadsSectionRun.loggedChoices(slots: slots, logs: logs), [:])

        logs["pick-b"] = sets(1)
        XCTAssertEqual(AppLeadsSectionRun.loggedChoices(slots: slots, logs: logs), ["pick": "pick-b"])
        XCTAssertEqual(AppLeadsSectionRun.startPosition(slots: slots, logs: logs), .init(slotIndex: 2))

        logs["pick-b"] = sets(2)
        XCTAssertEqual(AppLeadsSectionRun.startPosition(slots: slots, logs: logs), .init(slotIndex: 3))
        XCTAssertTrue(AppLeadsSectionRun.isComplete(slots: slots, logs: logs))
    }

    func testSetsLoggedInOtherSectionsDoNotMoveTheStart() throws {
        let slots = try mainSectionSlots()

        XCTAssertEqual(AppLeadsSectionRun.startPosition(slots: slots, logs: ["warm": sets(5)]),
                       .init(slotIndex: 0))
    }

    func testEmbeddedRunSavesNoLogAndLeavesTheDraftAndLiveActivityAlone() {
        let embedded = AppLeadsSessionPolicy(embedded: true)

        XCTAssertFalse(embedded.savesWorkoutLog)
        XCTAssertFalse(embedded.writesDraft)
        XCTAssertFalse(embedded.startsAndEndsLiveActivity)
        XCTAssertFalse(embedded.runsSetup)
        XCTAssertFalse(embedded.asksReadiness)
        XCTAssertEqual(embedded.finishTitle, "Back to list")
        XCTAssertEqual(embedded.allDoneMessage, "Your sets are ready to go back to the list.")
    }

    func testWholeWorkoutRunIsUnchanged() {
        let whole = AppLeadsSessionPolicy(embedded: false)

        XCTAssertTrue(whole.savesWorkoutLog)
        XCTAssertTrue(whole.writesDraft)
        XCTAssertTrue(whole.startsAndEndsLiveActivity)
        XCTAssertTrue(whole.runsSetup)
        XCTAssertTrue(whole.asksReadiness)
        XCTAssertEqual(whole.finishTitle, "Finish")
        XCTAssertEqual(whole.allDoneMessage, "Your workout is ready to save.")
    }

    // MARK: - The list's play button

    func testSectionPrefersGuidedOnlyWhenMostExercisesAreTimed() throws {
        let detail = try makeDetail()
        let main = detail.exercises.filter { $0.sectionId == "main" }
        XCTAssertFalse(AppLeadsSectionRun.prefersGuided(main))

        let timed = try decodeExercises([
            exerciseJSON("t1", section: "main", sortOrder: 0, sets: 1, group: nil, type: "timer"),
            exerciseJSON("t2", section: "main", sortOrder: 1, sets: 1, group: nil, type: "interval"),
            exerciseJSON("s1", section: "main", sortOrder: 2, sets: 1, group: nil),
        ])
        XCTAssertTrue(AppLeadsSectionRun.prefersGuided(timed))
        // Exactly half is not most.
        XCTAssertFalse(AppLeadsSectionRun.prefersGuided(Array(timed.dropFirst())))
        XCTAssertFalse(AppLeadsSectionRun.prefersGuided([]))
    }

    func testMergingTakesTheRunsSetsForItsSectionAndKeepsTheRest() {
        let list = ["warm": sets(1), "press": sets(1), "pair-a": sets(1)]
        let returned = ["warm": sets(1), "press": sets(3), "pick-a": sets(2)]

        let merged = AppLeadsSectionRun.merging(
            returned, into: list, sectionExerciseIDs: ["press", "pair-a", "pair-b", "pick-a", "pick-b"])

        XCTAssertEqual(merged["warm"], list["warm"])
        XCTAssertEqual(merged["press"]?.count, 3)
        XCTAssertEqual(merged["pick-a"]?.count, 2)
        // A set undone in the run is gone from the list too.
        XCTAssertNil(merged["pair-a"])
        XCTAssertEqual(merged.values.reduce(0) { $0 + $1.count }, 6)
    }

    /// One session clock: a run hands back its clock, and the list keeps
    /// whichever counted on while the other was off screen.
    func testTheSessionClockKeepsTheTimeSpentInTheRun() {
        XCTAssertEqual(AppLeadsSectionRun.sessionClock(list: 600, run: 780), 780)
        XCTAssertEqual(AppLeadsSectionRun.sessionClock(list: 781, run: 780), 781)
    }

    func testReturnedRestLandsOnTheListsPane() {
        XCTAssertEqual(AppLeadsSectionRun.listRestID("press"), "press")
        XCTAssertEqual(AppLeadsSectionRun.listRestID("afterround-pair"), "afterround-pair")
        XCTAssertEqual(AppLeadsSectionRun.listRestID("interside-press"), "press")
    }

    func testNextSectionIsTheFirstLaterOneWithSetsLeftWrappingToTheTop() {
        let ids = ["warmup", "main", "finisher", "cooldown"]
        let open: Set<String> = ["warmup", "cooldown"]

        XCTAssertEqual(AppLeadsSectionRun.nextSectionID(after: "main", in: ids) { open.contains($0) }, "cooldown")
        XCTAssertEqual(AppLeadsSectionRun.nextSectionID(after: "cooldown", in: ids) { open.contains($0) }, "warmup")
        XCTAssertNil(AppLeadsSectionRun.nextSectionID(after: "main", in: ids) { _ in false })
        XCTAssertEqual(AppLeadsSectionRun.nextSectionID(after: "gone", in: ids) { open.contains($0) }, "warmup")
    }

    // MARK: - The coach's section mode

    private typealias State = AppLeadsSectionRun.SectionState

    func testPlayButtonFollowsTheSectionMode() throws {
        let main = try makeDetail().exercises.filter { $0.sectionId == "main" }
        XCTAssertEqual(AppLeadsSectionRun.playButtonStyle(sessionMode: nil, exercises: main), .outlined)
        XCTAssertNil(AppLeadsSectionRun.playButtonStyle(sessionMode: WorkoutSection.selfPaced, exercises: main))
        XCTAssertEqual(AppLeadsSectionRun.playButtonStyle(sessionMode: WorkoutSection.guided, exercises: main), .guided)

        let timed = try decodeExercises([exerciseJSON("t1", section: "main", sortOrder: 0, sets: 1, group: nil, type: "timer")])
        XCTAssertEqual(AppLeadsSectionRun.playButtonStyle(sessionMode: nil, exercises: timed), .filled)
        XCTAssertNil(AppLeadsSectionRun.playButtonStyle(sessionMode: WorkoutSection.selfPaced, exercises: timed))
    }

    func testAGuidedFirstSectionIsReachedAtOnce() {
        let sections = [State(id: "finisher", sessionMode: WorkoutSection.guided), State(id: "main")]
        XCTAssertEqual(AppLeadsSectionRun.guidedSectionToOffer(sections, offered: []), "finisher")
    }

    func testAGuidedSectionWaitsForEarlierSectionsToBeDone() {
        var sections = [State(id: "main"), State(id: "finisher", sessionMode: WorkoutSection.guided)]
        XCTAssertNil(AppLeadsSectionRun.guidedSectionToOffer(sections, offered: []))

        sections[0].hasUnloggedSets = false
        XCTAssertEqual(AppLeadsSectionRun.guidedSectionToOffer(sections, offered: []), "finisher")
    }

    func testSkippedAndOptionalEarlierSectionsDoNotHoldItBack() {
        let skipped = [State(id: "warmup", isOptional: true, isSkipped: true),
                       State(id: "finisher", sessionMode: WorkoutSection.guided)]
        XCTAssertEqual(AppLeadsSectionRun.guidedSectionToOffer(skipped, offered: []), "finisher")

        let untouchedOptional = [State(id: "accessory", isOptional: true),
                                 State(id: "finisher", sessionMode: WorkoutSection.guided)]
        XCTAssertEqual(AppLeadsSectionRun.guidedSectionToOffer(untouchedOptional, offered: []), "finisher")
    }

    func testASectionIsOfferedOnlyOnce() {
        let sections = [State(id: "main", hasUnloggedSets: false),
                        State(id: "finisher", sessionMode: WorkoutSection.guided),
                        State(id: "cooldown", sessionMode: WorkoutSection.guided)]
        XCTAssertEqual(AppLeadsSectionRun.guidedSectionToOffer(sections, offered: []), "finisher")
        // Offered and still unfinished, it holds back the next one.
        XCTAssertNil(AppLeadsSectionRun.guidedSectionToOffer(sections, offered: ["finisher"]))
    }

    func testNoOfferForASkippedDoneOrSelfPacedSection() {
        XCTAssertNil(AppLeadsSectionRun.guidedSectionToOffer(
            [State(id: "finisher", sessionMode: WorkoutSection.guided, isOptional: true, isSkipped: true)], offered: []))
        XCTAssertNil(AppLeadsSectionRun.guidedSectionToOffer(
            [State(id: "finisher", sessionMode: WorkoutSection.guided, hasUnloggedSets: false)], offered: []))
        XCTAssertNil(AppLeadsSectionRun.guidedSectionToOffer(
            [State(id: "finisher", sessionMode: WorkoutSection.selfPaced)], offered: []))
    }

    // MARK: - Fixture

    private func sets(_ count: Int) -> [LoggedSet] {
        (0..<count).map { _ in
            LoggedSet(reps: 5, weight: 50, weightUnit: "kg", durationSeconds: nil, distance: nil,
                      distanceUnit: nil, bandBrand: "", bandColor: "", rir: nil, weightRight: nil,
                      repsRight: nil, durationRight: nil, distanceRight: nil)
        }
    }

    /// The Main section's slots, built from only its exercises and groups as
    /// the You Lead list passes them.
    private func mainSectionSlots() throws -> [WorkoutSlot] {
        let detail = try makeDetail()
        return WorkoutSlot.build(
            exercises: detail.exercises.filter { $0.sectionId == "main" },
            supersets: detail.supersets.filter { $0.sectionId == "main" },
            sections: detail.sections
        )
    }

    private func decodeExercises(_ json: [String]) throws -> [WorkoutExercise] {
        try JSONDecoder().decode([WorkoutExercise].self, from: Data("[\(json.joined(separator: ","))]".utf8))
    }

    private func exerciseJSON(_ id: String, section: String, sortOrder: Int, sets: Int?, group: String?,
                              type: String = "set") -> String {
        """
        {"id":"\(id)","workout_id":"w","movement_id":null,"movement_name":"\(id)","exercise_name":"\(id)","exercise_type":"\(type)","section":"\(section)","section_id":"\(section)","sort_order":\(sortOrder),"suggested_sets":\(sets.map { "\($0)" } ?? "null"),"suggested_reps":5,"resistance_type":null,"weight_type":null,"is_bilateral":true,"suggested_duration":null,"suggested_distance":null,"distance_unit":null,"rest_duration":null,"inter_side_rest_sec":null,"notes":null,"superset_id":\(group.map { "\"\($0)\"" } ?? "null"),"is_optional":false,"movement_notes":null,"video_url":null,"has_photo":false,"movement_instructions":null,"catalog_exercise_id":null}
        """
    }

    private func makeDetail() throws -> WorkoutDetail {
        let exercises = [
            exerciseJSON("warm", section: "warmup", sortOrder: 0, sets: 1, group: nil),
            exerciseJSON("press", section: "main", sortOrder: 0, sets: 3, group: nil),
            exerciseJSON("pair-a", section: "main", sortOrder: 1, sets: nil, group: "pair"),
            exerciseJSON("pair-b", section: "main", sortOrder: 2, sets: nil, group: "pair"),
            exerciseJSON("pick-a", section: "main", sortOrder: 3, sets: 2, group: "pick"),
            exerciseJSON("pick-b", section: "main", sortOrder: 4, sets: 2, group: "pick"),
        ].joined(separator: ",")
        let data = Data("""
        {
          "id":"w","name":"Mixed","workout_type":"personalized","default_session_mode":"youLead",
          "default_rest_duration":60,"setup_duration":10,"edit_permission":"full","notes":null,
          "sport_id":null,"sport_name":null,"exercise_count":6,"root_id":"w","version":1,
          "created_at":"","updated_at":"",
          "sections":[
            {"id":"warmup","name":"Warmup","sort_order":0,"is_optional":false},
            {"id":"main","name":"Main","sort_order":1,"is_optional":false}
          ],
          "exercises":[\(exercises)],
          "supersets":[
            {"id":"pair","workout_id":"w","name":"Pair","section":"main","section_id":"main","sort_order":1,"rounds":2,"group_kind":"superset","is_optional":false,"rest_between_exercises_sec":10,"rest_after_round_sec":20},
            {"id":"pick","workout_id":"w","name":"Pick one","section":"main","section_id":"main","sort_order":3,"rounds":1,"group_kind":"choice","is_optional":false,"rest_between_exercises_sec":0,"rest_after_round_sec":0}
          ]
        }
        """.utf8)
        return try JSONDecoder().decode(WorkoutDetail.self, from: data)
    }
}
