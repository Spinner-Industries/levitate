import SwiftUI

/// A first workout tour callout: a short tip whose arrow points at the
/// control it describes. It is laid out next to that control rather than over
/// it, so it never covers it, and a tap dismisses it.
struct TourCallout: View {
    enum Arrow {
        case up, down
    }

    let text: String
    let arrow: Arrow
    /// Where along the callout the arrow sits, under or over its control.
    var arrowAlignment: HorizontalAlignment = .center
    let onDismiss: () -> Void

    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    var body: some View {
        Button(action: onDismiss) {
            VStack(alignment: arrowAlignment, spacing: 0) {
                if arrow == .up {
                    pointer.rotationEffect(.degrees(180))
                }
                HStack(alignment: .firstTextBaseline, spacing: Theme.Spacing.small) {
                    Image(systemName: "lightbulb.fill")
                    Text(text)
                        .multilineTextAlignment(.leading)
                        .fixedSize(horizontal: false, vertical: true)
                        .frame(maxWidth: .infinity, alignment: .leading)
                    Image(systemName: "xmark")
                        .font(.caption.bold())
                }
                .font(.subheadline)
                .padding(Theme.Spacing.medium)
                .background(Color.Theme.accent, in: RoundedRectangle(cornerRadius: Theme.Radius.medium))
                if arrow == .down {
                    pointer
                }
            }
            .foregroundStyle(Color.Theme.onTint)
        }
        .buttonStyle(.plain)
        .accessibilityLabel("Tip: \(text)")
        .accessibilityHint("Double-tap to dismiss.")
        .transition(reduceMotion ? .opacity : .opacity.combined(with: .scale(scale: 0.95)))
    }

    private var pointer: some View {
        TourCalloutPointer()
            .fill(Color.Theme.accent)
            .frame(width: 18, height: 9)
            .padding(.horizontal, Theme.Spacing.large)
            .accessibilityHidden(true)
    }
}

/// The callout's arrow, pointing down.
private struct TourCalloutPointer: Shape {
    func path(in rect: CGRect) -> Path {
        Path { path in
            path.move(to: CGPoint(x: rect.minX, y: rect.minY))
            path.addLine(to: CGPoint(x: rect.maxX, y: rect.minY))
            path.addLine(to: CGPoint(x: rect.midX, y: rect.maxY))
            path.closeSubpath()
        }
    }
}
