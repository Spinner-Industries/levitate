import SwiftUI

/// Form row that shows the selected machine and opens a searchable picker sheet.
/// Replaces a menu-style `Picker`, which can't scroll to the bottom of a long catalog.
struct MachineTypePickerRow: View {
    let machines: [MachineType]
    @Binding var selection: String?

    @State private var showPicker = false

    private var selectedMachine: MachineType? {
        machines.first { $0.id == selection }
    }

    var body: some View {
        Button {
            showPicker = true
        } label: {
            HStack {
                Text("Machine")
                    .foregroundStyle(.primary)
                Spacer()
                Text(selectedMachine.map(MachineTypePickerView.label) ?? "None")
                    .foregroundStyle(selectedMachine == nil ? .secondary : .primary)
                    .lineLimit(1)
                Image(systemName: "chevron.right")
                    .font(.caption).foregroundStyle(.tertiary)
            }
        }
        .sheet(isPresented: $showPicker) {
            MachineTypePickerView(machines: machines, selection: $selection)
        }
    }
}

/// Searchable list of machines, split into the user's own and the catalog.
struct MachineTypePickerView: View {
    let machines: [MachineType]
    @Binding var selection: String?

    @Environment(\.dismiss) private var dismiss
    @State private var searchText = ""

    static func label(_ machine: MachineType) -> String {
        machine.brand.map { "\(machine.name) · \($0)" } ?? machine.name
    }

    private var filtered: [MachineType] {
        let query = searchText.trimmingCharacters(in: .whitespaces)
        guard !query.isEmpty else { return machines }
        return machines.filter { machine in
            [machine.name, machine.brand, machine.machineCategory]
                .compactMap { $0 }
                .contains { $0.localizedCaseInsensitiveContains(query) }
        }
    }

    private var filteredMine: [MachineType] { filtered.filter(\.isCustom) }
    private var filteredCatalog: [MachineType] { filtered.filter { !$0.isCustom } }

    var body: some View {
        NavigationStack {
            Group {
                if filtered.isEmpty {
                    ContentUnavailableView(
                        "No Results",
                        systemImage: "magnifyingglass",
                        description: Text("No machines matching \"\(searchText)\".")
                    )
                } else {
                    List {
                        if searchText.isEmpty {
                            Section {
                                row(title: "None", subtitle: nil, id: nil)
                            }
                        }
                        if !filteredMine.isEmpty {
                            Section("My Machines") {
                                ForEach(filteredMine) { machineRow($0) }
                            }
                        }
                        if !filteredCatalog.isEmpty {
                            Section("Catalog") {
                                ForEach(filteredCatalog) { machineRow($0) }
                            }
                        }
                    }
                    .listStyle(.insetGrouped)
                }
            }
            .navigationTitle("Select Machine")
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .searchable(text: $searchText, placement: .navigationBarDrawer(displayMode: .always), prompt: "Search machines")
            .toolbar {
                ToolbarItem(placement: .topBarLeading) {
                    Button("Cancel") { dismiss() }
                }
            }
        }
    }

    private func machineRow(_ machine: MachineType) -> some View {
        let subtitle = [machine.brand, machine.machineCategory]
            .compactMap { $0 }.filter { !$0.isEmpty }.joined(separator: " · ")
        return row(title: machine.name, subtitle: subtitle, id: machine.id)
    }

    private func row(title: String, subtitle: String?, id: String?) -> some View {
        Button {
            selection = id
            dismiss()
        } label: {
            HStack {
                VStack(alignment: .leading, spacing: 2) {
                    Text(title).foregroundStyle(.primary)
                    if let subtitle, !subtitle.isEmpty {
                        Text(subtitle).font(.caption).foregroundStyle(.secondary)
                    }
                }
                Spacer()
                if selection == id {
                    Image(systemName: "checkmark")
                        .foregroundStyle(Color.Theme.accent)
                }
            }
        }
    }
}
