import SwiftUI

/// Shows its content while the user's first workout tour is active. It reads
/// the tour from `UserDefaults` as `@AppStorage`, so Not now, or the
/// completion screen ending the tour, takes the content away at once.
struct FirstWorkoutTourGate<Content: View>: View {
    @AppStorage private var stored: Data?
    private let content: Content

    init(userID: UUID, @ViewBuilder content: () -> Content) {
        _stored = AppStorage(FirstWorkoutTour.key(for: userID))
        self.content = content()
    }

    var body: some View {
        if FirstWorkoutTour.isActive(FirstWorkoutTour.state(from: stored)) {
            content
        }
    }
}

/// Hands its content whether the user's first workout tour is active, read
/// the way `FirstWorkoutTourGate` reads it, so what waits for the tour to end
/// shows as soon as it does.
struct FirstWorkoutTourReader<Content: View>: View {
    @AppStorage private var stored: Data?
    private let content: (Bool) -> Content

    init(userID: UUID, @ViewBuilder content: @escaping (Bool) -> Content) {
        _stored = AppStorage(FirstWorkoutTour.key(for: userID))
        self.content = content
    }

    var body: some View {
        content(FirstWorkoutTour.isActive(FirstWorkoutTour.state(from: stored)))
    }
}
