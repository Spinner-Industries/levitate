import Foundation

/// The saved draft for UI tests (#2354). Every UI-test launch starts without
/// one, so a session an earlier test left behind never puts a "Workout in
/// progress" card or a discard prompt in front of the next; launched with
/// `--ui-testing-resume-draft` as well, it starts with a You Lead session of
/// the fixture workout twenty minutes in, two sets of Push-Up logged.
enum WorkoutDraftUITestStub {
    static let launchArgument = "--ui-testing-resume-draft"

    static func prepare(arguments: [String] = ProcessInfo.processInfo.arguments,
                        store: WorkoutDraftStore = .shared) {
        guard arguments.contains(where: { $0.hasPrefix("--ui-testing") }) else { return }
        store.remove()
        if arguments.contains(launchArgument) { store.save(fixture) }
    }

    static var fixture: WorkoutDraft {
        // Push-Up is unilateral in the fixture: ten each side.
        func set() -> LoggedSet {
            LoggedSet(reps: 10, weight: nil, weightUnit: "lb", durationSeconds: nil, distance: nil,
                      distanceUnit: nil, bandBrand: "", bandColor: "", rir: nil, weightRight: nil,
                      repsRight: 10, durationRight: nil, distanceRight: nil)
        }
        var baseline = WorkoutExerciseCorrectionBaseline()
        baseline.register(WorkoutExercise.uiTestFixtures)
        return WorkoutDraft(
            workout: .uiTestFixture,
            sections: [.uiTestMain],
            plannedExercises: WorkoutExercise.uiTestFixtures,
            supersets: [],
            mode: WorkoutDraft.youLead,
            startedAt: Date().addingTimeInterval(-20 * 60),
            readiness: ReadinessCheckIn(),
            addedExercises: [],
            logs: ["fx-push-up": [set(), set()]],
            sessionNotes: "",
            exerciseNotes: [:],
            restAdjustments: SessionRestAdjustments(),
            correctionBaseline: baseline
        )
    }
}
