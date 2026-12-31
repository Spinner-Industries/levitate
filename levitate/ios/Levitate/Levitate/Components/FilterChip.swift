import SwiftUI

/// The app's one filter chip: a capsule button in a horizontal row of filters.
struct FilterChip: View {
    let title: String
    var systemImage: String? = nil
    let isSelected: Bool
    /// Shows an x: tapping the chip clears the filter it names.
    var clears = false
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            HStack(spacing: 4) {
                if let systemImage {
                    Image(systemName: systemImage)
                        .accessibilityHidden(true)
                }
                Text(title)
                if clears {
                    Image(systemName: "xmark")
                        .font(.caption2)
                        .accessibilityHidden(true)
                }
            }
        }
        .filterChipStyle(isSelected: isSelected)
        .accessibilityAddTraits(isSelected ? .isSelected : [])
    }
}

extension View {
    /// `FilterChip`'s look, for a chip that opens a menu instead of acting on a tap.
    func filterChipStyle(isSelected: Bool) -> some View {
        buttonStyle(.bordered)
            .buttonBorderShape(.capsule)
            .tint(isSelected ? .primary : .secondary)
    }
}
