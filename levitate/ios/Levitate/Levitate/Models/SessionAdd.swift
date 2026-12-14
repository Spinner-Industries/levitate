import Foundation

// Adding mid-session (#2205): the same add flow as editing a workout (ADR
// 042), but what it adds joins the running session only. The row is built
// here rather than by the server, so a slot carries the options the server
// would resolve for it, and nothing is saved unless the trainee keeps it when
// the workout finishes.

struct SessionAdd {
    let workoutId: String
    let sectionId: String?
    let sortOrder: Int

    /// An exact exercise, as a plain row of the session's main section.
    func exercise(_ exercise: Exercise, id: String = UUID().uuidString) -> WorkoutExercise {
        WorkoutExercise(
            id: id,
            workoutId: workoutId,
            movementId: exercise.movementId,
            movementName: exercise.movementName,
            exerciseName: exercise.name,
            exerciseType: exercise.exerciseType,
            section: "main",
            sectionId: sectionId,
            sortOrder: sortOrder,
            suggestedSets: exercise.suggestedSets,
            suggestedReps: exercise.suggestedReps,
            resistanceType: exercise.resistanceType,
            weightType: exercise.weightType,
            laterality: exercise.laterality,
            suggestedDuration: exercise.suggestedDuration,
            suggestedDistance: exercise.suggestedDistance,
            distanceUnit: exercise.distanceUnit,
            restDuration: nil,
            interSideRestSec: nil,
            notes: exercise.notes,
            supersetId: nil,
            movementNotes: nil,
            videoURL: nil,
            hasPhoto: false,
            movementInstructions: nil,
            exerciseCatalogId: exercise.id,
            sets: nil,
            alternatives: nil,
            interval: nil,
            cardio: nil,
            pose: exercise.pose
        )
    }

    /// A slot at `target`'s level, offering what the server would: a
    /// movement's or family's exercises, or a body area's set exercises. It
    /// takes the slot editor's default of three sets and no loads.
    func slot(_ target: MovementSlotTarget, catalog: [Exercise], mine: [Exercise],
              movements: [Movement], muscles: [Muscle], id: String = UUID().uuidString) -> WorkoutExercise {
        let kind: String
        var movementId: String?
        let movementName: String
        let exerciseName: String
        var familyId: String?
        var muscleGroups: [String]?
        var pose: Pose?
        switch target {
        case .movement(let id, let name):
            kind = "movement"
            movementId = id
            movementName = name
            exerciseName = name
            pose = movements.first { $0.id == id }?.pose
        case .family(let id, let name, let familyMovementId, let familyMovementName):
            kind = "family"
            familyId = id
            movementId = familyMovementId
            movementName = familyMovementName
            exerciseName = name
            // Every version carries the family's resolved figure.
            pose = (mine + catalog).first { $0.familyId == id && $0.pose != nil }?.pose
        case .bodyArea(let groups):
            kind = "body_area"
            muscleGroups = groups
            movementName = MovementSlotCopy.bodyAreaName(groups)
            exerciseName = movementName
        }
        return WorkoutExercise(
            id: id, workoutId: workoutId, movementId: movementId, movementName: movementName,
            exerciseName: exerciseName, exerciseType: "set", section: "main", sectionId: sectionId,
            sortOrder: sortOrder, suggestedSets: 3, suggestedReps: nil, resistanceType: nil, weightType: nil,
            laterality: .bilateral, suggestedDuration: nil, suggestedDistance: nil, distanceUnit: nil,
            restDuration: nil, interSideRestSec: nil, notes: nil, supersetId: nil, movementNotes: nil,
            videoURL: nil, hasPhoto: false, movementInstructions: nil, exerciseCatalogId: nil, sets: nil,
            alternatives: nil, interval: nil, cardio: nil, slotKind: kind, familyId: familyId,
            muscleGroups: muscleGroups,
            options: Self.options(for: target, catalog: catalog, mine: mine, movements: movements, muscles: muscles),
            pose: pose
        )
    }

    /// A slot's options, by name as the server orders them. A movement or
    /// body-area slot's name their movement and family, for the Change
    /// drill-down; a family slot's name the family, which its kept slot is
    /// saved under.
    static func options(for target: MovementSlotTarget, catalog: [Exercise], mine: [Exercise],
                        movements: [Movement], muscles: [Muscle]) -> [MovementSlotOption] {
        let offered: (Exercise) -> Bool
        var namesMovement = true
        switch target {
        case .movement(let id, _):
            offered = { $0.movementId == id }
        case .family(let id, _, _, _):
            offered = { $0.familyId == id }
            namesMovement = false
        case .bodyArea(let groups):
            let movementIds = Set(SlotDrillDown.movements(movements, muscles: muscles, groups: Set(groups)).map(\.id))
            offered = { $0.exerciseType == "set" && $0.movementId.map(movementIds.contains) == true }
        }
        var seen = Set<String>()
        return (mine + catalog)
            .filter { offered($0) && seen.insert($0.id).inserted }
            .sorted {
                let order = $0.name.localizedCaseInsensitiveCompare($1.name)
                return order == .orderedSame ? $0.id < $1.id : order == .orderedAscending
            }
            .map { exercise in
                var option = MovementSlotOption(exercise: exercise)
                if namesMovement {
                    option.movementId = exercise.movementId
                    option.movementName = exercise.movementName
                    option.movementPose = movements.first { $0.id == exercise.movementId }?.pose
                }
                option.familyId = exercise.familyId
                option.familyName = exercise.familyName
                return option
            }
    }

    /// The body that keeps a session slot in the workout at finish: the slot
    /// itself, not whichever exercise was picked for it.
    static func keepBody(for slot: WorkoutExercise) -> MovementSlotBody {
        let draft = MovementSlotDraft(exercise: slot)
        if let groups = slot.muscleGroups, slot.isBodyAreaSlot {
            return MovementSlotBody(bodyArea: groups, section: slot.section, sectionId: nil, supersetId: nil,
                                    isOptional: false, restDuration: slot.restDuration, notes: slot.notes,
                                    videoURL: nil, draft: draft)
        }
        // A picked slot runs under the option's name; a family's is on its options.
        let familyName = slot.isFamilySlot ? (slot.options?.first?.familyName ?? slot.exerciseName) : nil
        return MovementSlotBody(movementId: slot.movementId, movementName: slot.movementName,
                                familyId: slot.isFamilySlot ? slot.familyId : nil, familyName: familyName,
                                section: slot.section, sectionId: nil, supersetId: nil, isOptional: false,
                                restDuration: slot.restDuration, notes: slot.notes, videoURL: nil, draft: draft)
    }
}

/// Regrouping mid-session: like adding, it changes the running session only.
enum SessionGrouping {
    /// `exercises` with `exerciseID` moved into the group `supersetID`, after
    /// its last member. Exercises later in the section shift down one, so
    /// nothing shares its place. Unchanged when the exercise or the group's
    /// members can't be found.
    static func joining(_ exerciseID: String, to supersetID: String, in exercises: [WorkoutExercise]) -> [WorkoutExercise] {
        guard let index = exercises.firstIndex(where: { $0.id == exerciseID }),
              let last = exercises.filter({ $0.supersetId == supersetID }).map(\.sortOrder).max() else { return exercises }
        var result = exercises
        for i in result.indices where i != index && result[i].sortOrder > last {
            result[i].sortOrder += 1
        }
        result[index].supersetId = supersetID
        result[index].sortOrder = last + 1
        return result
    }

    /// `exercises` with `exerciseID` taken out of its group (#3282): a
    /// standalone exercise again, placed straight after the group's last
    /// remaining member, so it runs its own sets after the group's rounds.
    /// A group left with one member keeps running as a group of one.
    /// Unchanged when the exercise can't be found or is in no group.
    static func removing(_ exerciseID: String, in exercises: [WorkoutExercise]) -> [WorkoutExercise] {
        guard let index = exercises.firstIndex(where: { $0.id == exerciseID }),
              let supersetID = exercises[index].supersetId else { return exercises }
        var result = exercises
        result[index].supersetId = nil
        guard let last = exercises.filter({ $0.supersetId == supersetID && $0.id != exerciseID })
            .map(\.sortOrder).max() else { return result }
        for i in result.indices where i != index && result[i].sortOrder > last {
            result[i].sortOrder += 1
        }
        result[index].sortOrder = last + 1
        return result
    }
}
