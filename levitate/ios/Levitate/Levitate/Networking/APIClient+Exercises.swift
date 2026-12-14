import AuthKit
import Foundation

extension APIClient {
    func fetchExercises() async throws -> [Exercise] {
        try await get("/exercises")
    }

    func fetchMyExercises() async throws -> [Exercise] {
        try await get("/my-exercises")
    }

    /// Exercise families the user can see, each with its visible equipment
    /// versions (ADR 040); only `movementId`'s when given.
    func fetchExerciseFamilies(movementId: String? = nil) async throws -> [ExerciseFamily] {
        try await get(movementId.map { "/exercise-families?movement_id=\($0)" } ?? "/exercise-families")
    }

    /// Adds an equipment version of `exerciseId` to its family (ADR 040):
    /// private to the user, or approved catalog for an admin. Throws
    /// `APIError.conflict` when the family already has that equipment.
    func createExerciseVariant(exerciseId: String, resistanceType: String, weightType: String?,
                               bandTypeId: String?, machineTypeId: String?, equipmentId: String?) async throws -> Exercise {
        struct Body: Encodable {
            let resistance_type: String
            let weight_type: String?
            let band_type_id: String?
            let machine_type_id: String?
            let equipment_id: String?
        }
        return try await post("/exercises/\(exerciseId)/variants", body: Body(
            resistance_type: resistanceType, weight_type: weightType,
            band_type_id: bandTypeId, machine_type_id: machineTypeId, equipment_id: equipmentId))
    }

    func createExercise(
        name: String,
        movementId: String?,
        movementName: String,
        exerciseType: String,
        suggestedSets: Int?,
        suggestedReps: Int?,
        resistanceType: String?,
        weightType: String?,
        bandTypeId: String?,
        machineTypeId: String? = nil,
        equipmentId: String? = nil,
        laterality: Laterality = .bilateral,
        suggestedDuration: Int?,
        suggestedDistance: Double?,
        distanceUnit: String?,
        notes: String?
    ) async throws -> Exercise {
        struct Body: Encodable {
            let name: String
            let movement_id: String?
            let movement_name: String
            let exercise_type: String
            let suggested_sets: Int?
            let suggested_reps: Int?
            let resistance_type: String?
            let weight_type: String?
            let band_type_id: String?
            let machine_type_id: String?
            let equipment_id: String?
            let laterality: Laterality
            let is_bilateral: Bool
            let suggested_duration: Int?
            let suggested_distance: Double?
            let distance_unit: String?
            let notes: String?
        }
        return try await post("/my-exercises", body: Body(
            name: name,
            movement_id: movementId,
            movement_name: movementName,
            exercise_type: exerciseType,
            suggested_sets: suggestedSets,
            suggested_reps: suggestedReps,
            resistance_type: resistanceType,
            weight_type: weightType,
            band_type_id: bandTypeId,
            machine_type_id: machineTypeId,
            equipment_id: equipmentId,
            laterality: laterality,
            is_bilateral: laterality.isBilateral,
            suggested_duration: suggestedDuration,
            suggested_distance: suggestedDistance,
            distance_unit: distanceUnit,
            notes: notes
        ))
    }

    func updateMyExercise(
        id: String,
        name: String,
        movementId: String?,
        movementName: String,
        exerciseType: String,
        suggestedSets: Int?,
        suggestedReps: Int?,
        resistanceType: String?,
        weightType: String?,
        bandTypeId: String?,
        machineTypeId: String? = nil,
        equipmentId: String? = nil,
        laterality: Laterality = .bilateral,
        suggestedDuration: Int?,
        suggestedDistance: Double?,
        distanceUnit: String?,
        notes: String?
    ) async throws -> Exercise {
        struct Body: Encodable {
            let name: String
            let movement_id: String?
            let movement_name: String
            let exercise_type: String
            let suggested_sets: Int?
            let suggested_reps: Int?
            let resistance_type: String?
            let weight_type: String?
            let band_type_id: String?
            let machine_type_id: String?
            let equipment_id: String?
            let laterality: Laterality
            let is_bilateral: Bool
            let suggested_duration: Int?
            let suggested_distance: Double?
            let distance_unit: String?
            let notes: String?
        }
        return try await put("/my-exercises/\(id)", body: Body(
            name: name,
            movement_id: movementId,
            movement_name: movementName,
            exercise_type: exerciseType,
            suggested_sets: suggestedSets,
            suggested_reps: suggestedReps,
            resistance_type: resistanceType,
            weight_type: weightType,
            band_type_id: bandTypeId,
            machine_type_id: machineTypeId,
            equipment_id: equipmentId,
            laterality: laterality,
            is_bilateral: laterality.isBilateral,
            suggested_duration: suggestedDuration,
            suggested_distance: suggestedDistance,
            distance_unit: distanceUnit,
            notes: notes
        ))
    }

    func submitExercise(id: String) async throws -> Exercise {
        struct Empty: Encodable {}
        return try await put("/my-exercises/\(id)/submit", body: Empty())
    }

    func deleteMyExercise(id: String) async throws {
        try await delete("/my-exercises/\(id)")
    }

    /// Clones any exercise (catalog or personal) into the user's My Exercises.
    func cloneExercise(id: String, fromCatalog: Bool = false) async throws -> Exercise {
        struct Empty: Encodable {}
        let path = fromCatalog ? "/exercises/\(id)/clone" : "/my-exercises/\(id)/clone"
        return try await post(path, body: Empty())
    }

    // MARK: - Admin

    func adminCreateExercise(
        name: String,
        movementId: String?,
        movementName: String,
        exerciseType: String,
        suggestedSets: Int?,
        suggestedReps: Int?,
        resistanceType: String?,
        weightType: String?,
        bandTypeId: String?,
        machineTypeId: String? = nil,
        equipmentId: String? = nil,
        laterality: Laterality = .bilateral,
        suggestedDuration: Int?,
        suggestedDistance: Double?,
        distanceUnit: String?,
        notes: String?
    ) async throws -> Exercise {
        struct Body: Encodable {
            let name: String
            let movement_id: String?
            let movement_name: String
            let exercise_type: String
            let suggested_sets: Int?
            let suggested_reps: Int?
            let resistance_type: String?
            let weight_type: String?
            let band_type_id: String?
            let machine_type_id: String?
            let equipment_id: String?
            let laterality: Laterality
            let is_bilateral: Bool
            let suggested_duration: Int?
            let suggested_distance: Double?
            let distance_unit: String?
            let notes: String?
        }
        return try await post("/admin/exercises", body: Body(
            name: name,
            movement_id: movementId,
            movement_name: movementName,
            exercise_type: exerciseType,
            suggested_sets: suggestedSets,
            suggested_reps: suggestedReps,
            resistance_type: resistanceType,
            weight_type: weightType,
            band_type_id: bandTypeId,
            machine_type_id: machineTypeId,
            equipment_id: equipmentId,
            laterality: laterality,
            is_bilateral: laterality.isBilateral,
            suggested_duration: suggestedDuration,
            suggested_distance: suggestedDistance,
            distance_unit: distanceUnit,
            notes: notes
        ))
    }

    func adminUpdateExercise(
        id: String,
        name: String,
        movementId: String?,
        movementName: String,
        exerciseType: String,
        suggestedSets: Int?,
        suggestedReps: Int?,
        resistanceType: String?,
        weightType: String?,
        bandTypeId: String?,
        machineTypeId: String? = nil,
        equipmentId: String? = nil,
        laterality: Laterality = .bilateral,
        suggestedDuration: Int?,
        suggestedDistance: Double?,
        distanceUnit: String?,
        notes: String?
    ) async throws -> Exercise {
        struct Body: Encodable {
            let name: String
            let movement_id: String?
            let movement_name: String
            let exercise_type: String
            let suggested_sets: Int?
            let suggested_reps: Int?
            let resistance_type: String?
            let weight_type: String?
            let band_type_id: String?
            let machine_type_id: String?
            let equipment_id: String?
            let laterality: Laterality
            let is_bilateral: Bool
            let suggested_duration: Int?
            let suggested_distance: Double?
            let distance_unit: String?
            let notes: String?
        }
        return try await put("/admin/exercises/\(id)", body: Body(
            name: name,
            movement_id: movementId,
            movement_name: movementName,
            exercise_type: exerciseType,
            suggested_sets: suggestedSets,
            suggested_reps: suggestedReps,
            resistance_type: resistanceType,
            weight_type: weightType,
            band_type_id: bandTypeId,
            machine_type_id: machineTypeId,
            equipment_id: equipmentId,
            laterality: laterality,
            is_bilateral: laterality.isBilateral,
            suggested_duration: suggestedDuration,
            suggested_distance: suggestedDistance,
            distance_unit: distanceUnit,
            notes: notes
        ))
    }

    func adminDeleteExercise(id: String) async throws {
        try await delete("/admin/exercises/\(id)")
    }
}
