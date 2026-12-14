import Combine
import Foundation

/// Progress → Friends' 'This Week' card (#2574): the friends-only weekly
/// board in the device's time zone, and joining it from the card.
@MainActor
final class WeeklyBoardModel: ObservableObject {
    @Published private(set) var state = LoadState<WeeklyBoard>()
    @Published private(set) var isJoining = false
    @Published var actionError: Error?

    private let source: BoardSource
    private let profiles: PublicProfileSource
    private let timeZone: TimeZone

    init(source: BoardSource = BoardSources.current,
         profiles: PublicProfileSource = PublicProfileSources.current,
         timeZone: TimeZone = .current) {
        self.source = source
        self.profiles = profiles
        self.timeZone = timeZone
    }

    /// A board is never empty: opted out, it is the prompt to join.
    func refresh() async {
        state.begin()
        do {
            let board = try await source.weeklyBoard(timeZone: timeZone.identifier)
            state.finish(.success(board), isEmpty: { _ in false })
        } catch {
            state.finish(.failure(error), isEmpty: { _ in false })
        }
    }

    /// Turns on `board_opt_in` and reloads the board. Returns the saved
    /// profile for the session, or nil with `actionError` set.
    func join() async -> UserProfile? {
        guard !isJoining else { return nil }
        isJoining = true
        defer { isJoining = false }
        do {
            let profile = try await profiles.update(PublicProfileUpdate(boardOptIn: true))
            await refresh()
            return profile
        } catch {
            actionError = error
            return nil
        }
    }
}
