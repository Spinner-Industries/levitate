import XCTest
@testable import Levitate

/// A group run a side at a time — all left, then all right (#3288): the
/// order, the rests, the logged set, and what follows it (Together steps,
/// the step counter, the duration estimate, the rest You lead starts).
@MainActor
final class GroupSideOrderTests: XCTestCase {

    // MARK: - Fixtures

    private static func exercise(_ id: String, laterality: Laterality = .unilateral, type: String = "set",
                                 duration: Int? = nil, sortOrder: Int = 0) -> WorkoutExercise {
        WorkoutExercise(
            id: id, workoutId: "w", movementId: nil, movementName: id.uppercased(), exerciseName: id.uppercased(),
            exerciseType: type, section: "main", sectionId: nil, sortOrder: sortOrder,
            suggestedSets: 2, suggestedReps: 8, resistanceType: nil, weightType: nil, laterality: laterality,
            suggestedDuration: duration, suggestedDistance: nil, distanceUnit: nil, restDuration: nil,
            interSideRestSec: nil, notes: nil, supersetId: "ss", movementNotes: nil, videoURL: nil,
            hasPhoto: false, movementInstructions: nil, exerciseCatalogId: nil, sets: nil, alternatives: nil,
            interval: nil, cardio: nil
        )
    }

    private static func group(_ order: SupersetSideOrder, rounds: Int = 2, kind: SupersetGroupKind = .superset,
                              between: Int = 15, after: Int = 90) -> Superset {
        Superset(id: "ss", workoutId: "w", name: "Arms", section: "main", sectionId: nil, sortOrder: 0,
                 rounds: rounds, groupKind: kind, isOptional: false, restBetweenExercisesSec: between,
                 restAfterRoundSec: after, sideOrder: order)
    }

    private static let threeSided = [
        exercise("a", sortOrder: 0), exercise("b", sortOrder: 1), exercise("c", sortOrder: 2),
    ]

    private typealias Step = GroupSideOrder.Step

    /// "L1" for member 0's left, "B2" for member 1 done whole, "|" for an
    /// after-round rest.
    private static func describe(_ group: Superset, _ members: [WorkoutExercise]) -> [String] {
        let steps = GroupSideOrder.steps(group, members: members)
        var out: [String] = []
        for step in steps {
            let side = step.side == .left ? "L" : step.side == .right ? "R" : "B"
            out.append("\(side)\(step.memberIndex + 1)")
            if GroupSideOrder.rest(after: step, in: steps) == .afterRound { out.append("|") }
        }
        return out
    }

    // MARK: - Order

    func testThreeOneSidedMembersTwoRoundsRunAllLeftThenAllRight() {
        XCTAssertEqual(Self.describe(Self.group(.perSide), Self.threeSided),
                       ["L1", "L2", "L3", "|", "R1", "R2", "R3", "|", "L1", "L2", "L3", "|", "R1", "R2", "R3"],
                       "each pass ends on the rest after round; the last ends the group with none")
    }

    func testRestsInsideAPassAreBetweenExercises() {
        let group = Self.group(.perSide)
        let steps = GroupSideOrder.steps(group, members: Self.threeSided)
        XCTAssertEqual(GroupSideOrder.rest(after: Step(memberIndex: 0, round: 1, side: .left), in: steps), .betweenExercises)
        XCTAssertEqual(GroupSideOrder.rest(after: Step(memberIndex: 1, round: 1, side: .right), in: steps), .betweenExercises)
        XCTAssertEqual(GroupSideOrder.rest(after: Step(memberIndex: 2, round: 2, side: .right), in: steps), .none)
    }

    func testABilateralMemberIsDoneOnceInTheLeftPass() {
        let members = [Self.exercise("a", sortOrder: 0), Self.exercise("b", laterality: .bilateral, sortOrder: 1),
                       Self.exercise("c", sortOrder: 2)]
        XCTAssertEqual(Self.describe(Self.group(.perSide, rounds: 1), members),
                       ["L1", "B2", "L3", "|", "R1", "R3"])
    }

    func testAOneSideOnlyMemberIsDoneOnceInTheLeftPass() {
        let members = [Self.exercise("a", sortOrder: 0), Self.exercise("b", laterality: .right, sortOrder: 1)]
        XCTAssertEqual(Self.describe(Self.group(.perSide, rounds: 1), members), ["L1", "B2", "|", "R1"])
    }

    func testAGroupWithNoEachSideMembersRunsAsPerExercise() {
        let members = [Self.exercise("a", laterality: .bilateral, sortOrder: 0),
                       Self.exercise("b", laterality: .left, sortOrder: 1)]
        XCTAssertFalse(GroupSideOrder.runsPerSide(Self.group(.perSide), members: members))
        XCTAssertEqual(GroupSideOrder.steps(Self.group(.perSide), members: members),
                       GroupSideOrder.steps(Self.group(.perExercise), members: members))
        XCTAssertEqual(Self.describe(Self.group(.perSide), members), ["B1", "B2", "|", "B1", "B2"])
    }

    func testPerExerciseIsUnchanged() {
        XCTAssertEqual(Self.describe(Self.group(.perExercise), Self.threeSided),
                       ["B1", "B2", "B3", "|", "B1", "B2", "B3"],
                       "each member does both its sides; rest after each round but the last")
    }

    func testAChooseOneGroupNeverRunsPerSide() {
        XCTAssertFalse(GroupSideOrder.runsPerSide(Self.group(.perSide, kind: .choice), members: Self.threeSided))
    }

    func testNextAndPreviousWalkTheOrder() {
        let steps = GroupSideOrder.steps(Self.group(.perSide), members: Self.threeSided)
        XCTAssertEqual(GroupSideOrder.next(after: Step(memberIndex: 2, round: 1, side: .left), in: steps),
                       Step(memberIndex: 0, round: 1, side: .right))
        XCTAssertEqual(GroupSideOrder.next(after: Step(memberIndex: 2, round: 1, side: .right), in: steps),
                       Step(memberIndex: 0, round: 2, side: .left))
        XCTAssertNil(GroupSideOrder.next(after: Step(memberIndex: 2, round: 2, side: .right), in: steps))
        XCTAssertEqual(GroupSideOrder.previous(before: Step(memberIndex: 0, round: 1, side: .right), in: steps),
                       Step(memberIndex: 2, round: 1, side: .left))
        XCTAssertNil(GroupSideOrder.previous(before: Step(memberIndex: 0, round: 1, side: .left), in: steps))
    }

    // MARK: - You lead

    func testYouLeadSidesFollowWhatIsWaiting() {
        let group = Self.group(.perSide)
        let bilateral = Self.exercise("b", laterality: .bilateral)
        XCTAssertEqual(GroupSideOrder.side(of: Self.threeSided[0], group: group, members: Self.threeSided, awaitsRight: false), .left)
        XCTAssertEqual(GroupSideOrder.side(of: Self.threeSided[0], group: group, members: Self.threeSided, awaitsRight: true), .right)
        XCTAssertEqual(GroupSideOrder.side(of: bilateral, group: group, members: Self.threeSided + [bilateral], awaitsRight: false), .both)
        XCTAssertEqual(GroupSideOrder.side(of: Self.threeSided[0], group: Self.group(.perExercise),
                                           members: Self.threeSided, awaitsRight: false), .both)
    }

    func testYouLeadRestsAfterEachSideInOrder() {
        let group = Self.group(.perSide, between: 15, after: 90)
        let rest = { (index: Int, side: GroupSideOrder.Side) in
            SessionRest.afterSet(for: Self.threeSided[index], superset: group, members: Self.threeSided,
                                 defaultRestDuration: 60, side: side)
        }
        XCTAssertEqual(rest(0, .left), SessionRest.Rest(duration: 15, restID: "a"))
        XCTAssertEqual(rest(2, .left), SessionRest.Rest(duration: 90, restID: "afterround-ss"),
                       "the left pass ends on the rest after round")
        XCTAssertEqual(rest(1, .right), SessionRest.Rest(duration: 15, restID: "b"))
        XCTAssertEqual(rest(2, .right), SessionRest.Rest(duration: 90, restID: "afterround-ss"))
    }

    func testYouLeadPerExerciseRestsAreUnchanged() {
        let group = Self.group(.perExercise, between: 15, after: 90)
        XCTAssertEqual(SessionRest.afterSet(for: Self.threeSided[0], superset: group, members: Self.threeSided,
                                            defaultRestDuration: 60),
                       SessionRest.Rest(duration: 15, restID: "a"))
        XCTAssertEqual(SessionRest.afterSet(for: Self.threeSided[2], superset: group, members: Self.threeSided,
                                            defaultRestDuration: 60),
                       SessionRest.Rest(duration: 90, restID: "afterround-ss"))
    }

    // MARK: - The logged set

    func testASidePassShowsAndLogsOneSide() {
        let left = GroupSideOrder.exercise(Self.threeSided[0], on: .left)
        let right = GroupSideOrder.exercise(Self.threeSided[0], on: .right)
        XCTAssertEqual(left.laterality, .left)
        XCTAssertEqual(left.laterality.sideName, "Left side")
        XCTAssertEqual(right.laterality.sideName, "Right side")
        XCTAssertEqual(left.id, "a", "the set still logs against the member")
        XCTAssertEqual(GroupSideOrder.exercise(Self.threeSided[0], on: .both).laterality, .unilateral)
    }

    func testTheLoggedSetCarriesBothSides() {
        var leftInput = ExerciseInput(weightText: "20", repsText: "10")
        leftInput.rir = 2
        let leftLogged = leftInput.loggedSet(for: "set", laterality: .left, weightUnit: "lb", distanceUnit: nil)
        let left = GroupSideOrder.leftSet(leftLogged)
        var rightInput = ExerciseInput(weightText: "20", repsText: "8")
        rightInput.rir = 1
        let rightLogged = rightInput.loggedSet(for: "set", laterality: .right, weightUnit: "lb", distanceUnit: nil)

        let done = GroupSideOrder.addingRight(rightLogged, to: left)

        XCTAssertEqual(done.id, left.id, "the right side fills in the left's set; no second set")
        XCTAssertEqual(done.reps, 10)
        XCTAssertEqual(done.weight, 20)
        XCTAssertEqual(done.rir, 2)
        XCTAssertEqual(done.repsRight, 8)
        XCTAssertEqual(done.weightRight, 20)
        XCTAssertEqual(done.rirRight, 1)
        XCTAssertTrue(done.isUnilateral)
    }

    func testATimedSetCarriesBothSides() {
        let left = GroupSideOrder.leftSet(LoggedSet(reps: nil, weight: nil, weightUnit: "lb", durationSeconds: 30,
                                                    distance: nil, distanceUnit: nil, bandBrand: "", bandColor: "", rir: nil))
        let right = LoggedSet(reps: nil, weight: nil, weightUnit: "lb", durationSeconds: 25,
                              distance: nil, distanceUnit: nil, bandBrand: "", bandColor: "", rir: nil)
        let done = GroupSideOrder.addingRight(right, to: left)
        XCTAssertEqual(done.durationSeconds, 30)
        XCTAssertEqual(done.durationRight, 25)
    }

    func testASessionEndedBetweenThePassesKeepsTheLeftSide() {
        let leftLogged = ExerciseInput(weightText: "20", repsText: "10")
            .loggedSet(for: "set", laterality: .left, weightUnit: "lb", distanceUnit: nil)
        let left = GroupSideOrder.leftSet(leftLogged)
        XCTAssertEqual(left.reps, 10)
        XCTAssertEqual(left.weight, 20)
        XCTAssertEqual(left.repsRight, 0, "the right side is logged unentered, as a unilateral set's side not done")
        XCTAssertEqual(left.weightRight, 0)
        XCTAssertEqual(left.durationRight, 0)
        XCTAssertFalse(left.isUnilateral, "nothing on the right yet")
    }

    func testUndoingARightSideKeepsTheLeft() {
        let left = GroupSideOrder.leftSet(ExerciseInput(weightText: "20", repsText: "10")
            .loggedSet(for: "set", laterality: .left, weightUnit: "lb", distanceUnit: nil))
        let right = ExerciseInput(weightText: "25", repsText: "6")
            .loggedSet(for: "set", laterality: .right, weightUnit: "lb", distanceUnit: nil)
        let undone = GroupSideOrder.removingRight(GroupSideOrder.addingRight(right, to: left))
        XCTAssertEqual(undone.id, left.id)
        XCTAssertEqual(undone.reps, 10)
        XCTAssertEqual(undone.repsRight, 0)
        XCTAssertEqual(undone.weightRight, 0)
        XCTAssertFalse(undone.isUnilateral)
    }

    // MARK: - Together, counter, duration

    func testTogetherStepsFollowTheSideOrder() {
        let group = Self.group(.perSide, rounds: 1, between: 15, after: 90)
        let members = [Self.exercise("a", sortOrder: 0), Self.exercise("b", laterality: .bilateral, sortOrder: 1)]
        let detail = WorkoutDetail(
            id: "w", name: "Arms", workoutType: "personalized", defaultSessionMode: "appLeads",
            defaultRestDuration: 60, editPermission: "full", notes: nil, sportId: nil, sportName: nil,
            setupDuration: 0, exerciseCount: members.count, rootId: "w", version: 1, createdBy: nil,
            sections: [], exercises: members, supersets: [group], origin: "user"
        )
        XCTAssertEqual(TogetherSteps.build(detail), [
            TogetherStep(label: "A · Round 1 · Left side", restSeconds: 15, workSeconds: nil),
            TogetherStep(label: "B · Round 1", restSeconds: 90, workSeconds: nil),
            TogetherStep(label: "A · Round 1 · Right side", restSeconds: 90, workSeconds: nil),
        ])
        let slots = WorkoutSlot.build(exercises: members, supersets: [group], sections: [])
        XCTAssertEqual(TogetherSteps.positions(slots), [
            TogetherStepPosition(slotIndex: 0, memberIndex: 0, round: 1, side: .left),
            TogetherStepPosition(slotIndex: 0, memberIndex: 1, round: 1, side: .both),
            TogetherStepPosition(slotIndex: 0, memberIndex: 0, round: 1, side: .right),
        ])
    }

    func testTheStepCounterCountsTheLeftPassThenTheRight() {
        let slots: [WorkoutSlot] = [.superset(Self.group(.perSide), Self.threeSided)]
        let total = slots[0].guidedUnitCount
        XCTAssertEqual(total, 6, "one per side, as before")
        let step = { (member: Int, side: GroupSideOrder.Side) in
            guidedExerciseStep(
                slots: slots, isSlotActive: { _ in true }, currentSlotIndex: 0, currentMemberIndex: member,
                currentExercise: GroupSideOrder.exercise(Self.threeSided[member], on: side),
                selectedChoiceIDs: [:], isOnSecondSide: false, currentSide: side, totalUnits: total)
        }
        XCTAssertEqual([step(0, .left), step(1, .left), step(2, .left), step(0, .right), step(1, .right), step(2, .right)],
                       [1, 2, 3, 4, 5, 6])
    }

    func testTheStepCounterIsUnchangedPerExercise() {
        let slots: [WorkoutSlot] = [.superset(Self.group(.perExercise), Self.threeSided)]
        XCTAssertEqual(guidedExerciseStep(
            slots: slots, isSlotActive: { _ in true }, currentSlotIndex: 0, currentMemberIndex: 1,
            currentExercise: Self.threeSided[1], selectedChoiceIDs: [:], isOnSecondSide: true, totalUnits: 6), 4)
    }

    func testTheDurationCountsTheExtraPassAndRests() {
        let members = Self.threeSided.map {
            Self.exercise($0.id, type: "timer", duration: 30, sortOrder: $0.sortOrder)
        }
        let total = { (order: SupersetSideOrder) in
            AppLeadsSessionDuration.totalSeconds(setupDuration: 0, defaultRestDuration: 60,
                                                 slots: [.superset(Self.group(order, between: 10, after: 60), members)])
        }
        // 2 rounds × 3 members × (30 + 30) of work; each pass rests 10 s twice
        // inside it (4 passes), and 60 s between passes (3 of them).
        XCTAssertEqual(total(.perSide), 360 + 4 * 2 * 10 + 3 * 60)
        // Per exercise: the two sides rest between them (the group's 10 s),
        // members rest 10 s twice a round, and 60 s between the two rounds.
        XCTAssertEqual(total(.perExercise), 2 * 3 * (30 * 2 + 10) + 2 * 2 * 10 + 60)
    }

    // MARK: - Authoring and decoding

    func testTheEditorOffersTheSideOrderOnlyWhereItDoesSomething() {
        XCTAssertTrue(GroupSideOrder.offersSideOrder(kind: .superset, members: Self.threeSided))
        XCTAssertFalse(GroupSideOrder.offersSideOrder(kind: .choice, members: Self.threeSided))
        XCTAssertFalse(GroupSideOrder.offersSideOrder(kind: .superset,
                                                      members: [Self.exercise("a", laterality: .bilateral)]))
        XCTAssertEqual(GroupSideOrder.savedSideOrder(.perSide, kind: .choice), .perExercise)
        XCTAssertEqual(GroupSideOrder.savedSideOrder(.perSide, kind: .superset), .perSide)
    }

    func testSideOrderDecodesAndDefaultsToPerExercise() throws {
        func decode(_ extra: String) throws -> Superset {
            let json = """
            {"id":"ss","workout_id":"w","name":"","section":"main","section_id":null,"sort_order":0,"rounds":2,
             "group_kind":"superset","is_optional":false,"rest_between_exercises_sec":15,"rest_after_round_sec":90\(extra)}
            """
            return try JSONDecoder().decode(Superset.self, from: Data(json.utf8))
        }
        XCTAssertEqual(try decode("").sideOrder, .perExercise, "a response built before side_order")
        XCTAssertEqual(try decode(#","side_order":"per_side""#).sideOrder, .perSide)
        XCTAssertEqual(try decode(#","side_order":"per_exercise""#).sideOrder, .perExercise)
        XCTAssertEqual(try decode(#","side_order":"something_new""#).sideOrder, .perExercise)
    }

    func testAGuidedPositionSavedBeforeTheRightPassStillLoads() throws {
        let json = #"{"slotIndex":1,"memberIndex":0,"round":2,"skippedSlotIDs":[],"skippedSectionIDs":[]}"#
        let position = try JSONDecoder().decode(WorkoutDraft.GuidedPosition.self, from: Data(json.utf8))
        XCTAssertNil(position.isRightPass)
    }

    // MARK: - Between You Lead and an embedded App Leads run

    private static func leftOnly(_ reps: Int) -> LoggedSet {
        GroupSideOrder.leftSet(ExerciseInput(repsText: String(reps))
            .loggedSet(for: "set", laterality: .left, weightUnit: "lb", distanceUnit: nil))
    }

    private static let perSideSlots: [WorkoutSlot] = [.superset(group(.perSide), threeSided)]

    func testLeavingBetweenThePassesHandsTheWaitingLeftsBackAndTheRoundIsNotDone() {
        // The run did round 1's left pass and returned to the list.
        let logs = ["a": [Self.leftOnly(10)], "b": [Self.leftOnly(9)], "c": [Self.leftOnly(8)]]
        let runAwaiting = Set(logs.values.flatMap { $0 }.map(\.id))

        let listAwaiting = AppLeadsSectionRun.mergingAwaitingRight(
            runAwaiting, into: [], logs: [:], sectionExerciseIDs: ["a", "b", "c"])

        XCTAssertEqual(listAwaiting, runAwaiting, "the list knows every left still waits for its right")
        XCTAssertFalse(AppLeadsSectionRun.isComplete(slots: Self.perSideSlots, logs: logs, awaitingRight: listAwaiting))
        XCTAssertEqual(GroupSideOrder.side(of: Self.threeSided[0], group: Self.group(.perSide), members: Self.threeSided,
                                           awaitsRight: listAwaiting.contains(logs["a"]![0].id)), .right,
                       "the list's next log for the member is its right side, not a new set")
        XCTAssertEqual(AppLeadsSectionRun.startPosition(slots: Self.perSideSlots, logs: logs, awaitingRight: listAwaiting),
                       .init(slotIndex: 0, memberIndex: 0, round: 1, isRightPass: true),
                       "playing the section again resumes on the right pass")
    }

    func testEnteringWithALeftWaitingStartsOnTheRightPass() {
        // In the list: every left of round 1 logged, and a's right done.
        let a = GroupSideOrder.addingRight(ExerciseInput(repsText: "10")
            .loggedSet(for: "set", laterality: .right, weightUnit: "lb", distanceUnit: nil), to: Self.leftOnly(10))
        let b = Self.leftOnly(9)
        let c = Self.leftOnly(8)
        let logs = ["a": [a], "b": [b], "c": [c]]

        XCTAssertEqual(AppLeadsSectionRun.startPosition(slots: Self.perSideSlots, logs: logs, awaitingRight: [b.id, c.id]),
                       .init(slotIndex: 0, memberIndex: 1, round: 1, isRightPass: true))
        XCTAssertEqual(AppLeadsSectionRun.startPosition(slots: Self.perSideSlots, logs: ["a": [Self.leftOnly(10)]],
                                                        awaitingRight: []),
                       .init(slotIndex: 0, memberIndex: 1, round: 1),
                       "the left pass finishes before any right")
    }

    func testARightDoneInTheRunIsNoLongerWaitingInTheList() {
        let b = Self.leftOnly(9)
        let elsewhere = UUID()
        let merged = AppLeadsSectionRun.mergingAwaitingRight(
            [], into: [b.id, elsewhere], logs: ["b": [b]], sectionExerciseIDs: ["a", "b", "c"])
        XCTAssertEqual(merged, [elsewhere], "the run filled in b's right; a set outside the section stays waiting")
    }

    func testWaitingSetsDoNotMoveAPerExerciseGroup() {
        let slots: [WorkoutSlot] = [.superset(Self.group(.perExercise), Self.threeSided)]
        let set = Self.leftOnly(10)
        XCTAssertEqual(AppLeadsSectionRun.startPosition(slots: slots, logs: ["a": [set]], awaitingRight: [set.id]),
                       .init(slotIndex: 0, memberIndex: 1, round: 1))
    }
}
