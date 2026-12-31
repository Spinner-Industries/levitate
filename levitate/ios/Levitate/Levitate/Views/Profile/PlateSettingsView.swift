import SwiftUI

/// The bar weight and plate set the plate calculator loads from, kept
/// per weight unit on this device.
struct PlateSettingsView: View {
    @AppStorage("weightUnit") private var weightUnit = "lb"

    var body: some View {
        PlateSetEditor(unit: weightUnit)
            .id(weightUnit)
            .navigationTitle("Bar & Plates")
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
    }
}

private struct PlateSetEditor: View {
    let unit: String
    @AppStorage private var storedBar: Double
    @AppStorage private var storedPlates: String

    init(unit: String) {
        self.unit = unit
        _storedBar = AppStorage(wrappedValue: 0, PlateMath.barKeyPrefix + unit)
        _storedPlates = AppStorage(wrappedValue: "", PlateMath.platesKeyPrefix + unit)
    }

    private var plates: [Double] { PlateMath.plates(stored: storedPlates, unit: unit) }

    private var bar: Binding<Double> {
        Binding(get: { PlateMath.bar(stored: storedBar, unit: unit) },
                set: { storedBar = max(0, $0) })
    }

    private func isOn(_ plate: Double) -> Binding<Bool> {
        Binding(
            get: { plates.contains(plate) },
            set: { on in
                let updated = on ? plates + [plate] : plates.filter { $0 != plate }
                storedPlates = PlateMath.storedPlates(updated)
            }
        )
    }

    var body: some View {
        List {
            Section("Bar") {
                HStack {
                    TextField("Bar weight", value: bar, format: .number)
                        .keyboardType(.decimalPad)
                        .accessibilityIdentifier("barWeightField")
                    Text(unit).foregroundStyle(.secondary)
                }
            }
            Section {
                ForEach(PlateMath.plateChoices(unit: unit), id: \.self) { plate in
                    Toggle("\(SetQuickFill.format(plate)) \(unit)", isOn: isOn(plate))
                        // The calculator needs at least one plate.
                        .disabled(plates == [plate])
                }
            } header: {
                Text("Plates")
            } footer: {
                Text("Plates you have pairs of. Switch Weight Units in Settings to set up the \(unit == "kg" ? "lb" : "kg") bar and plates.")
            }
            Section {
                Button("Reset to Defaults") {
                    storedBar = 0
                    storedPlates = ""
                }
            }
        }
    }
}
