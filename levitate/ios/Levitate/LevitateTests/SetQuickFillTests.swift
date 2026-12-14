import XCTest
@testable import Levitate

/// Quick-fill for a set's inputs (#2346): the stepper increments, and copying a
/// Last Session row.
final class SetQuickFillTests: XCTestCase {

    // MARK: - Increment table

    func testWeightStepInPounds() {
        XCTAssertEqual(SetQuickFill.weightStep(unit: "lb", weightType: "dumbbell"), 2.5)
        XCTAssertEqual(SetQuickFill.weightStep(unit: "lb", weightType: nil), 2.5)
    }

    func testWeightStepInKilograms() {
        XCTAssertEqual(SetQuickFill.weightStep(unit: "kg", weightType: "kettlebell"), 1.25)
        XCTAssertEqual(SetQuickFill.weightStep(unit: "kg", weightType: nil), 1.25)
    }

    func testBarbellWeightStepIsDoubled() {
        XCTAssertEqual(SetQuickFill.weightStep(unit: "lb", weightType: "barbell"), 5)
        XCTAssertEqual(SetQuickFill.weightStep(unit: "kg", weightType: "barbell"), 2.5)
        XCTAssertEqual(SetQuickFill.weightStep(unit: "lb", weightType: "ezBar"), 5)
        XCTAssertEqual(SetQuickFill.weightStep(unit: "kg", weightType: "ez_bar"), 2.5)
    }

    func testRepsStepIsOne() {
        XCTAssertEqual(SetQuickFill.repsStep, 1)
    }

    // MARK: - Stepping

    func testSteppingUpAndDown() {
        XCTAssertEqual(SetQuickFill.stepped("100", by: 2.5), "102.5")
        XCTAssertEqual(SetQuickFill.stepped("102.5", by: 2.5), "105")
        XCTAssertEqual(SetQuickFill.stepped("20", by: -1.25), "18.75")
        XCTAssertEqual(SetQuickFill.stepped("10", by: Double(SetQuickFill.repsStep)), "11")
        XCTAssertEqual(SetQuickFill.stepped("10", by: -Double(SetQuickFill.repsStep)), "9")
    }

    func testSteppingAnEmptyFieldStartsFromZero() {
        XCTAssertEqual(SetQuickFill.stepped("", by: 5), "5")
        XCTAssertEqual(SetQuickFill.stepped("abc", by: 1), "1")
    }

    func testSteppingNeverGoesBelowZero() {
        XCTAssertEqual(SetQuickFill.stepped("1", by: -2.5), "0")
        XCTAssertEqual(SetQuickFill.stepped("", by: -1), "0")
    }

    func testRepeatedSteppingDoesNotDrift() {
        var text = "0"
        for _ in 0..<40 { text = SetQuickFill.stepped(text, by: 1.25) }
        XCTAssertEqual(text, "50")
        for _ in 0..<10 { text = SetQuickFill.stepped(text, by: -1.25) }
        XCTAssertEqual(text, "37.5")
    }

    // MARK: - Press and hold

    func testHoldStartsAfterAPauseThenQuickens() {
        let intervals = (0..<30).map(SetQuickFill.holdInterval(afterRepeats:))
        XCTAssertEqual(intervals[0], .milliseconds(400))
        XCTAssertLessThan(intervals[1], intervals[0])
        XCTAssertLessThan(intervals[29], intervals[1])
        for (earlier, later) in zip(intervals, intervals.dropFirst()) {
            XCTAssertLessThanOrEqual(later, earlier)
        }
    }

    // MARK: - Last Session row

    func testCopyingALastSessionRow() {
        let input = SetQuickFill.copying(setLog(reps: 10, weight: 135, repsRight: nil, weightRight: nil),
                                         into: ExerciseInput(weightText: "95", repsText: "5", rir: 1))
        XCTAssertEqual(input.repsText, "10")
        XCTAssertEqual(input.weightText, "135")
        XCTAssertEqual(input.rir, 1, "RIR is never pre-filled, so a copy keeps what was entered")
    }

    func testCopyingAUnilateralLastSessionRow() {
        let input = SetQuickFill.copying(setLog(reps: 8, weight: 25, repsRight: 7, weightRight: 27.5),
                                         into: ExerciseInput())
        XCTAssertEqual(input.repsText, "8")
        XCTAssertEqual(input.weightText, "25")
        XCTAssertEqual(input.repsRightText, "7")
        XCTAssertEqual(input.weightRightText, "27.5")
    }

    // MARK: - Left row fills the right (#2502)

    private func unilateral(reps: String = "", weight: String = "",
                            repsRight: String = "", weightRight: String = "") -> ExerciseInput {
        var input = ExerciseInput(weightText: weight, repsText: reps)
        input.repsRightText = repsRight
        input.weightRightText = weightRight
        return input
    }

    func testMirrorFillsAnEmptyRightSide() {
        XCTAssertEqual(SetQuickFill.mirrored(right: "", oldLeft: "", newLeft: "10", setByHand: false), "10")
        XCTAssertEqual(SetQuickFill.mirrored(right: "", oldLeft: "", newLeft: "10", setByHand: true), "10")
    }

    func testMirrorFollowsARightSideThatMatchedTheLeft() {
        XCTAssertEqual(SetQuickFill.mirrored(right: "10", oldLeft: "10", newLeft: "12", setByHand: false), "12")
        XCTAssertEqual(SetQuickFill.mirrored(right: "10", oldLeft: "10", newLeft: "12", setByHand: true), "12")
    }

    func testMirrorLeavesADeliberatelyDifferentRightSide() {
        XCTAssertEqual(SetQuickFill.mirrored(right: "8", oldLeft: "10", newLeft: "12", setByHand: true), "8")
    }

    /// A different R value the user didn't enter (history, #2648) still follows.
    func testMirrorFollowsADifferentRightSideTheUserDidNotEnter() {
        XCTAssertEqual(SetQuickFill.mirrored(right: "9", oldLeft: "10", newLeft: "7", setByHand: false), "7")
    }

    /// QA #2648: primed from history as L 10 / blank, R 9 / 0, typing 7 @ 50 on
    /// L carries to R.
    func testTypingTheLeftOverHistoryPrimedValuesFillsTheRight() {
        var input = unilateral(reps: "10", weight: "", repsRight: "9", weightRight: "0")
        input = SetQuickFill.settingLeft("", .reps, in: input)
        input = SetQuickFill.settingLeft("7", .reps, in: input)
        input = SetQuickFill.settingLeft("5", .weight, in: input)
        input = SetQuickFill.settingLeft("50", .weight, in: input)
        XCTAssertEqual(input.repsRightText, "7")
        XCTAssertEqual(input.weightRightText, "50")
    }

    func testSettingTheRightMarksItSetByHand() {
        let input = SetQuickFill.settingRight("8", .reps, in: unilateral(reps: "10", repsRight: "10"))
        XCTAssertEqual(input.repsRightText, "8")
        XCTAssertEqual(input.repsText, "10")
        XCTAssertEqual(input.rightSetByHand, [.reps])
    }

    func testWritingBackTheSameRightValueDoesNotMarkIt() {
        let input = SetQuickFill.settingRight("9", .reps, in: unilateral(reps: "10", repsRight: "9"))
        XCTAssertEqual(input.rightSetByHand, [])
        XCTAssertEqual(SetQuickFill.settingLeft("7", .reps, in: input).repsRightText, "7")
    }

    func testARightValueEnteredByHandStaysWhenTheLeftChanges() {
        var input = SetQuickFill.settingRight("8", .reps, in: unilateral(reps: "10", repsRight: "10"))
        input = SetQuickFill.settingLeft("12", .reps, in: input)
        XCTAssertEqual(input.repsRightText, "8")
    }

    func testLastSessionLetsTheRightFollowAgain() {
        let edited = SetQuickFill.settingRight("8", .reps, in: unilateral(reps: "10", repsRight: "10"))
        let copied = SetQuickFill.copying(setLog(reps: 8, weight: 25, repsRight: 7, weightRight: 27.5), into: edited)
        XCTAssertEqual(SetQuickFill.settingLeft("9", .reps, in: copied).repsRightText, "9")
    }

    func testClearingTheLeftClearsAFollowingRight() {
        let input = SetQuickFill.settingLeft("", .reps, in: unilateral(reps: "10", repsRight: "10"))
        XCTAssertEqual(input.repsText, "")
        XCTAssertEqual(input.repsRightText, "")
    }

    func testClearingTheLeftKeepsADifferentRight() {
        let edited = SetQuickFill.settingRight("35", .weight, in: unilateral(weight: "30", weightRight: "30"))
        let input = SetQuickFill.settingLeft("", .weight, in: edited)
        XCTAssertEqual(input.weightText, "")
        XCTAssertEqual(input.weightRightText, "35")
    }

    func testTypingTheLeftRowFillsTheRightRow() {
        var input = unilateral()
        input = SetQuickFill.settingLeft("1", .reps, in: input)
        input = SetQuickFill.settingLeft("10", .reps, in: input)
        input = SetQuickFill.settingLeft("2", .weight, in: input)
        input = SetQuickFill.settingLeft("25", .weight, in: input)
        XCTAssertEqual(input.repsRightText, "10")
        XCTAssertEqual(input.weightRightText, "25")
    }

    /// Reps and weight follow separately: an edited right weight stays, the
    /// right reps still follow.
    func testAnEditedRightFieldStaysWhileTheOtherFollows() {
        var input = unilateral(reps: "10", weight: "25", repsRight: "10", weightRight: "25")
        input = SetQuickFill.settingRight("20", .weight, in: input)
        input = SetQuickFill.settingLeft("30", .weight, in: input)
        input = SetQuickFill.settingLeft("12", .reps, in: input)
        XCTAssertEqual(input.weightText, "30")
        XCTAssertEqual(input.weightRightText, "20")
        XCTAssertEqual(input.repsRightText, "12")
    }

    func testSteppingTheLeftCarriesToTheRight() {
        let stepped = SetQuickFill.stepped("25", by: SetQuickFill.weightStep(unit: "lb", weightType: "dumbbell"))
        let input = SetQuickFill.settingLeft(stepped, .weight, in: unilateral(weight: "25", weightRight: "25"))
        XCTAssertEqual(input.weightRightText, "27.5")
    }

    func testSettingTheLeftLeavesRIRAlone() {
        var input = unilateral(reps: "10", repsRight: "10")
        input.rir = 2
        input.rirRight = 1
        input = SetQuickFill.settingLeft("12", .reps, in: input)
        XCTAssertEqual(input.rir, 2)
        XCTAssertEqual(input.rirRight, 1)
    }

    func testLastSessionCopyKeepsEachSidesOwnValuesOverMirroredInputs() {
        let mirrored = unilateral(reps: "10", weight: "30", repsRight: "10", weightRight: "30")
        let input = SetQuickFill.copying(setLog(reps: 8, weight: 25, repsRight: 7, weightRight: 27.5), into: mirrored)
        XCTAssertEqual(input.repsText, "8")
        XCTAssertEqual(input.repsRightText, "7")
        XCTAssertEqual(input.weightRightText, "27.5")
    }

    private func setLog(reps: Int?, weight: Double?, repsRight: Int?, weightRight: Double?) -> SetLog {
        SetLog(
            id: "s1", exerciseID: "ex1", historyKey: nil,
            movementName: "Row", setNumber: 1,
            weight: weight, weightUnit: "lb", reps: reps, durationSeconds: nil,
            distance: nil, distanceUnit: nil, bandBrand: nil, bandColor: nil,
            rir: nil, rirRight: nil, weightRight: weightRight, repsRight: repsRight,
            durationRight: nil, distanceRight: nil
        )
    }
}
