import Foundation

/// The rest a You-lead session starts after a logged set, and which rest pane
/// it runs in (`restID`). A standalone exercise rests on its own duration; a
/// superset member rests between exercises, or after the round from its last
/// member; a Choose one member rests like a standalone exercise. The group's
/// after-round rest never applied to it: a Choose one group is a single
/// exercise picked from a list, forced to one round, so that rest was 0 and
/// logging a set in it started no timer — App-leads mode already rested it on
/// its own duration.
enum SessionRest {
    struct Rest: Equatable {
        let duration: Int
        let restID: String
    }

    /// `side` is the side just logged in a group running a side at a time
    /// (#3288), where a pass, not a member, ends the round.
    static func afterSet(for exercise: WorkoutExercise, superset: Superset?, members: [WorkoutExercise],
                         defaultRestDuration: Int, side: GroupSideOrder.Side = .both) -> Rest {
        if let superset, superset.groupKind != .choice {
            let ordered = members.sorted { $0.sortOrder < $1.sortOrder }
            if GroupSideOrder.runsPerSide(superset, members: ordered),
               let index = ordered.firstIndex(where: { $0.id == exercise.id }) {
                switch GroupSideOrder.restInRound(afterMember: index, side: side, group: superset, members: ordered) {
                case .betweenExercises:
                    return Rest(duration: superset.restBetweenExercisesSec, restID: exercise.id)
                case .afterRound, .none:
                    return Rest(duration: superset.restAfterRoundSec, restID: "afterround-\(superset.id)")
                }
            }
            if ordered.last?.id == exercise.id {
                return Rest(duration: superset.restAfterRoundSec, restID: "afterround-\(superset.id)")
            }
            return Rest(duration: superset.restBetweenExercisesSec, restID: exercise.id)
        }
        return Rest(duration: exercise.restDuration ?? defaultRestDuration, restID: exercise.id)
    }

    /// The rest panes an in-workout edit of the group rest `restID` changes.
    /// A superset has one rest between exercises, shown after each member but
    /// the last, so editing one of them sets them all; its between-rounds
    /// rest ("afterround-<superset id>") is one pane.
    static func groupRestIDs(editing restID: String, exercises: [WorkoutExercise]) -> [String] {
        guard let supersetID = exercises.first(where: { $0.id == restID })?.supersetId else { return [restID] }
        return exercises.filter { $0.supersetId == supersetID }.map(\.id)
    }

    /// Whether the exercise rests on its own `restDuration` — so its rest pane
    /// offers to edit it — rather than on its group's.
    static func restsOnOwnDuration(_ exercise: WorkoutExercise, in supersets: [Superset]) -> Bool {
        guard let id = exercise.supersetId else { return true }
        return supersets.first { $0.id == id }?.groupKind == .choice
    }
}
