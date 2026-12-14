import SwiftUI

/// Shows an exercise's laterality as its icon and moves to the next value on
/// tap. `allowsSingleSide` adds left only and right only to the cycle, for a
/// workout exercise; an exercise definition cycles bilateral ↔ unilateral.
struct LateralityButton: View {
    @Binding var laterality: Laterality
    let allowsSingleSide: Bool

    var body: some View {
        Button {
            laterality = laterality.next(allowingSides: allowsSingleSide)
        } label: {
            // Fixed icon size inside a fixed 44-pt target, so no state shifts layout.
            Image(laterality.iconName)
                .resizable()
                .scaledToFit()
                .frame(width: 28, height: 28)
                .foregroundStyle(Color.Theme.accent)
                .frame(width: 44, height: 44)
                .contentShape(Rectangle())
        }
        .buttonStyle(.borderless)
        .accessibilityLabel(laterality.accessibilityLabel)
        .accessibilityHint("Tap to change")
        .accessibilityIdentifier("lateralityButton")
    }
}

/// A form row: "Sides", what the current value means, and the button.
/// Laid out by hand rather than with LabeledContent: in a Form, LabeledContent
/// prefixes its label onto the control's, so the button read "Sides, Both
/// sides" and swallowed the row (#2087). `.contain` keeps "Sides" and the
/// button separate. The value text is hidden because the button's label says it.
struct LateralityRow: View {
    @Binding var laterality: Laterality
    let allowsSingleSide: Bool

    var body: some View {
        HStack(spacing: 4) {
            Text("Sides")
            Spacer()
            Text(laterality.accessibilityLabel)
                .foregroundStyle(.secondary)
                .accessibilityHidden(true)
            LateralityButton(laterality: $laterality, allowsSingleSide: allowsSingleSide)
        }
        .accessibilityElement(children: .contain)
    }
}
