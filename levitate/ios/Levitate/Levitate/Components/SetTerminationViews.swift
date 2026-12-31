import SwiftUI

/// "Why short?" on a working set that fell short of its rep target. It
/// opens a menu of the shortfall reasons; picking the chosen one again clears
/// it. Replaces the sheet that opened on logging, so logging never presents a modal.
struct WhyShortChipView: View {
    let set: LoggedSet
    let onToggle: (SetTerminationReason) -> Void

    var body: some View {
        Menu {
            ForEach(WhyShortChip.reasons) { reason in
                Button {
                    onToggle(reason)
                } label: {
                    if set.terminationReason == reason {
                        Label(reason.label, systemImage: "checkmark")
                    } else {
                        Label(reason.label, systemImage: reason.systemImage)
                    }
                }
            }
        } label: {
            Text(WhyShortChip.title(for: set))
                .font(.caption.bold())
                .lineLimit(1)
                .padding(.horizontal, 8)
                .padding(.vertical, 4)
                .background(set.terminationReason == nil ? Color.Theme.warning.opacity(0.15) : Color(.tertiarySystemFill))
                .foregroundStyle(set.terminationReason == nil ? Color.Theme.warning : Color.secondary)
                .clipShape(Capsule()) // capsule: exempt — a menu button
        }
        .accessibilityLabel(WhyShortChip.title(for: set))
        .accessibilityIdentifier("whyShortChip")
    }
}

/// The optional one-tap reasons offered after a working set: Pain always, plus
/// Too easy when the reps went over the target. Tapping a selected one undoes it.
struct SetQuickActions: View {
    let set: LoggedSet
    let onToggle: (SetTerminationReason) -> Void

    var body: some View {
        HStack(spacing: 6) {
            ForEach(set.repOutcome.quickActions) { reason in
                let isSelected = set.terminationReason == reason
                Button {
                    onToggle(reason)
                } label: {
                    Image(systemName: isSelected ? reason.systemImage + ".fill" : reason.systemImage)
                        .font(.caption)
                        .foregroundStyle(isSelected ? Color.Theme.accent : Color.secondary)
                        .frame(minWidth: 28, minHeight: 28)
                }
                .buttonStyle(.borderless)
                .accessibilityLabel(reason.label)
                .accessibilityAddTraits(isSelected ? .isSelected : [])
            }
        }
    }
}
