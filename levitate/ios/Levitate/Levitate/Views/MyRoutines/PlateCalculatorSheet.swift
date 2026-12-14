import SwiftUI

/// The plates for the weight in a bar exercise's field (#2359), with the
/// closest loadable weight when the plates can't make it.
struct PlateCalculatorSheet: View {
    @Binding var weightText: String
    let unit: String
    let weightType: String?
    @AppStorage private var storedBar: Double
    @AppStorage private var storedPlates: String
    @Environment(\.dismiss) private var dismiss

    init(weightText: Binding<String>, unit: String, weightType: String?) {
        _weightText = weightText
        self.unit = unit
        self.weightType = weightType
        _storedBar = AppStorage(wrappedValue: 0, PlateMath.barKeyPrefix + unit)
        _storedPlates = AppStorage(wrappedValue: "", PlateMath.platesKeyPrefix + unit)
    }

    private var bar: Double { PlateMath.bar(stored: storedBar, unit: unit) }
    private var sides: Int { PlateMath.loadedSides(weightType: weightType) }

    private var load: PlateMath.Load? {
        guard let target = Double(weightText), target > 0 else { return nil }
        return PlateMath.load(target: target, bar: bar,
                              plates: PlateMath.plates(stored: storedPlates, unit: unit), sides: sides)
    }

    private func weight(_ value: Double) -> String { "\(SetQuickFill.format(value)) \(unit)" }

    var body: some View {
        NavigationStack {
            List {
                if let load {
                    Section(sides == 1 ? "On the bar" : "Each side") {
                        if load.perSide.isEmpty {
                            Text("Empty bar").foregroundStyle(.secondary)
                        }
                        ForEach(Array(load.perSide.enumerated()), id: \.offset) { _, plate in
                            Label(weight(plate), systemImage: "circle.circle")
                        }
                    }
                    Section {
                        LabeledContent("Bar", value: weight(bar))
                        LabeledContent("Total", value: weight(load.total))
                            .accessibilityIdentifier("plateTotal")
                    }
                    if !load.isExact {
                        Section {
                            Button("Use \(weight(load.total))") {
                                weightText = SetQuickFill.format(load.total)
                                dismiss()
                            }
                            .accessibilityIdentifier("useClosestWeight")
                        } footer: {
                            Text("\(weightText) \(unit) can't be loaded with your plates; \(weight(load.total)) is the closest.")
                        }
                    }
                } else {
                    Text("Enter a weight to see its plates.")
                        .foregroundStyle(.secondary)
                }
                Section {
                } footer: {
                    Text("Change the bar weight and plates in Profile → Equipment → Bar & Plates.")
                }
            }
            .navigationTitle("Plates")
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarTrailing) {
                    Button("Done") { dismiss() }
                        .fontWeight(.semibold)
                }
            }
        }
        .presentationDetents([.medium, .large])
    }
}
