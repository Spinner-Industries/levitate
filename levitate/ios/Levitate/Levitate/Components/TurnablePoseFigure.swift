import SwiftUI

/// The animated exercise figure (ADR 065) the user can turn: a horizontal
/// drag turns it about its vertical axis — one full turn per figure width —
/// while it keeps moving, and a double tap returns it to the pose's default
/// view. Every appearance starts from the default. For VoiceOver it is one
/// adjustable element whose value names the view and steps 45° a time; under
/// Reduce Motion it holds frame B and still turns. Icons in lists don't turn.
struct TurnablePoseFigure: View {
    let pose: Pose
    let name: String

    /// Degrees turned from the pose's default view.
    @State private var turn: Double = 0
    /// The turn when the current drag started; nil between drags.
    @State private var dragStart: Double?

    private var yaw: Double { PoseTurn.yaw(default: pose.yaw, turn: turn) }

    var body: some View {
        GeometryReader { geometry in
            PoseFigureView(pose: pose, mode: .preview, yaw: yaw)
                .frame(width: geometry.size.width, height: geometry.size.height)
                .contentShape(Rectangle())
                // A UIKit pan that only begins sideways, so a vertical drag
                // fails it and goes to the screen's scroll view (#2803).
                .gesture(
                    SidewaysPan { dx in
                        let start = dragStart ?? turn
                        dragStart = start
                        turn = start + PoseTurn.degrees(forDrag: dx, width: geometry.size.width)
                    } onEnded: {
                        dragStart = nil
                    }
                )
                .onTapGesture(count: 2) { turn = 0 }
        }
        .accessibilityElement()
        .accessibilityLabel(PoseFigureCopy.figureLabel(name))
        .accessibilityValue(PoseTurn.viewName(yaw: yaw))
        .accessibilityAdjustableAction { direction in
            switch direction {
            case .increment: turn += PoseTurn.step
            case .decrement: turn -= PoseTurn.step
            @unknown default: break
            }
        }
    }
}

/// A pan that begins only when the drag is more sideways than vertical. A
/// SwiftUI DragGesture, even a simultaneous one, takes the touches from an
/// enclosing List, so a vertical drag over the figure scrolled nothing. The
/// List's own pan waits for this one to fail: left to race it, the scroll
/// pan won any drag that didn't start with a hold, so the figure never
/// turned (#2806).
private struct SidewaysPan: UIGestureRecognizerRepresentable {
    var onChanged: (CGFloat) -> Void
    var onEnded: () -> Void

    func makeCoordinator(converter: CoordinateSpaceConverter) -> Coordinator { Coordinator() }

    func makeUIGestureRecognizer(context: Context) -> UIPanGestureRecognizer {
        let pan = UIPanGestureRecognizer()
        pan.delegate = context.coordinator
        return pan
    }

    func handleUIGestureRecognizerAction(_ recognizer: UIPanGestureRecognizer, context: Context) {
        switch recognizer.state {
        case .began, .changed: onChanged(recognizer.translation(in: recognizer.view).x)
        case .ended, .cancelled, .failed: onEnded()
        default: break
        }
    }

    final class Coordinator: NSObject, UIGestureRecognizerDelegate {
        func gestureRecognizerShouldBegin(_ recognizer: UIGestureRecognizer) -> Bool {
            guard let pan = recognizer as? UIPanGestureRecognizer else { return true }
            let translation = pan.translation(in: pan.view)
            return PoseTurn.isSideways(CGSize(width: translation.x, height: translation.y))
        }

        func gestureRecognizer(
            _ recognizer: UIGestureRecognizer,
            shouldBeRequiredToFailBy other: UIGestureRecognizer
        ) -> Bool {
            (other.view as? UIScrollView)?.panGestureRecognizer === other
        }

        /// On the iOS 26 simulator a quick sideways drag still went to the
        /// scroll pan despite the requirement above, so this pan may also
        /// recognize alongside it and turn the figure (#2806).
        func gestureRecognizer(
            _ recognizer: UIGestureRecognizer,
            shouldRecognizeSimultaneouslyWith other: UIGestureRecognizer
        ) -> Bool {
            (other.view as? UIScrollView)?.panGestureRecognizer === other
        }
    }
}

/// How dragging and VoiceOver turn a figure (ADR 065).
enum PoseTurn {
    /// One VoiceOver adjustment.
    static let step: Double = 45

    /// The degrees a horizontal drag of `dx` points turns a figure `width` points wide: a full turn per width.
    static func degrees(forDrag dx: CGFloat, width: CGFloat) -> Double {
        guard width > 0 else { return 0 }
        return Double(dx / width) * 360
    }

    /// Whether a drag is sideways enough to turn the figure rather than scroll the screen.
    static func isSideways(_ translation: CGSize) -> Bool {
        abs(translation.width) > abs(translation.height)
    }

    /// The angle drawn: the pose's default view plus the turn, from −180 up to 180.
    static func yaw(default base: Int, turn: Double) -> Double {
        normalized(Double(base) + turn)
    }

    static func normalized(_ yaw: Double) -> Double {
        let wrapped = (yaw + 180).truncatingRemainder(dividingBy: 360)
        return (wrapped < 0 ? wrapped + 360 : wrapped) - 180
    }

    /// The views a figure is seen from, each 45° on from the last: 0° is its
    /// right side, 90° its front, −90° its back.
    static let viewNames = [
        "side", "front three-quarter", "front", "front three-quarter, other side",
        "other side", "back three-quarter, other side", "back", "back three-quarter",
    ]

    /// The nearest named view to `yaw`.
    static func viewName(yaw: Double) -> String {
        let index = Int((normalized(yaw) / 45).rounded()) % 8
        return viewNames[(index + 8) % 8]
    }
}
