import SwiftUI

/// A local view-model pairing a muscle name with its primary/secondary assignment.
struct SelectedMuscle: Identifiable {
    let id = UUID()
    let name: String
    var isPrimary: Bool

    var muscleLink: MuscleLink { MuscleLink(name: name, isPrimary: isPrimary) }
}

/// A sheet that lists all available muscles grouped by muscle group.
/// Muscles already in `selected` are hidden. Tapping a row calls `onSelect` and dismisses.
struct MuscleSelectorSheet: View {
    @Environment(\.dismiss) private var dismiss

    let muscles: [Muscle]
    let selected: Set<String>
    var onSelect: (Muscle) -> Void

    @State private var searchText = ""

    private var grouped: [(group: String, muscles: [Muscle])] {
        let available = muscles.filter {
            !selected.contains($0.name) &&
            (searchText.isEmpty || $0.name.localizedCaseInsensitiveContains(searchText))
        }
        let dict = Dictionary(grouping: available) { $0.muscleGroup }
        return dict.sorted { $0.key < $1.key }
                   .map { (group: $0.key, muscles: $0.value.sorted { $0.name < $1.name }) }
    }

    var body: some View {
        NavigationStack {
            Group {
                if grouped.isEmpty {
                    ContentUnavailableView(
                        "No Muscles",
                        systemImage: AppIcon.muscle.systemImage,
                        description: Text(searchText.isEmpty ? "All muscles already selected." : "No results for \"\(searchText)\".")
                    )
                } else {
                    List {
                        ForEach(grouped, id: \.group) { section in
                            Section(section.group) {
                                ForEach(section.muscles) { muscle in
                                    Button {
                                        onSelect(muscle)
                                        dismiss()
                                    } label: {
                                        Text(muscle.name)
                                            .foregroundStyle(.primary)
                                    }
                                }
                            }
                        }
                    }
                }
            }
            .searchable(text: $searchText, prompt: "Search muscles")
            .navigationTitle("Select Muscle")
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarLeading) {
                    Button("Cancel") { dismiss() }
                }
            }
        }
    }
}
