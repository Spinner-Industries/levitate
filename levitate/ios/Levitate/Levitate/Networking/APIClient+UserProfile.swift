import AuthKit

extension APIClient {
    func fetchUserProfile() async throws -> UserProfile {
        try await get("/user-profile")
    }

    func updateProfile(name: String, email: String) async throws -> UserProfile {
        struct Body: Encodable { let name: String; let email: String }
        return try await put("/user-profile", body: Body(name: name, email: email))
    }

    /// Sets (or, with nil, clears) when the user started resistance training.
    func setTrainingStart(_ startedOn: String?) async throws -> UserProfile {
        struct Body: Encodable { let resistance_training_started_on: String? }
        return try await put("/user-profile/training-start", body: Body(resistance_training_started_on: startedOn))
    }

    /// Sets (or, with nil, clears) the training focus; `completed` stamps when onboarding finished.
    func setOnboarding(trainingFocus: TrainingFocus?, completed: Bool) async throws -> UserProfile {
        struct Body: Encodable { let training_focus: String?; let completed: Bool }
        return try await put("/user-profile/onboarding", body: Body(training_focus: trainingFocus?.rawValue, completed: completed))
    }

    func acceptTerms() async throws -> UserProfile {
        try await post("/user-profile/accept-terms")
    }
}
