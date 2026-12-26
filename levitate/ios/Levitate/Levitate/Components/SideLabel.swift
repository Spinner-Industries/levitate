import SwiftUI

/// "L" or "R" beside a set field, as wide as its letter needs at any text size.
struct SideLabel: View {
    let side: String
    @ScaledMetric(relativeTo: .caption) private var width: CGFloat = 14

    init(_ side: String) { self.side = side }

    var body: some View {
        Text(side)
            .font(.caption.bold())
            .foregroundStyle(.secondary)
            .fixedSize()
            .frame(minWidth: width)
    }
}
