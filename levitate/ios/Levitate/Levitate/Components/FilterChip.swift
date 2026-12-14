import SwiftUI

/// A capsule filter button for a horizontal row of mutually exclusive filters.
struct FilterChip: View {
    let title: String
    let isSelected: Bool
    let action: () -> Void

    var body: some View {
        Button(title, action: action)
            .buttonStyle(.bordered)
            .buttonBorderShape(.capsule)
            .tint(isSelected ? .primary : .secondary)
            .accessibilityAddTraits(isSelected ? .isSelected : [])
    }
}
