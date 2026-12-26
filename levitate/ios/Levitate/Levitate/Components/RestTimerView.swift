import SwiftUI

/// Where a session puts its rest timer.
enum RestTimerPlacement {
    /// Over the whole session.
    case fullScreen
    /// In a column beside the inputs.
    case column
    /// In a card in the exercise list.
    case pane
}

/// The rest timer's measurements and digits, apart from the generic view so
/// they can be called without a content type.
enum RestTimer {
    static var fullScreenRingSize: CGFloat { 220 }
    static var columnRingSize: CGFloat { 150 }
    static var paneRingSize: CGFloat { 76 }

    static func lineWidth(ring: CGFloat) -> CGFloat { max(4, ring / 22) }
    static func digitSize(ring: CGFloat) -> CGFloat { ring * 72 / 220 }

    /// Seconds as "m:ss".
    static func digits(_ seconds: Int) -> String {
        String(format: "%d:%02d", seconds / 60, seconds % 60)
    }

    static func digitColor(isPaused: Bool) -> Color {
        isPaused ? Color.Theme.warning : Color.Theme.rest
    }
}

/// The running rest in both workout modes: its ring, digits and controls.
/// App Leads shows it over the session or in a column, You Lead in a pane in
/// the list. `details` sits between the ring and the controls; a pane wide
/// enough to run in one row leaves it out.
struct RestTimerView<Details: View>: View {
    var title = "Rest"
    let remaining: Int
    let total: Int
    let placement: RestTimerPlacement
    var isPaused = false
    var skipTitle = "Skip Rest"
    var canSkip = true
    /// Nil hides Pause: You Lead's session has no pause.
    var onTogglePause: (() -> Void)? = nil
    /// Called with the seconds to add, negative to subtract.
    let onAdjust: (Int) -> Void
    let onSkip: () -> Void
    @ViewBuilder let details: Details

    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    private var stacksControls: Bool { SessionLayout.stacksControls(typeSize: dynamicTypeSize) }

    var body: some View {
        switch placement {
        case .fullScreen:
            stack(ringSize: RestTimer.fullScreenRingSize, spacing: 24)
        case .column:
            stack(ringSize: RestTimer.columnRingSize, spacing: 16)
        case .pane:
            if stacksControls {
                paneStack
            } else {
                // Larger text can outgrow one row on a small phone.
                ViewThatFits(in: .horizontal) {
                    paneRow
                    paneStack
                }
            }
        }
    }

    private var paneRow: some View {
        HStack(spacing: 12) {
            ring(size: RestTimer.paneRingSize)
            heading
            Spacer(minLength: 0)
            VStack(alignment: .trailing, spacing: 8) {
                adjustButtons
                sessionButtons
            }
            .controlSize(.regular)
        }
    }

    private var paneStack: some View {
        stack(ringSize: RestTimer.columnRingSize, spacing: 16)
            .frame(maxWidth: .infinity)
    }

    private func stack(ringSize: CGFloat, spacing: CGFloat) -> some View {
        VStack(spacing: spacing) {
            heading
            ring(size: ringSize)
            details
            Group {
                adjustButtons
                sessionButtons
            }
            .controlSize(.large)
            .padding(.horizontal, placement == .fullScreen ? Theme.Spacing.large : 0)
        }
    }

    private var heading: some View {
        Text(title)
            .font(.headline)
            .foregroundStyle(Color.Theme.rest)
    }

    private func ring(size: CGFloat) -> some View {
        RestRingView(remaining: remaining, total: total, lineWidth: RestTimer.lineWidth(ring: size)) {
            Text(RestTimer.digits(remaining))
                .font(.system(size: RestTimer.digitSize(ring: size), weight: .bold, design: .monospaced))
                .minimumScaleFactor(0.5)
                .lineLimit(1)
                .contentTransition(.numericText())
                .animation(.default, value: remaining)
                .foregroundStyle(RestTimer.digitColor(isPaused: isPaused))
                .accessibilityIdentifier("restSecondsRemaining")
        }
        .frame(width: size, height: size)
    }

    private var adjustButtons: some View {
        HStack(spacing: 8) {
            Button { onAdjust(-SessionRestAdjustments.step) } label: { controlText("−15s") }
                .accessibilityLabel("Subtract 15 seconds")
                .accessibilityIdentifier("restMinus15Button")
            Button { onAdjust(SessionRestAdjustments.step) } label: { controlText("+15s") }
                .accessibilityLabel("Add 15 seconds")
                .accessibilityIdentifier("restPlus15Button")
        }
        .buttonStyle(.bordered)
        .tint(Color.Theme.rest)
    }

    private var sessionButtons: some View {
        let layout = stacksControls
            ? AnyLayout(VStackLayout(spacing: 12))
            : AnyLayout(HStackLayout(spacing: 16))
        return layout {
            if let onTogglePause {
                Button(action: onTogglePause) {
                    Label { controlText(isPaused ? "Resume" : "Pause") } icon: {
                        Image(systemName: isPaused ? "play.fill" : "pause.fill")
                    }
                }
                .tint(isPaused ? Color.Theme.success : Color.Theme.rest)
            }
            Button(action: onSkip) { controlText(skipTitle) }
                .tint(Color.Theme.rest)
                .disabled(!canSkip)
        }
        .buttonStyle(.bordered)
    }

    /// One line, shrinking before it would clip at the largest text sizes.
    private func controlText(_ text: String) -> some View {
        Text(text)
            .lineLimit(1)
            .minimumScaleFactor(0.5)
    }
}
