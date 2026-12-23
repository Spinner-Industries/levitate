import SwiftUI

/// − and + beside a set's reps or weight field (#2346). Each press steps once on
/// touch-down, like `UIStepper`; held, it keeps stepping, faster the longer it's held.
struct QuickStepper: View {
    @Binding var text: String
    /// "reps" or "weight": names the buttons for VoiceOver and UI tests.
    let noun: String
    let step: Double
    /// "L" or "R" on a unilateral exercise's rows.
    var side: String? = nil

    var body: some View {
        HStack(spacing: 6) {
            QuickStepButton(systemImage: "minus", label: Self.label("Decrease", noun: noun, side: side),
                            identifier: Self.identifier("Minus", noun: noun, side: side)) {
                text = SetQuickFill.stepped(text, by: -step)
            }
            QuickStepButton(systemImage: "plus", label: Self.label("Increase", noun: noun, side: side),
                            identifier: Self.identifier("Plus", noun: noun, side: side)) {
                text = SetQuickFill.stepped(text, by: step)
            }
        }
        .fixedSize()
        // Beside a field, grown past this they'd crowd it out; the glyphs need no more.
        .dynamicTypeSize(...DynamicTypeSize.xxxLarge)
    }

    static func label(_ verb: String, noun: String, side: String?) -> String {
        switch side {
        case "L": return "\(verb) left \(noun)"
        case "R": return "\(verb) right \(noun)"
        default:  return "\(verb) \(noun)"
        }
    }

    static func identifier(_ suffix: String, noun: String, side: String?) -> String {
        "\(noun)\(side ?? "")\(suffix)"
    }
}

/// One − or + that steps on touch-down and repeats while held. `isLarge` is
/// the set logging card's size, beside its big reps and weight fields.
struct QuickStepButton: View {
    let systemImage: String
    let label: String
    let identifier: String
    var isLarge = false
    let action: () -> Void

    @State private var holdTask: Task<Void, Never>?
    @ScaledMetric(relativeTo: .body) private var size: CGFloat = 32

    var body: some View {
        Image(systemName: systemImage)
            .font(isLarge ? .title3.weight(.bold) : .body.weight(.semibold))
            .foregroundStyle(Color.Theme.accent)
            .frame(width: isLarge ? 44 : size, height: isLarge ? 52 : size)
            .background(Color(.tertiarySystemFill))
            .clipShape(RoundedRectangle(cornerRadius: isLarge ? 10 : 8))
            .contentShape(Rectangle())
            // A Button only fires on release, so it can't repeat while held.
            .onLongPressGesture(minimumDuration: .infinity, perform: {}, onPressingChanged: pressingChanged)
            .accessibilityRepresentation {
                Button(label, action: action)
                    .accessibilityIdentifier(identifier)
            }
            .onDisappear { holdTask?.cancel() }
    }

    private func pressingChanged(_ pressing: Bool) {
        holdTask?.cancel()
        holdTask = nil
        guard pressing else { return }
        action()
        holdTask = Task {
            var repeats = 0
            while true {
                do {
                    try await Task.sleep(for: SetQuickFill.holdInterval(afterRepeats: repeats))
                } catch {
                    return
                }
                action()
                repeats += 1
            }
        }
    }
}
