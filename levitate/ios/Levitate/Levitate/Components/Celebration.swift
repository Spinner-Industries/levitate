import SwiftUI

/// Motion for the moments a workout celebrates (#2264): a logged set, a
/// personal record, and badges earned. Under Reduce Motion everything is
/// static; haptics are unaffected, and each event plays one.
enum Celebration {
    /// The spring a personal-record banner enters on; nil (no tween) under
    /// Reduce Motion.
    static func bannerAnimation(reduceMotion: Bool) -> Animation? {
        reduceMotion ? nil : .spring(duration: 0.35, bounce: 0.3)
    }

    /// Only the check of the set just logged bounces, and never under Reduce
    /// Motion, so a check scrolled back into view stays still.
    static func bouncesCheck(setID: UUID, latestLoggedSetID: UUID?, reduceMotion: Bool) -> Bool {
        !reduceMotion && setID == latestLoggedSetID
    }

    static let badgeStagger = 0.12

    /// How long the badge tile at `index` waits before it scales in; nil
    /// when the tiles show at once.
    static func badgeRevealDelay(index: Int, reduceMotion: Bool) -> Double? {
        reduceMotion ? nil : Double(index) * badgeStagger
    }
}

/// The green check beside a logged set. It bounces once as it appears when
/// it marks the set just logged.
struct SetLoggedCheck: View {
    var bounces: Bool
    @State private var bounce = 0

    var body: some View {
        Image(systemName: "checkmark.circle.fill")
            .foregroundStyle(Color.Theme.success)
            .symbolEffect(.bounce, value: bounce)
            .onAppear { if bounces { bounce += 1 } }
    }
}

/// A badge tile on the completion screen that scales in after `delay`, or
/// shows at once when `delay` is nil.
struct BadgeReveal<Content: View>: View {
    let delay: Double?
    @ViewBuilder let content: Content
    @State private var revealed = false

    var body: some View {
        let shown = revealed || delay == nil
        content
            .scaleEffect(shown ? 1 : 0.5)
            .opacity(shown ? 1 : 0)
            .onAppear {
                guard let delay else { return }
                withAnimation(.spring(duration: 0.4, bounce: 0.35).delay(delay)) { revealed = true }
            }
    }
}
