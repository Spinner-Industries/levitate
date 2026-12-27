import SwiftUI
import TipKit
import UIKit

/// Home's tip, under the This Week header and its + button. Home lays it out
/// as a card of its own (`HomeTipCard`) and keeps its dismissal in
/// `ScreenTips`: on a fresh install's first launch TipKit can call it pending
/// the whole time, and shows nothing until a tip is available.
struct HomeThisWeekTip: Tip {
    let id: String

    init(defaults: UserDefaults = .standard) {
        id = ScreenTips.tipID(.home, in: defaults)
    }

    var title: Text { Text("Plan your week") }
    var message: Text? {
        Text("A This Week entry takes how many times a week to do a workout and, if you like, the weekdays to do it on.")
    }

    /// Whether the tip has yet to be closed or used. TipKit alone knows of a
    /// dismissal from before `ScreenTips` kept it. Early in a launch it can
    /// call any tip pending, a dismissed one too, so this gives it three
    /// seconds to settle. One still pending then is due: should an older
    /// dismissal stay pending too, the tip shows once more, and closing it
    /// then records it.
    static func isDue(in defaults: UserDefaults = .standard,
                      status: () -> Tips.Status = { HomeThisWeekTip().status }) async -> Bool {
        guard defaults.string(forKey: ScreenTips.finishedHomeTipKey) != ScreenTips.tipID(.home, in: defaults) else { return false }
        for _ in 0..<30 {
            switch status() {
            case .available: return true
            case .invalidated: return false
            default: try? await Task.sleep(for: .milliseconds(100))
            }
        }
        return true
    }

    /// The user tapped + or an entry's Edit days: they don't need it.
    static func used(in defaults: UserDefaults = .standard) {
        finish(.actionPerformed, in: defaults)
    }

    /// The tip's Close was tapped.
    static func closed(in defaults: UserDefaults = .standard) {
        finish(.tipClosed, in: defaults)
    }

    private static func finish(_ reason: Tips.InvalidationReason, in defaults: UserDefaults) {
        let tip = HomeThisWeekTip(defaults: defaults)
        defaults.set(tip.id, forKey: ScreenTips.finishedHomeTipKey)
        tip.invalidate(reason: reason)
    }
}

/// Train's tip, on the navigation bar's + button above the Workouts list.
struct TrainAddWorkoutTip: Tip {
    let id: String

    init(defaults: UserDefaults = .standard) {
        id = ScreenTips.tipID(.train, in: defaults)
    }

    var title: Text { Text("Your workouts") }
    var message: Text? {
        Text("Tap + to create a workout. Your finished sessions and activities are in History.")
    }

    /// The tip, nil once it has been closed or used.
    static func unlessUsed(defaults: UserDefaults = .standard) -> TrainAddWorkoutTip? {
        let tip = TrainAddWorkoutTip(defaults: defaults)
        if case .invalidated = tip.status { return nil }
        return tip
    }

    /// Add Workout opened, or History was chosen.
    static func used() {
        TrainAddWorkoutTip().invalidate(reason: .actionPerformed)
    }
}

/// A workout's tip, on Start Workout at the bottom of its screen.
struct WorkoutStartTip: Tip {
    let id: String
    private let showsAdaptiveChanges: Bool

    init(showsAdaptiveChanges: Bool, defaults: UserDefaults = .standard) {
        id = ScreenTips.tipID(.workout, in: defaults)
        self.showsAdaptiveChanges = showsAdaptiveChanges
    }

    var title: Text { Text("Start a workout") }
    var message: Text? { Text(ScreenTips.workoutTipMessage(showsAdaptiveChanges: showsAdaptiveChanges)) }

    /// Start Workout was tapped, or Adaptive Changes switched.
    static func used() {
        WorkoutStartTip(showsAdaptiveChanges: false).invalidate(reason: .actionPerformed)
    }
}

/// Progress's tip, on the Strength row of Details.
struct ProgressStrengthTip: Tip {
    let id: String

    init(defaults: UserDefaults = .standard) {
        id = ScreenTips.tipID(.progress, in: defaults)
    }

    var title: Text { Text("Track your lifts") }
    var message: Text? {
        Text("Strength shows each lift's trend, and Checkpoints, in this list, test a lift at a fixed load every few weeks.")
    }

    /// Strength or Checkpoints was opened.
    static func used() {
        ProgressStrengthTip().invalidate(reason: .actionPerformed)
    }
}

/// Library's tip, on the Progressions sub-tab.
struct LibraryProgressionsTip: Tip {
    let id: String

    init(defaults: UserDefaults = .standard) {
        id = ScreenTips.tipID(.library, in: defaults)
    }

    var title: Text { Text("Workouts and programs") }
    var message: Text? {
        Text("Open a workout to add or clone it to Train, and find programs to start under Progressions.")
    }

    /// A catalog workout was opened, or Progressions chosen.
    static func used() {
        LibraryProgressionsTip().invalidate(reason: .actionPerformed)
    }
}

/// Integrations' tip, on a Connect; it names what this deployment offers
/// (`ScreenTips.integrationsOffer`).
struct IntegrationsConnectTip: Tip {
    let id: String
    private let text: String

    init(message: String, defaults: UserDefaults = .standard) {
        id = ScreenTips.tipID(.integrations, in: defaults)
        text = message
    }

    var title: Text { Text("Bring in your training") }
    var message: Text? { Text(text) }

    /// A Connect was tapped.
    static func used() {
        IntegrationsConnectTip(message: "").invalidate(reason: .actionPerformed)
    }
}

/// Where the This Week header and Home's tip under it are on screen.
struct TipSpace: Equatable {
    enum Placement: Equatable {
        case stay
        case scroll(to: UnitPoint)
    }

    /// The screen between the navigation bar and the tab bar.
    var viewport = CGRect.zero
    /// The header and the tip, in the same coordinates; zero until they are laid out.
    var tip = CGRect.zero
    /// The user is scrolling now; Home doesn't move under their finger.
    var isUserScrolling = false

    /// Home stays put for a tip wholly on screen, or else scrolls it to the
    /// middle, or its header to the top when it is taller than the screen.
    var placement: Placement? {
        guard viewport.height > 0, tip.height > 0, !isUserScrolling else { return nil }
        if tip.minY >= viewport.minY - 1 && tip.maxY <= viewport.maxY { return .stay }
        return .scroll(to: tip.height <= viewport.height ? .center : .top)
    }
}

/// Home's tip as TipKit lays one out: the title, the message and Close, under
/// an arrow that points up at the + at the trailing end of the row above.
struct HomeTipCard: View {
    let tip: HomeThisWeekTip
    let onClose: () -> Void
    /// From the card's trailing edge, so that the arrow is centred under +.
    @ScaledMetric(relativeTo: .body) private var arrowInset: CGFloat = 10

    var body: some View {
        VStack(alignment: .trailing, spacing: 0) {
            TipArrow()
                .fill(CardStyle.emphasised().stroke)
                .frame(width: 16, height: 8)
                .padding(.trailing, arrowInset)
                .accessibilityHidden(true)
            content
                .cardStyle(.emphasised())
        }
        // Past the row's end, to leave the card's corner room beside the arrow.
        .padding(.horizontal, -Theme.Spacing.small)
    }

    private var content: some View {
        HStack(alignment: .top, spacing: 0) {
            VStack(alignment: .leading, spacing: 4) {
                tip.title
                    .font(.headline)
                tip.message
                    .font(.subheadline)
                    .foregroundStyle(.secondary)
            }
            .fixedSize(horizontal: false, vertical: true)
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding([.vertical, .leading], 16)
            Button(action: onClose) {
                Image(systemName: "xmark")
                    .font(.caption.bold())
                    .foregroundStyle(.secondary)
                    .frame(minWidth: 44, minHeight: 44)
                    .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .accessibilityLabel("Close")
        }
    }
}

private struct TipArrow: Shape {
    func path(in rect: CGRect) -> Path {
        Path { path in
            path.move(to: CGPoint(x: rect.midX, y: rect.minY))
            path.addLine(to: CGPoint(x: rect.maxX, y: rect.maxY))
            path.addLine(to: CGPoint(x: rect.minX, y: rect.maxY))
            path.closeSubpath()
        }
    }
}

extension View {
    /// Anchors a screen's tip to this control for the visit it was given
    /// for; nil leaves the control as it is. `arrowEdge` is the tip's edge
    /// that points at the control.
    @ViewBuilder
    func screenTip<T: Tip>(_ tip: T?, arrowEdge: Edge = .top) -> some View {
        if let tip {
            popoverTip(tip, arrowEdge: arrowEdge)
        } else {
            self
        }
    }

    /// The same, for a control that is handed its screen's tip.
    @ViewBuilder
    func screenTip(_ tip: (any Tip)?, arrowEdge: Edge = .top) -> some View {
        if let tip {
            anchoredTip(tip, arrowEdge: arrowEdge)
        } else {
            self
        }
    }

    /// Erased: a result typed by the opened tip would come back as `any View`.
    private func anchoredTip<T: Tip>(_ tip: T, arrowEdge: Edge) -> AnyView {
        AnyView(popoverTip(tip, arrowEdge: arrowEdge))
    }
}

/// Runs `perform` each time the screen it is in the background of is fully on
/// screen: `onAppear` comes before a tab's navigation bar is back in the
/// window, too early for a tip on a bar button.
struct ScreenDidAppearReader: UIViewControllerRepresentable {
    /// `UI_TEST_WITHOUT_DID_APPEAR=1` never runs `perform`, for a test of what
    /// a screen does without it.
    static let isMissed = ProcessInfo.processInfo.environment["UI_TEST_WITHOUT_DID_APPEAR"] == "1"

    let perform: () -> Void

    func makeUIViewController(context: Context) -> ReaderController {
        let controller = ReaderController()
        controller.view.isUserInteractionEnabled = false
        controller.perform = perform
        return controller
    }

    func updateUIViewController(_ controller: ReaderController, context: Context) {
        controller.perform = perform
    }

    final class ReaderController: UIViewController {
        var perform: (() -> Void)?

        override func viewDidAppear(_ animated: Bool) {
            super.viewDidAppear(animated)
            if !ScreenDidAppearReader.isMissed { perform?() }
        }
    }
}
