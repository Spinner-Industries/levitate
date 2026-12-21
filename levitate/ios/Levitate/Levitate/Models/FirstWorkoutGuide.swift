import Foundation

/// The first workout tour's guide through creating a workout: three steps,
/// ticked by the real saves on the real screens. It guides the first
/// workout created while the tour is active, and only that one. Kept beside
/// `FirstWorkoutTour`, per user on this device.
struct FirstWorkoutGuide: Codable, Equatable {
    enum Step: String, Codable, CaseIterable {
        case name, exercise, week

        var title: String {
            switch self {
            case .name: return "Name it"
            case .exercise: return "Add an exercise"
            case .week: return "Put it on this week"
            }
        }

        var help: String {
            switch self {
            case .name: return "Give your workout a name, then tap Save."
            case .exercise: return "Tap + to add an exercise, set its sets and reps, then tap Add."
            case .week: return "Tap ⋯, then Add to This Week or Schedule a day this week."
            }
        }
    }

    /// The guided workout's lineage; nil until Name it is done.
    var workoutRootID: String?
    var done: Set<Step> = []
    var closed = false

    var currentStep: Step? { Step.allCases.first { !done.contains($0) } }
    var isFinished: Bool { currentStep == nil }

    static func key(for userID: UUID) -> String {
        "firstWorkoutGuide_v1_\(userID.uuidString)"
    }

    static func guide(from data: Data?) -> FirstWorkoutGuide? {
        data.flatMap { try? JSONDecoder().decode(FirstWorkoutGuide.self, from: $0) }
    }

    static func guide(for userID: UUID, in defaults: UserDefaults = .standard) -> FirstWorkoutGuide? {
        guide(from: defaults.data(forKey: key(for: userID)))
    }

    private static func save(_ guide: FirstWorkoutGuide, for userID: UUID, in defaults: UserDefaults) {
        defaults.set(try? JSONEncoder().encode(guide), forKey: key(for: userID))
    }

    /// On the create screen (`rootID` nil) while no workout has been created
    /// under the tour; on the guided workout's screens until it is finished
    /// or closed.
    static func shows(forRootID rootID: String?, guide: FirstWorkoutGuide?, tour: FirstWorkoutTour.State?) -> Bool {
        guard FirstWorkoutTour.isActive(tour) else { return false }
        guard let rootID else { return guide == nil }
        guard let guide else { return false }
        return guide.workoutRootID == rootID && !guide.closed && !guide.isFinished
    }

    static func shows(forRootID rootID: String?, for userID: UUID, in defaults: UserDefaults = .standard) -> Bool {
        shows(forRootID: rootID, guide: guide(for: userID, in: defaults),
              tour: FirstWorkoutTour.state(for: userID, in: defaults))
    }

    /// Add Workout saved: the first workout of the tour becomes the guided one.
    static func workoutCreated(rootID: String, for userID: UUID, in defaults: UserDefaults = .standard) {
        guard FirstWorkoutTour.isActive(for: userID, in: defaults), guide(for: userID, in: defaults) == nil else { return }
        save(FirstWorkoutGuide(workoutRootID: rootID, done: [.name]), for: userID, in: defaults)
    }

    static func exerciseAdded(rootID: String, for userID: UUID, in defaults: UserDefaults = .standard) {
        complete(.exercise, rootID: rootID, for: userID, in: defaults)
    }

    /// Answers whether this finished the open guide, which sends the user
    /// back to Home and its tour card.
    @discardableResult
    static func putOnThisWeek(rootID: String, for userID: UUID, in defaults: UserDefaults = .standard) -> Bool {
        let wasShowing = shows(forRootID: rootID, for: userID, in: defaults)
        complete(.week, rootID: rootID, for: userID, in: defaults)
        return wasShowing && guide(for: userID, in: defaults)?.isFinished == true
    }

    /// Hides the guide only: the workout and the tour stay.
    static func close(for userID: UUID, in defaults: UserDefaults = .standard) {
        var closed = guide(for: userID, in: defaults) ?? FirstWorkoutGuide()
        closed.closed = true
        save(closed, for: userID, in: defaults)
    }

    /// A day scheduled from today to the end of this week, which Home shows.
    static func isThisWeek(_ scheduled: ScheduledWorkout, now: Date = Date()) -> Bool {
        ScheduleWeek.hasScheduledFromToday([scheduled], now: now)
    }

    private static func complete(_ step: Step, rootID: String, for userID: UUID, in defaults: UserDefaults) {
        guard FirstWorkoutTour.isActive(for: userID, in: defaults),
              var guide = guide(for: userID, in: defaults), guide.workoutRootID == rootID else { return }
        guide.done.insert(step)
        save(guide, for: userID, in: defaults)
    }
}
