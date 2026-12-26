import SwiftUI

extension View {
    /// The background of a bar pinned above a tab's list with
    /// `safeAreaInset(edge: .top)`. It stops at the bar's own top edge: a plain
    /// `.background(.bar)` runs on up under the navigation bar, where its
    /// material covers the large title.
    func pinnedBarBackground() -> some View {
        background(.bar, ignoresSafeAreaEdges: .horizontal)
    }
}
