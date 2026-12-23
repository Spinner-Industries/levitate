import SwiftUI

/// Compact reps-in-reserve selector (0–5, 5 shown as "5+"), sized to sit inline
/// with the reps/weight/duration fields. Optional: "—" records nothing. Until the
/// user picks a value for the first time it carries a short explainer.
struct RIRPicker: View {
    @Binding var selection: Int?
    var showsLabel = true
    /// False on a unilateral right-side picker, so the explainer appears once per row pair,
    /// and where the caller shows `RIRExplainer` under its rows instead.
    var showsExplainer = true
    @AppStorage("hasSeenRIRExplainer") private var hasSeenExplainer = false

    var body: some View {
        VStack(alignment: .trailing, spacing: 2) {
            HStack(spacing: 4) {
                if showsLabel {
                    Text("RIR").font(.caption).foregroundStyle(.secondary)
                }
                // A Menu with its own label rather than a menu-style Picker: the system
                // picker's label shrinks to a dot when its row is tight (#2117).
                Menu {
                    Picker("Reps in reserve", selection: $selection) {
                        Section(RepsInReserve.explainer) {
                            Text("—").tag(Optional<Int>.none)
                            ForEach(RepsInReserve.values, id: \.self) { n in
                                Text(RepsInReserve.label(n)).tag(Optional<Int>.some(n))
                            }
                        }
                    }
                } label: {
                    HStack(spacing: 2) {
                        Text(selection.map(RepsInReserve.label) ?? "—")
                            .monospacedDigit()
                        Image(systemName: "chevron.up.chevron.down")
                            .imageScale(.small)
                    }
                    .lineLimit(1)
                    .fixedSize()
                }
                .accessibilityLabel("Reps in reserve")
                .accessibilityValue(selection.map(RepsInReserve.label) ?? "None")
            }
            if showsExplainer && !hasSeenExplainer {
                Text(RepsInReserve.explainer)
                    .font(.caption2)
                    .foregroundStyle(.secondary)
                    .multilineTextAlignment(.trailing)
                    .fixedSize(horizontal: false, vertical: true)
                    .frame(width: 140, alignment: .trailing)
            }
        }
        .fixedSize(horizontal: true, vertical: false)
        .onChange(of: selection) { _, newValue in
            if newValue != nil { hasSeenExplainer = true }
        }
    }
}

/// The RIR explainer as a full-width caption, for rows too tight to carry it beside
/// the picker. Shown until the user first picks a value in any RIRPicker.
struct RIRExplainer: View {
    @AppStorage("hasSeenRIRExplainer") private var hasSeenExplainer = false

    var body: some View {
        if !hasSeenExplainer {
            Text(RepsInReserve.explainer)
                .font(.caption2)
                .foregroundStyle(.secondary)
                .frame(maxWidth: .infinity, alignment: .trailing)
                .multilineTextAlignment(.trailing)
        }
    }
}

/// Reps in reserve as a row of segments, always on screen in the input row
/// (#2348); it replaced the sheet that asked before an exercise's final set.
/// Blank records nothing, and tapping the selected value clears it. The input
/// row clears it after every logged set (#767). Logged rows keep `RIRPicker`.
struct RIRSegmentedControl: View {
    @Binding var selection: Int?
    /// "L" or "R" on an exercise logged side by side.
    var side: String? = nil
    @AppStorage("hasSeenRIRExplainer") private var hasSeenExplainer = false
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    @ScaledMetric(relativeTo: .subheadline) private var segmentHeight: CGFloat = 44

    var body: some View {
        // At accessibility sizes the label takes its own line, so the six segments keep the width.
        let layout = dynamicTypeSize.isAccessibilitySize
            ? AnyLayout(VStackLayout(alignment: .leading, spacing: 4))
            : AnyLayout(HStackLayout(spacing: 8))
        layout {
            Text(side.map { "RIR \($0)" } ?? "RIR")
                .font(.caption.bold())
                .foregroundStyle(.secondary)
                .fixedSize()
                .accessibilityHidden(true)
            HStack(spacing: 4) {
                ForEach(RepsInReserve.values, id: \.self) { n in
                    let isSelected = selection == n
                    Button {
                        selection = RepsInReserve.tapped(n, current: selection)
                    } label: {
                        Text(RepsInReserve.label(n))
                            .font(.subheadline.monospacedDigit().bold())
                            .lineLimit(1)
                            .minimumScaleFactor(0.7)
                            .frame(maxWidth: .infinity, minHeight: segmentHeight)
                            .background(isSelected ? Color.Theme.accent : Color(.tertiarySystemFill))
                            .foregroundStyle(isSelected ? Color.Theme.onTint : Color.primary)
                            .clipShape(RoundedRectangle(cornerRadius: 8))
                    }
                    .buttonStyle(.plain)
                    .accessibilityLabel(accessibilityLabel(n))
                    .accessibilityAddTraits(isSelected ? .isSelected : [])
                    .accessibilityIdentifier("rir\(side ?? "")-\(n)")
                }
            }
        }
        .onChange(of: selection) { _, newValue in
            if newValue != nil { hasSeenExplainer = true }
        }
    }

    private func accessibilityLabel(_ n: Int) -> String {
        let value = "\(RepsInReserve.label(n)) reps in reserve"
        switch side {
        case "L": return "Left, \(value)"
        case "R": return "Right, \(value)"
        default:  return value
        }
    }
}
