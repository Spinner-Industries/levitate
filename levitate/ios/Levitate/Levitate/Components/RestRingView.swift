import SwiftUI

/// A rest countdown's digits inside a ring that drains as the rest runs down
/// (#2263). The ring tweens across each one-second tick so it drains smoothly,
/// and turns to the warning colour for the last five seconds. With Reduce
/// Motion on there is no tween: the ring steps once per tick.
struct RestRingView<Content: View>: View {
    let remaining: Int
    let total: Int
    var lineWidth: CGFloat = 8
    @ViewBuilder let content: Content

    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    var body: some View {
        ZStack {
            Circle()
                .stroke(Color.secondary.opacity(0.2), lineWidth: lineWidth)
            Circle()
                .trim(from: 0, to: RestRing.progress(remaining: remaining, total: total))
                .stroke(RestRing.tint(remaining: remaining),
                        style: StrokeStyle(lineWidth: lineWidth, lineCap: .round))
                .rotationEffect(.degrees(-90))
                .animation(RestRing.drainAnimation(reduceMotion: reduceMotion), value: remaining)
            content
                .padding(lineWidth * 2)
        }
    }
}

/// The ring's progress, colour and motion, apart from the generic view so
/// they can be called without a content type.
enum RestRing {
    static var warningThreshold: Int { 5 }
    static var warningColor: Color { Color.Theme.warning }

    static func progress(remaining: Int, total: Int) -> Double {
        guard total > 0 else { return 0 }
        return min(max(Double(remaining) / Double(total), 0), 1)
    }

    static func isWarning(remaining: Int) -> Bool {
        remaining <= warningThreshold
    }

    static func tint(remaining: Int) -> Color {
        isWarning(remaining: remaining) ? warningColor : Color.Theme.rest
    }

    /// Linear over the one-second tick, so consecutive ticks join into one
    /// continuous drain; nil under Reduce Motion.
    static func drainAnimation(reduceMotion: Bool) -> Animation? {
        reduceMotion ? nil : .linear(duration: 1)
    }
}
