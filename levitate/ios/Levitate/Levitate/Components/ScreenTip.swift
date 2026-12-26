import SwiftUI
import TipKit
import UIKit

/// Home's tip, on the This Week header's + button. Home shows it with
/// `tipPopover`: on a fresh install's first launch TipKit can keep the tip
/// pending, and `popoverTip` never shows a pending tip.
struct HomeThisWeekTip: Tip {
    let id: String

    init(defaults: UserDefaults = .standard) {
        id = ScreenTips.tipID(.home, in: defaults)
    }

    var title: Text { Text("Plan your week") }
    var message: Text? {
        Text("A This Week entry takes how many times a week to do a workout and, if you like, the weekdays to do it on.")
    }

    /// Whether the tip has yet to be closed or used. Early in a launch TipKit
    /// can call any tip pending, a dismissed one too, so this gives it three
    /// seconds to settle. One still pending then is due: on a fresh install's
    /// first launch it may stay so. A tip dismissed before Home kept its own
    /// record has only TipKit's word: should that stay pending too, the tip
    /// shows once more, and closing it then records it.
    static func isDue(defaults: UserDefaults = .standard,
                      status: () -> Tips.Status = { HomeThisWeekTip().status }) async -> Bool {
        guard !ScreenTips.isFinished(HomeThisWeekTip(defaults: defaults).id, in: defaults) else { return false }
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
    static func used(defaults: UserDefaults = .standard) {
        HomeThisWeekTip(defaults: defaults).finish(.actionPerformed, in: defaults)
    }

    /// The user tapped the tip's Close.
    static func closed(defaults: UserDefaults = .standard) {
        HomeThisWeekTip(defaults: defaults).finish(.tipClosed, in: defaults)
    }

    private func finish(_ reason: Tips.InvalidationReason, in defaults: UserDefaults) {
        ScreenTips.finish(id, in: defaults)
        invalidate(reason: reason)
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

/// The room Home's tip has under the This Week header. A tip's popover dims
/// and blocks the screen, so the header has to be in place before it shows.
struct TipSpace: Equatable {
    enum Placement: Equatable {
        case show
        case scroll(to: UnitPoint)
    }

    /// The screen between the navigation bar and the tab bar.
    var viewport = CGRect.zero
    /// The control's row, in the same coordinates; zero until it is laid out.
    var header = CGRect.zero
    var hasScrolled = false

    /// Shows a tip that needs `room` under the header where it is, or else
    /// scrolls once: to the middle, or to the top for a tip too tall for that.
    func placement(room: CGFloat) -> Placement? {
        guard viewport.height > 0, header.height > 0 else { return nil }
        // Scrolled away again by the user: the tip waits for its button.
        if hasScrolled { return viewport.intersects(header) ? .show : nil }
        let isBelowTheTop = header.minY >= viewport.minY - 1
        if isBelowTheTop && viewport.maxY - header.maxY >= room { return .show }
        return .scroll(to: (viewport.height - header.height) / 2 >= room ? .center : .top)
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

    /// Shows `tip` under this control whenever `isPresented` is set, whatever
    /// TipKit makes of it. A tap outside only puts it away; `onClose` is Close.
    func tipPopover<T: Tip>(_ tip: T, isPresented: Binding<Bool>, onClose: @escaping () -> Void) -> some View {
        // As with `popoverTip`, the popover's edge that points at the control.
        popover(isPresented: isPresented, arrowEdge: .top) {
            TipCard(title: tip.title, message: tip.message) {
                onClose()
                isPresented.wrappedValue = false
            }
            .presentationCompactAdaptation(.popover)
        }
    }

    /// Erased: a result typed by the opened tip would come back as `any View`.
    private func anchoredTip<T: Tip>(_ tip: T, arrowEdge: Edge) -> AnyView {
        AnyView(popoverTip(tip, arrowEdge: arrowEdge))
    }
}

/// A tip's title, sentence and Close, laid out as TipKit's popover has them.
private struct TipCard: View {
    let title: Text
    let message: Text?
    let onClose: () -> Void

    var body: some View {
        // Scrolls only where the largest text sizes outgrow the popover.
        ViewThatFits(in: .vertical) {
            card
            ScrollView { card }
        }
        // Fits the narrowest iPhone, 375 points, with the popover's margins.
        .frame(width: 320)
    }

    private var card: some View {
        VStack(alignment: .leading, spacing: 0) {
            HStack(alignment: .top, spacing: 0) {
                title
                    .font(.headline)
                    .padding(.top, 12)
                Spacer(minLength: 0)
                Button(action: onClose) {
                    Image(systemName: "xmark")
                        .font(.subheadline.weight(.semibold))
                        .foregroundStyle(.secondary)
                        .frame(width: 44, height: 44)
                        .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .accessibilityLabel("Close")
            }
            message
                .font(.subheadline)
                .foregroundStyle(.secondary)
                .padding(.trailing, 16)
        }
        .fixedSize(horizontal: false, vertical: true)
        .padding(.leading, 16)
        .padding(.bottom, 16)
    }
}

/// Runs `perform` each time the screen it is in the background of is fully on
/// screen: `onAppear` comes before a tab's navigation bar is back in the
/// window, too early for a tip on a bar button.
struct ScreenDidAppearReader: UIViewControllerRepresentable {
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
            perform?()
        }
    }
}
