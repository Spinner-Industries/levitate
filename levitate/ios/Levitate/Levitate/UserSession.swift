import Foundation
import AuthKit
import Combine


@MainActor
class UserSession: ObservableObject {
    /// The seeded staging personas. Their names come from the retired levels;
    /// every one now sees the whole app.
    static let reviewPersonas = ["free", "plus", "coach"]
    static let stagingDebugPersonas = ["free", "plus", "coach", "pro", "admin"]
    /// Recreated by the staging API on every login, so it always starts at first launch.
    static let newUserPersona = "new"

    static func canUseReviewPersonaLogin(in environment: AppEnvironment) -> Bool {
        environment.isStaging
    }

    @Published var profile: UserProfile?
    @Published var pendingCoachInviteCount: Int = 0
    @Published var pendingAdminReviewCount: Int = 0
    /// Incoming follow requests, for the Profile tab's badge.
    @Published var pendingFollowRequestCount: Int = 0
    @Published var isImpersonating: Bool = false
    /// Set once `promptsForSocialHandle()` has asked for a handle this launch.
    var hasPromptedForHandle = false

    /// The one role check views make; no feature waits on a level.
    var isAdmin: Bool { profile?.role == .admin }

    private let defaultsKey = "userProfile_v3"
    private let isImpersonatingKey = "isImpersonating_v1"

    init() {
        if ProcessInfo.processInfo.arguments.contains("--ui-testing") {
            if SocialUITestStub.isEnabled {
                profile = SocialUITestStub.shared.signedInProfile
                return
            }
            if ProcessInfo.processInfo.arguments.contains("--ui-testing-free-tier") {
                profile = UserProfile(
                    id: UUID(),
                    name: "UI Test Free User",
                    email: "free-user@ui-testing.invalid",
                    role: .user,
                    createdAt: "2026-01-01T00:00:00Z",
                    termsAcceptedAt: "2026-01-01T00:00:00Z",
                    suspendedAt: nil,
                    suspensionReason: nil
                )
                return
            }
            if AdminUsersUITestStub.isEnabled {
                profile = UserProfile(
                    id: UUID(),
                    name: "UI Test Admin",
                    email: "admin@ui-testing.invalid",
                    role: .admin,
                    createdAt: "2026-01-01T00:00:00Z",
                    termsAcceptedAt: "2026-01-01T00:00:00Z",
                    suspendedAt: nil,
                    suspensionReason: nil
                )
            }
            // Profile's sections only render with a profile, so the My Coaches
            // row needs one; the coach persona is a plain user.
            let arguments = ProcessInfo.processInfo.arguments
            if arguments.contains("--ui-testing-coach") || arguments.contains("--ui-testing-coach-load-failure") {
                profile = UserProfile(
                    id: UUID(),
                    name: "UI Test Coach",
                    email: "coach@ui-testing.invalid",
                    role: .user,
                    createdAt: "2026-01-01T00:00:00Z",
                    termsAcceptedAt: "2026-01-01T00:00:00Z",
                    suspendedAt: nil,
                    suspensionReason: nil
                )
            }
            return
        }
        if let data = UserDefaults.standard.data(forKey: defaultsKey),
           let saved = try? JSONDecoder().decode(UserProfile.self, from: data) {
            profile = saved
        }
        isImpersonating = UserDefaults.standard.bool(forKey: isImpersonatingKey)
    }

    /// Fetches the user profile from the API and updates local state.
    func loadFromAPI() async throws {
        let fetched = try await APIClient.shared.fetchUserProfile()
        profile = fetched
        BugReportQueue.shared.claim(by: fetched.id)
        CrashReportQueue.shared.claim(by: fetched.id)
        ActivityQueue.shared.claim(by: fetched.id)
        WorkoutDraftStore.shared.release(to: fetched.id)
        Task { await ExerciseSidesStore.shared.refresh() }
        persist()
        await saveAppleProvidedNameIfNeeded()
        await loadCoachRelationships()
    }

    /// Saves the name Apple shared at first sign-in to a profile that has none.
    ///
    /// Apple sends the name only once, so AuthKit holds it until this succeeds. It
    /// waits for terms acceptance because the API rejects profile writes before then.
    func saveAppleProvidedNameIfNeeded() async {
        guard !isImpersonating else { return }
        let authManager = AuthManager.shared
        guard let name = authManager.appleProvidedName, let profile else { return }
        guard profile.name.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty else {
            authManager.clearAppleProvidedName()
            return
        }
        guard profile.termsAcceptedAt != nil else { return }
        do {
            try await updateProfile(name: name, email: profile.email)
            authManager.clearAppleProvidedName()
        } catch {
            // Keep the name and retry on the next profile load.
        }
    }

    /// Fetches the admin review queue count (pending submissions + open flags) and updates local state.
    func loadPendingReviewCount() async {
        guard isAdmin else { return }
        async let submissions = try? APIClient.shared.fetchAdminCatalogSubmissions()
        async let flags = try? APIClient.shared.fetchAdminCatalogFlags()
        let s = await submissions
        let f = (await flags) ?? []
        let submissionCount = (s?.movements.count ?? 0) + (s?.bandTypes.count ?? 0) + (s?.machineTypes.count ?? 0)
        pendingAdminReviewCount = submissionCount + f.count
    }

    /// Fetches the user's coach relationships and updates the pending invite
    /// count. On error, keeps it.
    func loadCoachRelationships() async {
        guard let userId = profile?.id,
              let all = try? await APIClient.shared.fetchCoachClientRelationships() else { return }
        pendingCoachInviteCount = MyCoaches(relationships: all, userId: userId).invites.count
    }

    /// Fetches the incoming follow request count.
    func loadPendingFollowRequestCount() async {
        guard profile != nil,
              let requests = try? await SocialSources.current.followRequests() else { return }
        pendingFollowRequestCount = requests.count
    }

    /// Updates name and email on the API, then refreshes local state.
    func updateProfile(name: String, email: String) async throws {
        let updated = try await APIClient.shared.updateProfile(name: name, email: email)
        profile = updated
        persist()
    }

    /// Sets or clears the resistance training start date, then refreshes local state.
    func updateTrainingStart(_ startedOn: String?) async throws {
        let updated = try await APIClient.shared.setTrainingStart(startedOn)
        profile = updated
        persist()
    }

    /// Saves the onboarding answers on the API, then refreshes local state.
    @discardableResult
    func updateOnboarding(trainingFocus: TrainingFocus?, completed: Bool) async throws -> UserProfile {
        let updated = try await APIClient.shared.setOnboarding(trainingFocus: trainingFocus, completed: completed)
        profile = updated
        persist()
        return updated
    }

    /// Takes a profile the public-profile screens already saved.
    func applyProfile(_ updated: UserProfile) {
        profile = updated
        persist()
    }

    func acceptTerms() async throws -> UserProfile {
        let updated = try await APIClient.shared.acceptTerms()
        profile = updated
        persist()
        await saveAppleProvidedNameIfNeeded()
        return profile ?? updated
    }

    func fetchDebugUsers(query: String = "", limit: Int = 50, offset: Int = 0, debugSecret: String) async throws -> DebugUsersResponse {
        guard AppEnvironment.current.isStaging else {
            return DebugUsersResponse(users: [], total: 0, limit: limit, offset: offset)
        }
        return try await APIClient.shared.fetchDebugUsers(query: query, limit: limit, offset: offset, debugSecret: debugSecret)
    }

    func impersonate(persona: String, debugSecret: String) async throws {
        guard AppEnvironment.current.isStaging else { return }
        let jwt = try await APIClient.shared.impersonate(persona: persona, debugSecret: debugSecret)
        Self.clearAccountLocalData()
        await AuthManager.shared.storeJWT(jwt)
        profile = nil
        isImpersonating = true
        UserDefaults.standard.set(true, forKey: isImpersonatingKey)
        do {
            try await loadFromAPI()
        } catch {
            isImpersonating = false
            UserDefaults.standard.set(false, forKey: isImpersonatingKey)
            Self.clearAccountLocalData()
            AuthManager.shared.signOut()
            throw error
        }
    }

    func impersonate(userID: String, debugSecret: String) async throws {
        guard AppEnvironment.current.isStaging else { return }
        let jwt = try await APIClient.shared.impersonate(userID: userID, debugSecret: debugSecret)
        Self.clearAccountLocalData()
        await AuthManager.shared.storeJWT(jwt)
        profile = nil
        isImpersonating = true
        UserDefaults.standard.set(true, forKey: isImpersonatingKey)
        do {
            try await loadFromAPI()
        } catch {
            isImpersonating = false
            UserDefaults.standard.set(false, forKey: isImpersonatingKey)
            Self.clearAccountLocalData()
            AuthManager.shared.signOut()
            throw error
        }
    }

    func stopImpersonating() async {
        guard AppEnvironment.current.isStaging else { return }
        profile = nil
        isImpersonating = false
        UserDefaults.standard.set(false, forKey: isImpersonatingKey)
        Self.clearAccountLocalData()
        AuthManager.shared.signOut()
    }

    /// `sessionExpired` is a 401's sign-out: the account's queued reports are
    /// held for it rather than dropped, since signing back in is what they
    /// were kept for. `keepingWorkoutDraft` is false when the account
    /// is deleted: there is no one left to resume it.
    func signOut(authManager: AuthManager, sessionExpired: Bool = false, keepingWorkoutDraft: Bool = true) async {
        // While the session can still say whose token it is.
        await PushNotifications.shared.unregister()
        let ownerID = profile?.id
        let owner = sessionExpired ? ownerID : nil
        profile = nil
        pendingCoachInviteCount = 0
        pendingAdminReviewCount = 0
        pendingFollowRequestCount = 0
        isImpersonating = false
        UserDefaults.standard.removeObject(forKey: defaultsKey)
        UserDefaults.standard.removeObject(forKey: isImpersonatingKey)
        Self.clearAccountLocalData(owner: owner, draftOwner: keepingWorkoutDraft ? ownerID : nil)
        authManager.signOut()
    }

    /// Run before every change of whose token is in use: signing out, and
    /// starting or stopping impersonation.
    /// An `owner`'s reports are held for them rather than deleted,
    /// and a `draftOwner`'s unfinished workout likewise.
    static func clearAccountLocalData(
        owner: UUID? = nil,
        draftOwner: UUID? = nil,
        bugReports: BugReportQueue = .shared,
        crashReports: CrashReportQueue = .shared,
        draftStore: WorkoutDraftStore = .shared,
        activities: ActivityQueue = .shared,
        activityCache: ActivityCache = .shared,
        appleHealth: AppleHealthSync = .shared,
        exerciseSides: ExerciseSidesStore = .shared
    ) {
        // A queued bug or crash report belongs to this account; never send it
        // as the next one.
        if let owner {
            bugReports.hold(for: owner)
            crashReports.hold(for: owner)
            activities.hold(for: owner)
        } else {
            bugReports.removeAll()
            crashReports.removeAll()
            activities.removeAll()
        }
        // The cached activities are one account's history; never show them to
        // the next.
        activityCache.removeAll()
        // Nor start their exercises on the sides this account chose.
        exerciseSides.removeAll()
        // Apple Health's anchor says what this account was sent; the next
        // account connects afresh.
        appleHealth.forget()
        // Nor is an unfinished workout ever offered to the next account to
        // resume; a `draftOwner` gets it back on signing in again.
        draftStore.holdForSignedOutUser(draftOwner)
    }

    private func persist() {
        guard let profile,
              let data = try? JSONEncoder().encode(profile) else { return }
        UserDefaults.standard.set(data, forKey: defaultsKey)
    }
}
