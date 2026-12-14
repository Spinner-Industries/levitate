import SwiftUI

/// Presents a catalog list (exercises, movements) in its own navigation stack,
/// so its detail screens push inside the sheet rather than onto the caller's
/// stack, which already routes the same value types to the user's own detail
/// screens.
struct CatalogBrowserSheet<Content: View>: View {
    let title: String
    @ViewBuilder let content: Content

    @Environment(\.dismiss) private var dismiss

    var body: some View {
        NavigationStack {
            content
                .navigationTitle(title)
                .bugReportToolbarItem()
                .navigationBarTitleDisplayMode(.inline)
                .toolbar {
                    ToolbarItem(placement: .topBarLeading) {
                        Button("Done") { dismiss() }
                    }
                }
        }
    }
}
