import Foundation
import Combine

/// What onboarding saves to the profile once it ends, by finishing or by Skip.
struct OnboardingAnswers: Codable, Equatable {
    /// Whether the user got past the Experience step. Until then the training
    /// start on the profile is left alone.
    var experienceAnswered: Bool
    /// "yyyy-MM-dd", or nil for "new to lifting".
    var trainingStart: String?
    var focus: TrainingFocus?

    func needsTrainingStartUpdate(current: String?) -> Bool {
        experienceAnswered && trainingStart != current
    }
}

/// The steps of the first-run flow after Terms (ADR 057). Units are written
/// straight to @AppStorage by the view; the rest is collected here. The
/// starter step ends the flow by enrolling, adding a workout, or "I'll build
/// my own" (#2366).
@MainActor
final class OnboardingModel: ObservableObject {
    enum Step: Int, CaseIterable {
        case welcome, units, experience, focus, starter
    }

    @Published private(set) var step: Step = .welcome
    @Published var knowsTrainingStart: Bool
    @Published var trainingStart: Date
    @Published var focus: TrainingFocus?
    private let initialFocus: TrainingFocus?

    init(profile: UserProfile) {
        let start = profile.resistanceTrainingStartedOn.flatMap(TrainingStartDate.date(from:))
        knowsTrainingStart = start != nil
        trainingStart = start ?? Date()
        initialFocus = profile.trainingFocus.flatMap(TrainingFocus.init(rawValue:))
        focus = initialFocus
    }

    var isFirstStep: Bool { step == Step.allCases.first }
    var isLastStep: Bool { step == Step.allCases.last }

    func advance() {
        step = Step(rawValue: step.rawValue + 1) ?? step
    }

    func back() {
        step = Step(rawValue: step.rawValue - 1) ?? step
    }

    /// The answers to save. Skip (`finished: false`) keeps only the steps the
    /// user has already moved past.
    func answers(finished: Bool) -> OnboardingAnswers {
        let experienceAnswered = finished || step.rawValue > Step.experience.rawValue
        return OnboardingAnswers(
            experienceAnswered: experienceAnswered,
            trainingStart: experienceAnswered && knowsTrainingStart ? TrainingStartDate.string(from: trainingStart) : nil,
            focus: finished || step.rawValue > Step.focus.rawValue ? focus : initialFocus
        )
    }
}

/// Answers saved on this device until the API records completion, so a failed
/// save neither shows onboarding again nor loses what the user chose.
enum OnboardingCompletion {
    private static func key(for userID: UUID) -> String {
        "onboardingPending_v1_\(userID.uuidString)"
    }

    static func pending(for userID: UUID, in defaults: UserDefaults = .standard) -> OnboardingAnswers? {
        defaults.data(forKey: key(for: userID)).flatMap { try? JSONDecoder().decode(OnboardingAnswers.self, from: $0) }
    }

    static func setPending(_ answers: OnboardingAnswers, for userID: UUID, in defaults: UserDefaults = .standard) {
        defaults.set(try? JSONEncoder().encode(answers), forKey: key(for: userID))
    }

    static func clearPending(for userID: UUID, in defaults: UserDefaults = .standard) {
        defaults.removeObject(forKey: key(for: userID))
    }
}
