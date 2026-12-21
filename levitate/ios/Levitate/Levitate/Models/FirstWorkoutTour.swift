import Foundation

/// The first workout tour: from the end of onboarding in this app to the
/// first finished session. Kept on this device per user, the way
/// `OnboardingCompletion` keeps pending answers, so an account that finished
/// onboarding before the tour, or on another device, never sees it.
enum FirstWorkoutTour {
    /// The session's callouts, each shown once.
    enum Callout: String, Codable, CaseIterable {
        case logSet, rest, finish
    }

    struct State: Codable, Equatable {
        var ended = false
        var seenCallouts: Set<Callout> = []
    }

    static func key(for userID: UUID) -> String {
        "firstWorkoutTour_v1_\(userID.uuidString)"
    }

    static func state(from data: Data?) -> State? {
        data.flatMap { try? JSONDecoder().decode(State.self, from: $0) }
    }

    static func state(for userID: UUID, in defaults: UserDefaults = .standard) -> State? {
        state(from: defaults.data(forKey: key(for: userID)))
    }

    private static func save(_ state: State, for userID: UUID, in defaults: UserDefaults) {
        defaults.set(try? JSONEncoder().encode(state), forKey: key(for: userID))
    }

    static func isActive(_ state: State?) -> Bool {
        state?.ended == false
    }

    static func isActive(for userID: UUID, in defaults: UserDefaults = .standard) -> Bool {
        isActive(state(for: userID, in: defaults))
    }

    /// Begins the tour as onboarding ends here. A tour that has ended stays ended.
    static func begin(for userID: UUID, in defaults: UserDefaults = .standard) {
        guard state(for: userID, in: defaults) == nil else { return }
        save(State(), for: userID, in: defaults)
    }

    /// Ends the tour for good: Not now, or a finished session.
    static func end(for userID: UUID, in defaults: UserDefaults = .standard) {
        guard var state = state(for: userID, in: defaults), !state.ended else { return }
        state.ended = true
        save(state, for: userID, in: defaults)
    }

    /// A session was saved: ends the tour, and answers whether it was the
    /// tour's, so the completion screen adds the closing line.
    static func finishSession(for userID: UUID, in defaults: UserDefaults = .standard) -> Bool {
        guard isActive(for: userID, in: defaults) else { return false }
        end(for: userID, in: defaults)
        return true
    }

    static func calloutsToShow(for userID: UUID, in defaults: UserDefaults = .standard) -> Set<Callout> {
        guard let state = state(for: userID, in: defaults), !state.ended else { return [] }
        return Set(Callout.allCases).subtracting(state.seenCallouts)
    }

    static func markSeen(_ callout: Callout, for userID: UUID, in defaults: UserDefaults = .standard) {
        guard var state = state(for: userID, in: defaults), !state.ended else { return }
        state.seenCallouts.insert(callout)
        save(state, for: userID, in: defaults)
    }

    /// Callouts show in an App Leads session run whole, alone and from its
    /// start, of a saved workout: never together, free form or resumed.
    static func sessionShowsCallouts(isEmbedded: Bool, isTogether: Bool, isResumed: Bool, isFreeForm: Bool) -> Bool {
        !isEmbedded && !isTogether && !isResumed && !isFreeForm
    }

    /// UI test launches leave the tour out, so their screens are as before,
    /// except under the onboarding stub, which is how its tests reach it.
    static func runs(arguments: [String] = ProcessInfo.processInfo.arguments) -> Bool {
        !arguments.contains { $0.hasPrefix("--ui-testing") } || arguments.contains(OnboardingUITestStub.launchArgument)
    }

    // MARK: - The card's workout

    struct FirstWorkout: Equatable {
        enum Source: Equatable {
            case scheduled(ScheduledWorkout)
            case queued(QueuedWorkout)
        }

        let source: Source
        /// The later day it is planned for, e.g. "Thu, Dec 3"; nil when it
        /// can be started today.
        let laterDay: String?

        var name: String {
            switch source {
            case .scheduled(let workout): return workout.workoutName
            case .queued(let item): return item.workoutName
            }
        }

        var id: String {
            switch source {
            case .scheduled(let workout): return workout.id
            case .queued(let item): return item.id
            }
        }
    }

    /// Today's workout, else the next one planned: what can be started today
    /// (pinned to today, then the unpinned queue) before a later day.
    static func firstWorkout(in plan: WeekPlan, now: Date = Date()) -> FirstWorkout? {
        if let today = ScheduleWeek.today(plan.scheduled, now: now).first {
            return FirstWorkout(source: .scheduled(today), laterDay: nil)
        }
        if let pinned = ScheduleWeek.pinnedToday(plan.queued, now: now).first {
            return FirstWorkout(source: .queued(pinned), laterDay: nil)
        }
        if let queued = plan.queued.first(where: { !$0.isPinned && !$0.isComplete }) {
            return FirstWorkout(source: .queued(queued), laterDay: nil)
        }
        if let later = ScheduleWeek.upcoming(plan.scheduled, now: now).first {
            return FirstWorkout(source: .scheduled(later), laterDay: ScheduleWeek.dayLabel(later, now: now))
        }
        if let day = ScheduleWeek.pinnedDays(plan.queued, includesToday: false, now: now).first, let item = day.items.first {
            return FirstWorkout(source: .queued(item), laterDay: ScheduleWeek.dayLabel(day, now: now))
        }
        return nil
    }
}
