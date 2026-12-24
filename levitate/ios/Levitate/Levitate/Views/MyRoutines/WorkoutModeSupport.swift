import SwiftUI
import AuthKit
import UIKit

// MARK: - Data Structures

struct LoggedSet: Identifiable, Codable, Equatable {
    // var so a saved draft keeps each set's id.
    var id = UUID()
    var reps: Int?
    var weight: Double?
    var weightUnit: String
    var durationSeconds: Int?
    var distance: Double?
    var distanceUnit: String?
    var bandBrand: String
    var bandColor: String
    var rir: Int?
    var rirRight: Int? = nil
    var weightRight: Double?
    var repsRight: Int?
    var durationRight: Int?
    var distanceRight: Double?
    var target: PrescribedTarget? = nil
    /// Set at log time; only working sets carry a termination reason.
    var isWorking = false
    var terminationReason: SetTerminationReason? = nil
    /// Snapshotted at log time, like `target` (see WorkoutExercise.loggedSetType).
    var setType: String? = nil
    /// The exercise picked for a movement slot when the set was logged, and its
    /// name (or the alternative picked from the menu), so switching later
    /// doesn't relabel sets already done.
    var chosenExerciseID: String? = nil
    var chosenName: String? = nil

    var isUnilateral: Bool {
        weightRight.map { $0 != 0 } ?? false
            || (repsRight.map { $0 != 0 } ?? false)
            || (durationRight.map { $0 != 0 } ?? false)
            || (distanceRight.map { $0 != 0 } ?? false)
    }
}

extension Binding where Value == ExerciseInput {
    /// The L row's reps or weight on a unilateral exercise; a change carries to
    /// the R row (`SetQuickFill.settingLeft`).
    func leftRow(_ field: SetQuickFill.MirroredField) -> Binding<String> {
        Binding<String>(
            get: { wrappedValue[keyPath: field.left] },
            set: { wrappedValue = SetQuickFill.settingLeft($0, field, in: wrappedValue) }
        )
    }

    /// The R row's reps or weight on a unilateral exercise; a change stops it
    /// following the L row (`SetQuickFill.settingRight`).
    func rightRow(_ field: SetQuickFill.MirroredField) -> Binding<String> {
        Binding<String>(
            get: { wrappedValue[keyPath: field.right] },
            set: { wrappedValue = SetQuickFill.settingRight($0, field, in: wrappedValue) }
        )
    }
}

struct ExerciseInput: Equatable {
    var weightText: String = ""
    var repsText: String = ""
    var weightUnit: String = "lb"
    var durationText: String = ""
    var distanceText: String = ""
    var bandBrand: String = "Theraband"
    var bandColor: String = therabandBands.first?.name ?? ""
    var rir: Int? = nil
    var rirRight: Int? = nil
    var weightRightText: String = ""
    var repsRightText: String = ""
    var durationRightText: String = ""
    var distanceRightText: String = ""
    /// The R row fields the user entered themselves, which no longer follow L.
    var rightSetByHand: Set<SetQuickFill.MirroredField> = []

    init(weightText: String = "", repsText: String = "", weightUnit: String = "lb",
         durationText: String = "", distanceText: String = "",
         bandBrand: String = "Theraband", bandColor: String = therabandBands.first?.name ?? "",
         rir: Int? = nil) {
        self.weightText = weightText
        self.repsText = repsText
        self.weightUnit = weightUnit
        self.durationText = durationText
        self.distanceText = distanceText
        self.bandBrand = bandBrand
        self.bandColor = bandColor
        self.rir = rir
    }

    init(from set: SetLog) {
        weightText = set.weight.map { $0.truncatingRemainder(dividingBy: 1) == 0 ? String(Int($0)) : String($0) } ?? ""
        repsText = set.reps.map { String($0) } ?? ""
        weightUnit = set.weightUnit.isEmpty ? "lb" : set.weightUnit
        durationText = set.durationSeconds.map { String($0) } ?? ""
        distanceText = set.distance.map { $0.truncatingRemainder(dividingBy: 1) == 0 ? String(Int($0)) : String($0) } ?? ""
        bandBrand = set.bandBrand ?? "Theraband"
        bandColor = set.bandColor ?? (therabandBands.first?.name ?? "")
        // RIR is never pre-filled — it's only recorded when the user sets it deliberately.
        rir = nil
        weightRightText = set.weightRight.map { $0.truncatingRemainder(dividingBy: 1) == 0 ? String(Int($0)) : String($0) } ?? ""
        repsRightText = set.repsRight.map { String($0) } ?? ""
        durationRightText = set.durationRight.map { String($0) } ?? ""
        distanceRightText = set.distanceRight.map { $0.truncatingRemainder(dividingBy: 1) == 0 ? String(Int($0)) : String($0) } ?? ""
    }

    func normalized(for exerciseType: String, isBilateral: Bool, suggestedDuration: Int? = nil) -> ExerciseInput {
        var result = self
        switch exerciseType {
        case "set", "interval":
            result.durationText = ""
            result.distanceText = ""
            result.durationRightText = ""
            result.distanceRightText = ""
        case "timer", "cardio":
            result.weightText = ""
            result.repsText = ""
            result.distanceText = ""
            result.weightRightText = ""
            result.repsRightText = ""
            result.distanceRightText = ""
            if result.durationText.isEmpty, let suggestedDuration, suggestedDuration > 0 {
                result.durationText = String(suggestedDuration)
            }
            if !isBilateral, result.durationRightText.isEmpty,
               let suggestedDuration, suggestedDuration > 0 {
                result.durationRightText = String(suggestedDuration)
            }
        case "distance":
            result.weightText = ""
            result.repsText = ""
            result.durationText = ""
            result.weightRightText = ""
            result.repsRightText = ""
            result.durationRightText = ""
        default:
            result.weightText = ""
            result.repsText = ""
            result.durationText = ""
            result.distanceText = ""
            result.weightRightText = ""
            result.repsRightText = ""
            result.durationRightText = ""
            result.distanceRightText = ""
        }
        if isBilateral {
            result.rirRight = nil
            result.weightRightText = ""
            result.repsRightText = ""
            result.durationRightText = ""
            result.distanceRightText = ""
        }
        return result
    }

    /// A left- or right-only exercise is normalized like a bilateral one: one
    /// side, in the primary fields.
    func normalized(for exerciseType: String, laterality: Laterality, suggestedDuration: Int? = nil) -> ExerciseInput {
        normalized(for: exerciseType, isBilateral: !laterality.logsEachSide, suggestedDuration: suggestedDuration)
    }

    /// The set as logged: a left- or right-only exercise records its one side
    /// in the primary fields, with every right-side field nil.
    func loggedSet(
        for exerciseType: String,
        laterality: Laterality,
        weightUnit: String,
        distanceUnit: String?,
        suggestedReps: Int? = nil,
        suggestedDuration: Int? = nil,
        suggestedDistance: Double? = nil
    ) -> LoggedSet {
        loggedSet(for: exerciseType, isBilateral: !laterality.logsEachSide, weightUnit: weightUnit,
                  distanceUnit: distanceUnit, suggestedReps: suggestedReps,
                  suggestedDuration: suggestedDuration, suggestedDistance: suggestedDistance)
    }

    func loggedSet(
        for exerciseType: String,
        isBilateral: Bool,
        weightUnit: String,
        distanceUnit: String?,
        suggestedReps: Int? = nil,
        suggestedDuration: Int? = nil,
        suggestedDistance: Double? = nil
    ) -> LoggedSet {
        let input = normalized(for: exerciseType, isBilateral: isBilateral)
        let reps = input.repsText.isEmpty ? suggestedReps : Int(input.repsText)
        let duration = input.durationText.isEmpty ? suggestedDuration : Int(input.durationText)
        let distance = input.distanceText.isEmpty ? suggestedDistance : Double(input.distanceText)
        // Each side's empty field shows the same suggested placeholder, so it logs the same value.
        let repsRight = input.repsRightText.isEmpty ? suggestedReps : Int(input.repsRightText)
        let durationRight = input.durationRightText.isEmpty ? suggestedDuration : Int(input.durationRightText)
        let distanceRight = input.distanceRightText.isEmpty ? suggestedDistance : Double(input.distanceRightText)
        return LoggedSet(
            reps: ["set", "interval"].contains(exerciseType) ? reps : nil,
            weight: ["set", "interval"].contains(exerciseType) ? Double(input.weightText) : nil,
            weightUnit: weightUnit,
            durationSeconds: ["timer", "cardio"].contains(exerciseType) ? duration : nil,
            distance: exerciseType == "distance" ? distance : nil,
            distanceUnit: exerciseType == "distance" ? distanceUnit : nil,
            bandBrand: input.bandBrand,
            bandColor: input.bandColor,
            rir: input.rir,
            rirRight: isBilateral ? nil : input.rirRight,
            weightRight: isBilateral ? nil : (["set", "interval"].contains(exerciseType) ? Double(input.weightRightText) ?? 0 : 0),
            repsRight: isBilateral ? nil : (["set", "interval"].contains(exerciseType) ? repsRight ?? 0 : 0),
            durationRight: isBilateral ? nil : (["timer", "cardio"].contains(exerciseType) ? durationRight ?? 0 : 0),
            distanceRight: isBilateral ? nil : (exerciseType == "distance" ? distanceRight ?? 0 : 0)
        )
    }
}

struct WorkoutLogGroup {
    let workoutID: String?
    let scheduledWorkoutID: String?
    let sets: [SetLogInput]
    let exerciseNotes: [ExerciseNoteInput]

    /// Which saved log is this group's. Groups are rebuilt from the session on
    /// every Save, so their order can shift; the workout they log can't.
    var savedLogKey: String { workoutID ?? "" }
}

enum WorkoutLogGrouping {
    static func groups(
        primaryWorkoutID: String?,
        primaryScheduledWorkoutID: String?,
        scheduledWorkoutIDsByWorkoutID: [String: String],
        registeredSourceWorkoutIDs: [String] = [],
        exercises: [WorkoutExercise],
        setsByExerciseID: [String: [SetLogInput]],
        notesByExerciseID: [String: ExerciseNoteInput]
    ) -> [WorkoutLogGroup] {
        let normalizedPrimaryID = primaryWorkoutID.flatMap { $0.isEmpty ? nil : $0 }
        var sourceWorkoutIDs: [String?] = []

        for workoutID in registeredSourceWorkoutIDs where !workoutID.isEmpty {
            if !sourceWorkoutIDs.contains(where: { $0 == workoutID }) {
                sourceWorkoutIDs.append(workoutID)
            }
        }

        for exercise in exercises {
            let sourceID: String? = exercise.workoutId.isEmpty ? normalizedPrimaryID : exercise.workoutId
            if !sourceWorkoutIDs.contains(where: { $0 == sourceID }) {
                sourceWorkoutIDs.append(sourceID)
            }
        }
        if sourceWorkoutIDs.isEmpty {
            sourceWorkoutIDs = [normalizedPrimaryID]
        }

        return sourceWorkoutIDs.map { sourceID in
            let sourceExercises = exercises.filter { exercise in
                let exerciseSourceID: String? = exercise.workoutId.isEmpty ? normalizedPrimaryID : exercise.workoutId
                return exerciseSourceID == sourceID
            }
            let scheduledID = sourceID.flatMap { scheduledWorkoutIDsByWorkoutID[$0] }
                ?? (sourceID == normalizedPrimaryID ? primaryScheduledWorkoutID : nil)
            return WorkoutLogGroup(
                workoutID: sourceID,
                scheduledWorkoutID: scheduledID,
                sets: sourceExercises.flatMap { setsByExerciseID[$0.id] ?? [] },
                exerciseNotes: sourceExercises.compactMap { notesByExerciseID[$0.id] }
            )
        }
    }
}

/// At accessibility sizes a logged set's description gets its own line below
/// "Set n" and the row's buttons; squeezed between them it wraps a character
/// or two per line.
func workoutLoggedSetStacksDescription(at size: DynamicTypeSize) -> Bool {
    size.isAccessibilitySize
}

func selectedChoiceExerciseID(
    groupID: String,
    selectedExerciseIDs: [String: String],
    memberIDs: [String]
) -> String? {
    guard let firstMemberID = memberIDs.first else { return nil }
    guard let selectedExerciseID = selectedExerciseIDs[groupID],
          memberIDs.contains(selectedExerciseID) else {
        return firstMemberID
    }
    return selectedExerciseID
}

func showsExerciseOptionalControls(
    isOptional: Bool,
    groupKind: SupersetGroupKind?
) -> Bool {
    isOptional && groupKind != .choice
}

/// The `movement_name` a logged set or exercise note carries.
///
/// Rows for an exercise added mid-session have no `exercise_id` — the
/// `workout_exercises` row doesn't exist — so this name is the only identity
/// the server can key history on or title its History section by. It logs
/// under its title, as a picked slot does: "Plank", not its movement
/// "Anti-Extension", and a custom exercise, whose `movementName` is
/// blank, still shows up as history in the next free-form session.
///
/// A persisted exercise keeps sending `movementName` verbatim: the server
/// resolves its name from `workout_exercises`, so substituting a different one
/// would fork the history it already has.
func loggedMovementName(
    selected: String?,
    movementName: String,
    exerciseName: String,
    isPersisted: Bool
) -> String {
    if let selected { return selected }
    if !isPersisted, !exerciseName.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
        return exerciseName
    }
    return movementName
}

/// The name a set is stamped with when it is logged: the alternative picked
/// from the menu under the exercise's name, else the movement slot's pick.
/// Nil for the exercise as written, which `loggedMovementName` names.
func stampedChosenName(selectedAlternative: String?, slotLoggedName: String?) -> String? {
    selectedAlternative ?? slotLoggedName
}

/// The `exercise_name` a logged set carries: the exercise picked, for a set
/// whose `workout_exercises` row doesn't exist (added mid-session and not
/// kept), so History can title it "Bulgarian Split Squat" rather than its
/// movement, "Lunge". A persisted exercise's set carries the alternative or
/// pick it was logged as, so History titles it by that even if the workout
/// changes later; nil for the exercise as written, which the server names
/// itself, and when a choice already names an added exercise's set.
func loggedExerciseName(chosen: String?, exerciseName: String, isPersisted: Bool) -> String? {
    if isPersisted { return chosen }
    guard chosen == nil else { return nil }
    let name = exerciseName.trimmingCharacters(in: .whitespacesAndNewlines)
    return name.isEmpty ? nil : name
}

/// What a workout card offers to show how the lift is done (#154). An
/// unlinked alternative carries only a name and notes, so while one is picked
/// none of the original's instructions, movement notes, video or figure are
/// offered: the YouTube search looks up the alternative, and its notes are
/// shown. A linked one (#156) offers its own exercise's, and its notes.
struct ExerciseReference: Equatable {
    var videoURL: URL?
    var youtubeSearchURL: URL?
    var instructions: [String]
    var movementNotes: String?
    var pose: Pose?
    var alternativeNotes: String?

    init(exercise: WorkoutExercise, selectedAlternative: String?) {
        alternativeNotes = selectedAlternative.flatMap { name in exercise.alternatives?.first { $0.movementName == name } }?
            .notes
            .flatMap { $0.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty ? nil : $0 }
        let linked = exercise.linkedAlternative(named: selectedAlternative)
        guard let selectedAlternative, linked == nil else {
            let shown = linked.map(exercise.resolvingAlternative) ?? exercise
            videoURL = shown.videoURL.flatMap { $0.isEmpty ? nil : URL(string: $0) }
            youtubeSearchURL = shown.youtubeSearchURL
            instructions = shown.movementInstructions ?? []
            movementNotes = shown.movementNotes.flatMap { $0.isEmpty ? nil : $0 }
            pose = shown.pose
            return
        }
        var components = URLComponents(string: "https://www.youtube.com/results")
        components?.queryItems = [URLQueryItem(name: "search_query", value: selectedAlternative)]
        videoURL = nil
        youtubeSearchURL = components?.url
        instructions = []
        movementNotes = nil
        pose = nil
    }

    /// What the card's play button and menu open (#187): the curated video,
    /// else a YouTube search by name.
    struct WatchLink: Equatable {
        var title: String
        var systemImage: String
        var url: URL
        var isVideo: Bool
    }

    var watchLink: WatchLink? {
        if let videoURL {
            return WatchLink(title: "Watch Video", systemImage: "play.circle.fill", url: videoURL, isVideo: true)
        }
        return youtubeSearchURL.map {
            WatchLink(title: "Search on YouTube", systemImage: "play.rectangle", url: $0, isVideo: false)
        }
    }
}
