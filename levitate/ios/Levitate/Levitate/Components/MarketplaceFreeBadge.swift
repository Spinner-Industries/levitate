import SwiftUI

struct MarketplaceFreeBadge: View {
    var body: some View {
        Text("Free")
            .font(.caption2.weight(.semibold))
            .padding(.horizontal, 7)
            .padding(.vertical, 2)
            .background(Color.Theme.success.opacity(0.15))
            .foregroundStyle(Color.Theme.success)
            .clipShape(Capsule())
            .accessibilityLabel("Free")
    }
}
