import Combine
import Foundation

/// The header card at the top of Profile: whether it shows, and the follower
/// and following counts on it, which the signed-in user's own `UserProfile`
/// doesn't carry.
@MainActor
final class ProfileHeaderModel: ObservableObject {
    /// False while a workout is in progress, by the same draft that puts the
    /// "Workout in progress" card on Home.
    @Published private(set) var showsCard: Bool
    @Published private var profile: PublicProfile?

    private let source: SocialSource
    private let draftStore: WorkoutDraftStore
    private var draftChanges: AnyCancellable?

    init(source: SocialSource = SocialSources.current, draftStore: WorkoutDraftStore = .shared) {
        self.source = source
        self.draftStore = draftStore
        showsCard = draftStore.load() == nil
        // A session can open over Profile itself (a together invite), and
        // closing it doesn't make Profile appear again.
        draftChanges = NotificationCenter.default.publisher(for: WorkoutDraftStore.presenceDidChange)
            .sink { [weak self] _ in self?.refreshWorkoutInProgress() }
    }

    func refreshWorkoutInProgress() {
        let shows = draftStore.load() == nil
        if shows != showsCard { showsCard = shows }
    }

    /// Nil until the counts have loaded.
    func count(_ kind: FollowListKind) -> Int? {
        switch kind {
        case .followers: return profile?.followerCount
        case .following: return profile?.followingCount
        }
    }

    /// Keeps the last counts when a reload fails, but never another account's.
    func loadCounts(userID: UUID) async {
        if profile?.id != userID { profile = nil }
        guard let loaded = try? await source.profile(id: userID), !Task.isCancelled else { return }
        profile = loaded
    }
}
