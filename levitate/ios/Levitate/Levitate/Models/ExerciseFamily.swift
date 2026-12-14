import Foundation

// Exercise families (ADR 040): an exercise ("Deadlift") and its equipment
// versions (barbell, dumbbell, …), as GET /exercise-families returns them.

struct ExerciseFamily: Codable, Hashable, Identifiable {
    let id: String
    let name: String
    let movementId: String?
    /// Nil for a family with no movement (ADR 042).
    let movementName: String?
    let versions: [ExerciseFamilyVersion]
    /// The resolved figure (ADR 055): the family's pose, else its movement's.
    var pose: Pose? = nil
    /// Other names for the exercise (ADR 068); none from older servers.
    var aliases: [String] = []

    enum CodingKeys: String, CodingKey {
        case id, name, versions, pose, aliases
        case movementId = "movement_id"
        case movementName = "movement_name"
    }
}

extension ExerciseFamily {
    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        id = try c.decode(String.self, forKey: .id)
        name = try c.decode(String.self, forKey: .name)
        movementId = try c.decodeIfPresent(String.self, forKey: .movementId)
        movementName = try c.decodeIfPresent(String.self, forKey: .movementName)
        versions = try c.decode([ExerciseFamilyVersion].self, forKey: .versions)
        // Lenient: a pose this build can't draw is no pose.
        pose = try? c.decodeIfPresent(Pose.self, forKey: .pose)
        aliases = try c.decodeIfPresent([String].self, forKey: .aliases) ?? []
    }
}

/// One equipment version of a family the requesting user can see.
struct ExerciseFamilyVersion: Codable, Hashable, Identifiable {
    let exerciseId: String
    let equipmentType: String
    let isCustom: Bool

    var id: String { exerciseId }

    enum CodingKeys: String, CodingKey {
        case exerciseId    = "exercise_id"
        case equipmentType = "equipment_type"
        case isCustom      = "is_custom"
    }
}

enum FamilySlotAuthoring {
    /// Whether adding `exercise` offers "Choose equipment during the workout":
    /// only when its family has more than one version the author can see.
    static func offersEquipmentChoice(for exercise: Exercise, families: [ExerciseFamily]) -> Bool {
        guard exercise.exerciseType == "set", let familyId = exercise.familyId,
              let family = families.first(where: { $0.id == familyId }) else { return false }
        return family.versions.count > 1
    }

    /// The body that adds `exercise` as a family slot: its family, with
    /// `setCount` working sets of `reps` and no loads yet; the author sets
    /// loads per equipment in the slot editor.
    static func body(for exercise: Exercise, section: String, sectionId: String?, supersetId: String?,
                     setCount: Int, reps: Int?, restDuration: Int?, notes: String?, videoURL: String?) -> MovementSlotBody {
        MovementSlotBody(movementId: exercise.movementId, movementName: exercise.movementName,
                         familyId: exercise.familyId, familyName: exercise.familyName ?? exercise.name,
                         section: section, sectionId: sectionId, supersetId: supersetId, isOptional: false,
                         restDuration: restDuration, notes: notes, videoURL: videoURL,
                         draft: MovementSlotDraft(setCount: setCount, reps: reps))
    }
}

/// What "Add equipment version" ended with: a new version, or the equipment
/// the family already has (a 409), for the caller to select.
enum EquipmentVersionOutcome {
    case created(Exercise)
    case exists(resistanceType: String, weightType: String?)

    /// What the exercise detail screens say afterwards.
    var message: String {
        switch self {
        case .created(let exercise):
            return exercise.isCustom ? "\"\(exercise.displayName)\" was added to My Exercises."
                : "\"\(exercise.displayName)\" was added to the catalog."
        case .exists:
            return FamilySlotCopy.existingVersion
        }
    }

    /// The equipment sent: a weight type only for free weights.
    static func weightType(resistanceType: String, weightType: String) -> String? {
        resistanceType == "weight" ? weightType : nil
    }
}
