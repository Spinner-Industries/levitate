import Foundation

/// Stands in for the profile API when UI tests drive the onboarding gate.
///
/// `--ui-testing` skips the gate and opens `MainTabView` directly, so it can't
/// cover what a new user actually sees. Launching with `--ui-testing-onboarding`
/// runs the real gate in `RootView` — profile load, terms, suspension — against
/// this stub. Sign in with Apple is a system sheet a UI test can't drive, so the
/// test starts signed in.
///
/// Configured through the launch environment, like `UI_TEST_APP_CONFIG`:
///   * `UI_TEST_PROFILE` — `new` (default), `onboarding` (terms accepted,
///     onboarding not yet done), `accepted` (an existing account, onboarded
///     by the API's backfill), or `suspended`
///   * `UI_TEST_PROFILE_FAILURES` — profile loads that fail before one succeeds
///   * `UI_TEST_PROFILE_DELAY` — seconds each profile load takes, none by default
///   * `UI_TEST_ACCEPT_TERMS_FAILURE=1` — accepting terms fails
///   * `UI_TEST_ONBOARDING_FAILURE=1` — saving onboarding answers fails
///   * `UI_TEST_KEEP_TOUR=1` — keep the first workout tour as an earlier
///     launch left it, for a test that relaunches
///
/// What the app saves is kept, so a reload on foreground sees it as the API would.
///
/// The starter step gets two Marketplace progressions — "Starter
/// Strength" (strength) and "Muscle Builder" (hypertrophy) — and one workout,
/// "Sprint Session", for the no-match fallback. Week one scheduled and
/// workouts added here are what Home's plan shows (`weekPlan()`). Each of
/// them opens as Push-Up and Plank Hold (`workoutDetail`), and a session
/// saved from one is answered here (`saveLog`), so the first workout tour
/// runs from Home to the completion screen. A workout created in Train is
/// kept here, with the exercises added to it (from a catalog of Squat
/// alone) and its place on This Week, for the guided first workout.
@MainActor
final class OnboardingUITestStub {
    static let launchArgument = "--ui-testing-onboarding"

    static var isEnabled: Bool {
        ProcessInfo.processInfo.arguments.contains(launchArgument)
    }

    /// One per launch, shared by the gate and Home's plan.
    static let shared = OnboardingUITestStub()

    private let environment: [String: String]
    private var remainingProfileFailures: Int
    private var profile: UserProfile
    private var scheduled: [ScheduledWorkout] = []
    private var queued: [QueuedWorkout] = []
    private var created: [WorkoutDetail] = []

    init(environment: [String: String] = ProcessInfo.processInfo.environment) {
        self.environment = environment
        self.remainingProfileFailures = Int(environment["UI_TEST_PROFILE_FAILURES"] ?? "") ?? 0
        switch environment["UI_TEST_PROFILE"] ?? "new" {
        case "onboarding":
            profile = Self.profile(termsAcceptedAt: Self.timestamp)
        case "accepted":
            profile = Self.existingAccount()
        case "suspended":
            profile = Self.profile(
                termsAcceptedAt: Self.existingAccountTermsAcceptedAt,
                onboardingCompletedAt: Self.existingAccountTermsAcceptedAt,
                suspendedAt: Self.timestamp,
                suspensionReason: "Suspended for UI testing."
            )
        default:
            profile = Self.profile(termsAcceptedAt: nil)
        }
        // Answers left pending by an earlier test run would hide onboarding,
        // and its tour or unfinished session would show on Home.
        if Self.isEnabled {
            OnboardingCompletion.clearPending(for: Self.userID)
            WorkoutDraftStore.shared.remove()
            if environment["UI_TEST_KEEP_TOUR"] != "1" {
                UserDefaults.standard.removeObject(forKey: FirstWorkoutTour.key(for: Self.userID))
                UserDefaults.standard.removeObject(forKey: FirstWorkoutGuide.key(for: Self.userID))
            }
        }
    }

    func fetchProfile() async throws -> UserProfile {
        if let delay = Double(environment["UI_TEST_PROFILE_DELAY"] ?? "") {
            try await Task.sleep(for: .seconds(delay))
        }
        if remainingProfileFailures > 0 {
            remainingProfileFailures -= 1
            throw URLError(.cannotConnectToHost)
        }
        return profile
    }

    func acceptTerms() async throws -> UserProfile {
        if environment["UI_TEST_ACCEPT_TERMS_FAILURE"] == "1" {
            throw URLError(.cannotConnectToHost)
        }
        profile.termsAcceptedAt = Self.timestamp
        return profile
    }

    func setTrainingStart(_ startedOn: String?) async throws -> UserProfile {
        try failOnboardingIfConfigured()
        profile.resistanceTrainingStartedOn = startedOn
        return profile
    }

    func setOnboarding(trainingFocus: TrainingFocus?, completed: Bool) async throws -> UserProfile {
        try failOnboardingIfConfigured()
        profile.trainingFocus = trainingFocus?.rawValue
        if completed, profile.onboardingCompletedAt == nil {
            profile.onboardingCompletedAt = Self.timestamp
        }
        return profile
    }

    func weekPlan() -> WeekPlan {
        WeekPlan(queued: queued, scheduled: scheduled)
    }

    /// A workout created in Train as it is now; any other on the week, as
    /// the App Leads fixture's two exercises.
    func workoutDetail(id: String) -> WorkoutDetail {
        if let made = created.first(where: { $0.id == id }) { return made }
        let name = scheduled.first { $0.workoutId == id }?.workoutName
            ?? queued.first { $0.workoutId == id }?.workoutName
            ?? id
        return WorkoutDetail(
            id: id, name: name, workoutType: "personal",
            defaultSessionMode: "youLead", defaultRestDuration: 60, editPermission: "full",
            notes: nil, sportId: nil, sportName: nil, setupDuration: 0, exerciseCount: 2,
            rootId: id, version: 1, createdBy: nil,
            sections: [.uiTestMain], exercises: WorkoutExercise.uiTestFixtures, supersets: []
        )
    }

    func createWorkout(name: String, defaultSessionMode: String, defaultRestDuration: Int) -> Workout {
        let id = "stub-created-\(created.count + 1)"
        created.append(WorkoutDetail(
            id: id, name: name, workoutType: "personalized",
            defaultSessionMode: defaultSessionMode, defaultRestDuration: defaultRestDuration, editPermission: "full",
            notes: nil, sportId: nil, sportName: nil, setupDuration: 0, exerciseCount: 0,
            rootId: id, version: 1, createdBy: Self.userID.uuidString.lowercased(),
            sections: [.uiTestMain], exercises: [], supersets: []
        ))
        return Workout(
            id: id, name: name, workoutType: "personalized", defaultSessionMode: defaultSessionMode,
            defaultRestDuration: defaultRestDuration, setupDuration: 0, editPermission: "full",
            notes: nil, sportId: nil, sportName: nil, exerciseCount: 0, rootId: id, version: 1,
            createdAt: Self.timestamp, updatedAt: Self.timestamp
        )
    }

    func library() -> MyWorkoutsLibrary {
        MyWorkoutsLibrary(personalized: created.map { detail in
            Workout(
                id: detail.id, name: detail.name, workoutType: detail.workoutType,
                defaultSessionMode: detail.defaultSessionMode, defaultRestDuration: detail.defaultRestDuration,
                setupDuration: 0, editPermission: detail.editPermission, notes: nil, sportId: nil, sportName: nil,
                exerciseCount: detail.exercises.count, rootId: detail.rootId, version: 1,
                createdAt: Self.timestamp, updatedAt: Self.timestamp
            )
        })
    }

    var exerciseLibrary: ExercisePickerLibrary {
        ExercisePickerLibrary(catalog: Exercise.uiTestFixtures.filter { $0.name == "Squat" })
    }

    func addExercise(_ exercise: Exercise, to workoutId: String, sets: Int?, reps: Int?,
                     section: String, sectionId: String?) -> WorkoutExercise {
        let index = created.firstIndex { $0.id == workoutId }
        let added = WorkoutExercise(
            id: "stub-exercise-\(UUID().uuidString)", workoutId: workoutId, movementId: exercise.movementId,
            movementName: exercise.movementName, exerciseName: exercise.name, exerciseType: exercise.exerciseType,
            section: section, sectionId: sectionId, sortOrder: index.map { created[$0].exercises.count } ?? 0,
            suggestedSets: sets, suggestedReps: reps, resistanceType: exercise.resistanceType,
            weightType: exercise.weightType, laterality: exercise.laterality, suggestedDuration: nil,
            suggestedDistance: nil, distanceUnit: nil, restDuration: nil, interSideRestSec: nil, notes: nil,
            supersetId: nil, movementNotes: nil, videoURL: nil, hasPhoto: false, movementInstructions: nil,
            exerciseCatalogId: exercise.id, sets: nil, alternatives: nil, interval: nil, cardio: nil
        )
        if let index { created[index].exercises.append(added) }
        return added
    }

    /// Adds to This Week, as Home's plan then shows it.
    func queue(workoutId: String?, workoutName: String) -> QueuedWorkout {
        let item = Self.queuedWorkout(workoutID: workoutId ?? "", name: workoutName)
        queued.append(item)
        return item
    }

    func saveLog(workoutID: String?, scheduledWorkoutID: String?, durationSeconds: Int) -> WorkoutLog {
        WorkoutLog(
            id: "stub-log-\(UUID().uuidString)", workoutID: workoutID, scheduledWorkoutID: scheduledWorkoutID,
            gymId: nil, date: Self.timestamp, durationSeconds: durationSeconds, sessionMode: "appLeads",
            notes: nil, createdAt: Self.timestamp
        )
    }

    var starterService: StarterProgramService {
        StarterProgramService(
            fetchProgressions: { Self.progressions },
            fetchWorkouts: { [Self.sprintSession] },
            enroll: { progressionId, startDate in
                Self.enrollment(progressionId: progressionId, startDate: startDate)
            },
            scheduleWeek: { [self] enrollmentId, weekNumber, assignments in
                let names = Dictionary(
                    Self.progressions.flatMap { $0.entriesForWeek(weekNumber) }.map { ($0.workoutRootId, $0.name) },
                    uniquingKeysWith: { first, _ in first }
                )
                scheduled += assignments.map { assignment in
                    ScheduledWorkout(
                        id: "stub-scheduled-\(assignment.workoutRootId)", workoutId: assignment.workoutRootId,
                        workoutName: names[assignment.workoutRootId] ?? assignment.workoutRootId,
                        enrollmentId: enrollmentId, weekNumber: weekNumber, dayInWeek: assignment.dayInWeek,
                        date: "\(assignment.date)T00:00:00Z", notes: nil, flagReason: nil, flagNote: nil,
                        createdAt: Self.timestamp, updatedAt: Self.timestamp,
                        assignedByCoach: nil, coachName: nil, coachUserId: nil, coachClientRelationshipId: nil
                    )
                }
            },
            addWorkout: { [self] workout in
                queued.append(Self.queuedWorkout(workoutID: workout.id, name: workout.name))
            }
        )
    }

    private func failOnboardingIfConfigured() throws {
        if environment["UI_TEST_ONBOARDING_FAILURE"] == "1" {
            throw URLError(.cannotConnectToHost)
        }
    }

    private static let timestamp = "2026-01-01T00:00:00Z"

    /// An account that accepted Terms before onboarding existed. The API's
    /// 20261101201654_add_onboarding_fields migration grandfathers such
    /// accounts by setting onboarding_completed_at to their terms_accepted_at,
    /// so the returning user here looks the way production accounts do.
    private static let existingAccountTermsAcceptedAt = "2026-09-01T12:00:00Z"

    private static func existingAccount() -> UserProfile {
        profile(termsAcceptedAt: existingAccountTermsAcceptedAt,
                onboardingCompletedAt: existingAccountTermsAcceptedAt)
    }
    private static let userID = UUID(uuidString: "00000000-0000-0000-0000-0000000000a1")!

    private static func profile(
        termsAcceptedAt: String?,
        onboardingCompletedAt: String? = nil,
        suspendedAt: String? = nil,
        suspensionReason: String? = nil
    ) -> UserProfile {
        UserProfile(
            id: userID,
            name: "UI Test New User",
            email: "new-user@ui-testing.invalid",
            role: .user,
            createdAt: timestamp,
            termsAcceptedAt: termsAcceptedAt,
            suspendedAt: suspendedAt,
            suspensionReason: suspensionReason,
            onboardingCompletedAt: onboardingCompletedAt
        )
    }

    // MARK: - Starter fixtures

    private static let progressions = [
        progression(id: "stub-strength", name: "Starter Strength", goal: "Get stronger on the big lifts",
                    workouts: ["Starter Strength A", "Starter Strength B"]),
        progression(id: "stub-muscle", name: "Muscle Builder", goal: "Build muscle",
                    workouts: ["Muscle Builder A"]),
    ]

    private static func progression(id: String, name: String, goal: String, workouts: [String]) -> Progression {
        let week = workouts.map { #"{"workoutRootId":"\#($0)","version":1,"name":"\#($0)"}"# }
        return Progression(
            id: id, rootId: id, version: 1, name: name, description: nil, goal: goal,
            category: "full body", difficulty: "beginner", totalWeeks: 4, workoutsPerWeek: workouts.count,
            source: "marketplace", structure: #"{"week1":[\#(week.joined(separator: ","))]}"#, icon: nil,
            isMarketplace: true, createdAt: timestamp, updatedAt: timestamp
        )
    }

    // Fixed literals; a decode failure here is a broken fixture, not a test result.
    private static let sprintSession: Workout = try! JSONDecoder().decode(Workout.self, from: Data("""
        {"id":"stub-sprint","name":"Sprint Session","workout_type":"professional",
         "default_session_mode":"youLead","default_rest_duration":90,"setup_duration":0,
         "edit_permission":"full","exercise_count":4,"root_id":"stub-sprint","version":1,
         "created_at":"\(timestamp)","updated_at":"\(timestamp)"}
        """.utf8))

    private static func enrollment(progressionId: String, startDate: String) -> ProgressionEnrollment {
        try! JSONDecoder().decode(ProgressionEnrollment.self, from: Data("""
            {"id":"stub-enrollment","progression_id":"\(progressionId)","start_date":"\(startDate)",
             "status":"active","last_scheduled_week":0,"created_at":"\(timestamp)","updated_at":"\(timestamp)"}
            """.utf8))
    }

    private static func queuedWorkout(workoutID: String, name: String) -> QueuedWorkout {
        try! JSONDecoder().decode(QueuedWorkout.self, from: Data("""
            {"id":"stub-queued-\(workoutID)","user_id":"\(userID.uuidString)","workout_id":"\(workoutID)",
             "workout_name":"\(name)","repeat_weekly":false,"week_start":"\(ScheduleWeek.dayKey(Date()))"}
            """.utf8))
    }
}
