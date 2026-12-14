import SwiftUI

/// Browsing by muscle (#2260): the body map to tap a muscle on. Tapping one
/// calls `onSelect` with its `body_region` and dismisses.
struct MuscleMapPickerSheet: View {
    @Environment(\.dismiss) private var dismiss

    var selected: String?
    var onSelect: (String) -> Void

    var body: some View {
        NavigationStack {
            ScrollView {
                VStack(spacing: 16) {
                    MuscleMapPicker(selected: selected) { region in
                        onSelect(region)
                        dismiss()
                    }
                    .frame(maxHeight: 420)
                    Text("Tap a muscle to list what works it.")
                        .font(.footnote)
                        .foregroundStyle(.secondary)
                }
                .padding()
            }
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

/// The muscle a list is filtered to, as a capsule that clears the filter.
struct MuscleFilterChip: View {
    let region: String
    let onClear: () -> Void

    var body: some View {
        let title = BodyRegion.title(for: region)
        Button(action: onClear) {
            HStack(spacing: 4) {
                Text(title)
                Image(systemName: "xmark")
                    .font(.caption2)
            }
        }
        .buttonStyle(.bordered)
        .buttonBorderShape(.capsule)
        .tint(.primary)
        .accessibilityLabel(SlotDrillDownCopy.clearMuscle(title))
    }
}
