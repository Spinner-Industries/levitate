import Foundation

struct CatalogFlag: Decodable, Identifiable {
    let id: String
    let itemType: String
    let itemID: String
    let flaggedBy: String
    let reason: String
    let status: String
    let createdAt: String
    let updatedAt: String
    let itemName: String?

    enum CodingKeys: String, CodingKey {
        case id, reason, status
        case itemType  = "item_type"
        case itemID    = "item_id"
        case flaggedBy = "flagged_by"
        case createdAt = "created_at"
        case updatedAt = "updated_at"
        case itemName  = "item_name"
    }
}

/// What is wrong with a flagged catalog exercise. Raw values match the API's
/// catalog_flags category CHECK.
enum CatalogFlagCategory: String, CaseIterable, Identifiable {
    case wrongVideo = "wrong_video"
    case wrongMuscles = "wrong_muscles"
    case wrongName = "wrong_name"
    case wrongEquipment = "wrong_equipment"
    case duplicate
    case other

    var id: String { rawValue }

    var label: String {
        switch self {
        case .wrongVideo: return "Wrong video"
        case .wrongMuscles: return "Wrong muscles"
        case .wrongName: return "Wrong name"
        case .wrongEquipment: return "Wrong equipment"
        case .duplicate: return "Duplicate"
        case .other: return "Something else"
        }
    }
}

enum ExerciseFlagging {
    /// Only catalog exercises can be flagged; a user's own custom exercise has
    /// nothing for an admin to review.
    static func canFlag(_ exercise: Exercise) -> Bool { !exercise.isCustom }

    /// The catalog exercise a mid-workout flag lands on: the row's catalog id,
    /// which for a picked slot is the picked option's. Nil — no Flag action —
    /// for a slot with nothing picked, a picked custom option, or a row with no
    /// catalog exercise.
    static func exerciseId(toFlag row: WorkoutExercise) -> String? {
        if row.needsSlotPick { return nil }
        if row.isSlot, row.options?.first(where: { $0.exerciseId == row.chosenExerciseId })?.isCustom == true { return nil }
        return row.exerciseCatalogId
    }
}
