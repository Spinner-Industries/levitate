import Foundation

struct Injury: Identifiable, Codable {
    let id: String
    let name: String
    let bodyPart: String
    let injuryType: String
    let notes: String
    let createdAt: String

    enum CodingKeys: String, CodingKey {
        case id, name, notes
        case bodyPart   = "body_part"
        case injuryType = "injury_type"
        case createdAt  = "created_at"
    }
}

struct ExercisePainLog: Identifiable, Codable {
    let id: String
    let injuryId: String
    let exerciseId: String
    let workoutLogId: String?
    let painLevel: Int
    let notes: String
    let loggedAt: String

    enum CodingKeys: String, CodingKey {
        case id, notes
        case injuryId     = "injury_id"
        case exerciseId   = "exercise_id"
        case workoutLogId = "workout_log_id"
        case painLevel    = "pain_level"
        case loggedAt     = "logged_at"
    }
}

struct ExercisePainLogWithExercise: Identifiable, Codable {
    let id: String
    let injuryId: String
    let exerciseId: String
    let workoutLogId: String?
    let painLevel: Int
    let notes: String
    let loggedAt: String
    let exerciseName: String

    enum CodingKeys: String, CodingKey {
        case id, notes
        case injuryId      = "injury_id"
        case exerciseId    = "exercise_id"
        case workoutLogId  = "workout_log_id"
        case painLevel     = "pain_level"
        case loggedAt      = "logged_at"
        case exerciseName  = "exercise_name"
    }
}

struct ExercisePainLogWithInjury: Identifiable, Codable {
    let id: String
    let injuryId: String
    let exerciseId: String
    let workoutLogId: String?
    let painLevel: Int
    let notes: String
    let loggedAt: String
    let injuryName: String

    enum CodingKeys: String, CodingKey {
        case id, notes
        case injuryId     = "injury_id"
        case exerciseId   = "exercise_id"
        case workoutLogId = "workout_log_id"
        case painLevel    = "pain_level"
        case loggedAt     = "logged_at"
        case injuryName   = "injury_name"
    }
}

/// Display labels for the API's injury reference keys ("upper_back",
/// "tendinopathy"…). The keys are what's stored; only the UI uses labels.
enum InjuryLabel {
    static func text(_ key: String) -> String {
        let words = key.split(separator: "_").map(String.init)
        guard let first = words.first else { return key }
        return ([first.prefix(1).uppercased() + first.dropFirst()] + words.dropFirst()).joined(separator: " ")
    }
}
