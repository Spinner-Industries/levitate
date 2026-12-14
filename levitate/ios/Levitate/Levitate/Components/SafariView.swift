import SafariServices
import SwiftUI

/// An in-app Safari sheet, so reading a paper doesn't leave the app.
struct SafariView: UIViewControllerRepresentable {
    let url: URL

    func makeUIViewController(context: Context) -> SFSafariViewController {
        SFSafariViewController(url: url)
    }

    func updateUIViewController(_ controller: SFSafariViewController, context: Context) {}
}

/// A URL to present with `.sheet(item:)`.
struct SafariLink: Identifiable {
    let url: URL
    var id: String { url.absoluteString }
}
