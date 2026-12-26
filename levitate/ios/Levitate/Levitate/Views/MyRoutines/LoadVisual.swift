import SwiftUI

/// A small picture of what to pick up for the weight in the field: the loaded
/// bar for bar exercises, the dumbbells for dumbbell ones.
enum LoadVisualKind {
    case bar, dumbbells

    init?(weightType: String?) {
        if PlateMath.applies(to: weightType) {
            self = .bar
        } else if weightType == "dumbbell" {
            self = .dumbbells
        } else {
            return nil
        }
    }
}

/// The bar with its plates drawn to relative size, from the bar weight and
/// plates saved in Settings → Equipment.
struct BarLoadVisual: View {
    let target: Double
    let unit: String
    let weightType: String?
    @AppStorage private var storedBar: Double
    @AppStorage private var storedPlates: String

    init(target: Double, unit: String, weightType: String?) {
        self.target = target
        self.unit = unit
        self.weightType = weightType
        _storedBar = AppStorage(wrappedValue: 0, PlateMath.barKeyPrefix + unit)
        _storedPlates = AppStorage(wrappedValue: "", PlateMath.platesKeyPrefix + unit)
    }

    private var bar: Double { PlateMath.bar(stored: storedBar, unit: unit) }
    private var sides: Int { PlateMath.loadedSides(weightType: weightType) }
    private var load: PlateMath.Load {
        PlateMath.load(target: target, bar: bar,
                       plates: PlateMath.plates(stored: storedPlates, unit: unit), sides: sides)
    }

    private var caption: String { Self.caption(load, bar: bar, unit: unit, sides: sides) }

    /// What to load, e.g. "45 + 10 each side · 45 lb bar", led by the closest
    /// weight the plates make when they can't make the target.
    static func caption(_ load: PlateMath.Load, bar: Double, unit: String, sides: Int) -> String {
        let barText = "\(SetQuickFill.format(bar)) \(unit) bar"
        let plates = load.perSide.map(SetQuickFill.format).joined(separator: " + ")
        let loaded = load.perSide.isEmpty ? "Just the \(barText)"
            : sides == 1 ? "\(plates) on a \(barText)" : "\(plates) each side · \(barText)"
        return load.isExact ? loaded : "Closest is \(SetQuickFill.format(load.total)) \(unit): \(loaded)"
    }

    var body: some View {
        let plates = load.perSide
        VStack(spacing: 4) {
            HStack(spacing: 0) {
                if sides == 2 { end(plates, mirrored: true) }
                Rectangle().fill(Color(.systemGray2)).frame(minWidth: 40, maxWidth: 110).frame(height: 5)
                end(plates, mirrored: false)
            }
            .frame(height: 56)
            Text(caption)
                .font(.subheadline.weight(.semibold))
                .foregroundStyle(load.isExact ? Color.secondary : Color.Theme.warning)
                .multilineTextAlignment(.center)
        }
        .frame(maxWidth: .infinity)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(caption)
    }

    /// Collar, plates heaviest first, then the sleeve's tip.
    private func end(_ plates: [Double], mirrored: Bool) -> some View {
        let width = Self.plateWidth(count: plates.count)
        let parts = HStack(spacing: 1) {
            RoundedRectangle(cornerRadius: 1).fill(Color(.systemGray)).frame(width: 5, height: 16)
            ForEach(Array(plates.enumerated()), id: \.offset) { _, plate in
                RoundedRectangle(cornerRadius: 4)
                    .fill(Color.Theme.accent)
                    .frame(width: width, height: height(plate))
                    .overlay {
                        Text(SetQuickFill.format(plate))
                            .font(.system(size: 13, weight: .bold).monospacedDigit())
                            .minimumScaleFactor(0.5)
                            .lineLimit(1)
                            .foregroundStyle(Color.Theme.onTint)
                            .padding(.horizontal, 1)
                            .scaleEffect(x: mirrored ? -1 : 1)
                    }
            }
            Rectangle().fill(Color(.systemGray2)).frame(width: 14, height: 9)
        }
        return parts.scaleEffect(x: mirrored ? -1 : 1)
    }

    /// Narrower plates the more are loaded, so each end stays within 120 pt
    /// and a full bar fits a small phone's card.
    static func plateWidth(count: Int) -> CGFloat {
        min(26, 120 / CGFloat(max(count, 1)) - 1)
    }

    private func height(_ plate: Double) -> CGFloat {
        let heaviest: Double = unit == "kg" ? 20 : 45
        return 24 + 32 * min(1, plate / heaviest).squareRoot()
    }
}

/// One dumbbell per weight logged: an L and an R for a unilateral exercise, a
/// pair at half each for a two-dumbbell total (#155), a single one with the
/// full weight otherwise.
struct DumbbellLoadVisual: View {
    struct Hand: Identifiable {
        let id: Int
        /// "L" or "R" when the sides are logged apart.
        let label: String?
        let weight: Double
    }

    let hands: [Hand]
    let unit: String

    /// The dumbbells for each weight field's `loads`: each side's own when
    /// they're logged apart, two at half the one field when it holds a pair's
    /// total, else one carrying the whole weight.
    static func hands(_ loads: [(label: String?, weight: Double)], splitsTotal: Bool) -> [Hand] {
        if splitsTotal, loads.count == 1, loads[0].label == nil {
            return [0, 1].map { Hand(id: $0, label: nil, weight: loads[0].weight / 2) }
        }
        return loads.enumerated().map { Hand(id: $0.offset, label: $0.element.label, weight: $0.element.weight) }
    }

    private var caption: String { Self.caption(hands, unit: unit) }

    /// "One 25 lb dumbbell", "25 lb in each hand", or each side's, e.g. "L 25 lb · R 30 lb".
    static func caption(_ hands: [Hand], unit: String) -> String {
        let weights = hands.map { "\(SetQuickFill.format($0.weight)) \(unit)" }
        if hands.count == 1, hands[0].label == nil { return "One \(weights[0]) dumbbell" }
        if hands.count > 1, Set(weights).count == 1 { return "\(weights[0]) in each hand" }
        return zip(hands, weights).map { "\($0.label ?? "") \($1)" }.joined(separator: " · ")
    }

    var body: some View {
        VStack(spacing: 4) {
            HStack(spacing: 28) {
                ForEach(hands) { dumbbell($0.weight) }
            }
            .frame(height: 44)
            Text(caption)
                .font(.subheadline.weight(.semibold))
                .foregroundStyle(.secondary)
        }
        .frame(maxWidth: .infinity)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(caption)
    }

    private func dumbbell(_ weight: Double) -> some View {
        HStack(spacing: 0) {
            head(outerFirst: true)
            Text(SetQuickFill.format(weight))
                .font(.system(size: 17, weight: .bold).monospacedDigit())
                .lineLimit(1)
                .minimumScaleFactor(0.7)
                .padding(.horizontal, 4)
                .frame(width: 52, height: 24)
                .background(Color(.systemGray4))
            head(outerFirst: false)
        }
    }

    private func head(outerFirst: Bool) -> some View {
        let outer = RoundedRectangle(cornerRadius: 4).fill(Color.Theme.accent).frame(width: 12, height: 32)
        let inner = RoundedRectangle(cornerRadius: 4).fill(Color.Theme.accent).frame(width: 14, height: 44)
        return HStack(spacing: 1) {
            if outerFirst { outer; inner } else { inner; outer }
        }
    }
}
