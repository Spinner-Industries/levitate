import SwiftUI
import UIKit

/// A system search bar laid out in the view itself, for a list shown under a
/// sub-tab bar. `.searchable` there fails: Train and Library swap their
/// sub-tabs' views under a `switch`, and the stack only takes search from its
/// root content. In Train the field never appeared; in Library a change of
/// sub-tab blanked the large title, and later the field (#293).
struct InlineSearchBar: UIViewRepresentable {
    @Binding var text: String
    let prompt: String

    func makeUIView(context: Context) -> UISearchBar {
        let bar = UISearchBar()
        bar.searchBarStyle = .minimal
        bar.placeholder = prompt
        bar.autocapitalizationType = .none
        bar.delegate = context.coordinator
        return bar
    }

    func updateUIView(_ bar: UISearchBar, context: Context) {
        context.coordinator.text = $text
        if bar.text != text { bar.text = text }
        bar.placeholder = prompt
    }

    func sizeThatFits(_ proposal: ProposedViewSize, uiView: UISearchBar, context: Context) -> CGSize? {
        CGSize(width: proposal.width ?? uiView.intrinsicContentSize.width,
               height: uiView.sizeThatFits(UIView.layoutFittingCompressedSize).height)
    }

    func makeCoordinator() -> Coordinator { Coordinator(text: $text) }

    final class Coordinator: NSObject, UISearchBarDelegate {
        var text: Binding<String>

        init(text: Binding<String>) { self.text = text }

        func searchBar(_ searchBar: UISearchBar, textDidChange searchText: String) {
            text.wrappedValue = searchText
        }

        func searchBarTextDidBeginEditing(_ searchBar: UISearchBar) {
            searchBar.setShowsCancelButton(true, animated: true)
        }

        func searchBarTextDidEndEditing(_ searchBar: UISearchBar) {
            searchBar.setShowsCancelButton(false, animated: true)
        }

        func searchBarSearchButtonClicked(_ searchBar: UISearchBar) {
            searchBar.resignFirstResponder()
        }

        func searchBarCancelButtonClicked(_ searchBar: UISearchBar) {
            searchBar.text = ""
            text.wrappedValue = ""
            searchBar.resignFirstResponder()
        }
    }
}
