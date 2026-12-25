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

/// The steps of the first-run flow after Terms. The welcome step is three
/// cards, paged by Next, Back or a swipe. Units are written straight to
/// @AppStorage by the view; the rest is collected here. The starter step ends
/// the flow by enrolling, adding a workout, or "I'll build my own".
@MainActor
final class OnboardingModel: ObservableObject {
    enum Step: Int, CaseIterable {
        case welcome, units, experience, focus, starter
    }

    /// The cards of the welcome step, in order.
    enum WelcomeCard: Int, CaseIterable {
        case workouts, scheduling, progressions
    }

    @Published private(set) var step: Step = .welcome
    /// The card shown on the welcome step; a swipe sets it directly.
    @Published var welcomeCard: WelcomeCard = .workouts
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

    var isFirstStep: Bool { step == Step.allCases.first && welcomeCard == WelcomeCard.allCases.first }
    var isLastStep: Bool { step == Step.allCases.last }

    func advance() {
        if step == .welcome, let next = WelcomeCard(rawValue: welcomeCard.rawValue + 1) {
            welcomeCard = next
            return
        }
        step = Step(rawValue: step.rawValue + 1) ?? step
    }

    func back() {
        if step == .welcome {
            welcomeCard = WelcomeCard(rawValue: welcomeCard.rawValue - 1) ?? welcomeCard
            return
        }
        step = Step(rawValue: step.rawValue - 1) ?? step
        if step == .welcome, let last = WelcomeCard.allCases.last {
            welcomeCard = last
        }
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
