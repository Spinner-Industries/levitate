import SwiftUI
import UIKit

/// What the finish screen's Share hands the share sheet (#2568): the card
/// image and, when the post behind it was made, the session's link.
struct ShareSheetItems: Identifiable {
    let id = UUID()
    let image: UIImage
    let link: URL?

    var activityItems: [Any] {
        var items: [Any] = [image]
        if let link { items.append(link) }
        return items
    }
}

/// The system share sheet, in a sheet of its own. Under `--ui-testing-social`
/// a probe stands in for it and lists what it was given: the system sheet
/// runs out of process, where a UI test cannot read it.
struct ActivityShareSheet: View {
    let items: ShareSheetItems
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        if SocialUITestStub.isEnabled {
            ShareSheetUITestProbe(items: items)
        } else {
            ActivityViewController(items: items.activityItems) { dismiss() }
                .ignoresSafeArea()
                .presentationDetents([.medium, .large])
        }
    }
}

private struct ActivityViewController: UIViewControllerRepresentable {
    let items: [Any]
    let onDone: () -> Void

    func makeUIViewController(context: Context) -> UIActivityViewController {
        let controller = UIActivityViewController(activityItems: items, applicationActivities: nil)
        // Done or cancelled, the sheet holding it goes too.
        controller.completionWithItemsHandler = { _, _, _, _ in onDone() }
        return controller
    }

    func updateUIViewController(_ controller: UIActivityViewController, context: Context) {}
}

private struct ShareSheetUITestProbe: View {
    let items: ShareSheetItems
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        NavigationStack {
            List {
                Text("\(items.activityItems.count) items")
                    .accessibilityIdentifier("sharedItemCount")
                Image(uiImage: items.image)
                    .resizable()
                    .scaledToFit()
                    .frame(height: 120)
                    .accessibilityLabel("Shared image")
                    .accessibilityIdentifier("sharedImage")
                if let link = items.link {
                    Text(link.absoluteString)
                        .accessibilityIdentifier("sharedLink")
                }
            }
            .navigationTitle("Share Sheet")
            .bugReportToolbarItem()
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Close") { dismiss() }
                }
            }
        }
    }
}
