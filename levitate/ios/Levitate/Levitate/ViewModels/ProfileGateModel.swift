import Foundation
import Combine

enum ProfileLoadState {
    case loading
    case loaded(UserProfile)
    case failed
}

@MainActor
final class ProfileGateModel: ObservableObject {
    @Published private(set) var state: ProfileLoadState = .loading
    private let defaults: UserDefaults

    init(defaults: UserDefaults = .standard) {
        self.defaults = defaults
    }

    var canEnterMain: Bool {
        guard case .loaded(let profile) = state else { return false }
        return profile.suspendedAt == nil && profile.termsAcceptedAt != nil
    }

    var requiresTerms: Bool {
        guard case .loaded(let profile) = state else { return false }
        return profile.suspendedAt == nil && profile.termsAcceptedAt == nil
    }

    /// Terms are accepted but onboarding has not ended, on the server or here.
    var requiresOnboarding: Bool {
        guard case .loaded(let profile) = state else { return false }
        return profile.suspendedAt == nil && profile.termsAcceptedAt != nil
            && profile.onboardingCompletedAt == nil
            && OnboardingCompletion.pending(for: profile.id, in: defaults) == nil
    }

    func load(_ fetchProfile: () async throws -> UserProfile) async {
        if case .loaded = state {
            // Keep the current view hierarchy mounted while revalidating on foreground.
        } else {
            state = .loading
        }
        do {
            state = .loaded(try await fetchProfile())
        } catch {
            state = .failed
        }
    }

    func setLoaded(_ profile: UserProfile) {
        state = .loaded(profile)
    }

    /// Ends onboarding: records the answers here first, so it stays dismissed
    /// even when the save fails, then saves them. The first workout tour
    /// begins here, and only here.
    func finishOnboarding(
        _ answers: OnboardingAnswers,
        submit: (OnboardingAnswers, UserProfile) async throws -> UserProfile
    ) async {
        guard case .loaded(let profile) = state else { return }
        if profile.onboardingCompletedAt == nil {
            FirstWorkoutTour.begin(for: profile.id, in: defaults)
        }
        OnboardingCompletion.setPending(answers, for: profile.id, in: defaults)
        do {
            let updated = try await submit(answers, profile)
            OnboardingCompletion.clearPending(for: profile.id, in: defaults)
            state = .loaded(updated)
        } catch {
            state = .loaded(profile)
        }
    }

    /// Resends answers an earlier save failed to deliver.
    func retryPendingOnboarding(submit: (OnboardingAnswers, UserProfile) async throws -> UserProfile) async {
        guard case .loaded(let profile) = state,
              let answers = OnboardingCompletion.pending(for: profile.id, in: defaults) else { return }
        guard profile.onboardingCompletedAt == nil else {
            OnboardingCompletion.clearPending(for: profile.id, in: defaults)
            return
        }
        guard let updated = try? await submit(answers, profile) else { return }
        OnboardingCompletion.clearPending(for: profile.id, in: defaults)
        state = .loaded(updated)
    }

    func signOut(_ action: () async -> Void) async {
        await action()
        state = .loading
    }
}
