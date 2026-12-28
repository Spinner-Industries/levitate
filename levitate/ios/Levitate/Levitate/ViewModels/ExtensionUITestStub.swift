import SwiftUI

/// A fork's provider under `--ui-testing-extension-tab`, found by class name as
/// one named in `EXTENSION_PROVIDER` is, with one tab.
@objc(ExtensionUITestStub)
final class ExtensionUITestStub: NSObject, AppExtensionProvider {
    static let className = "ExtensionUITestStub"

    static var isEnabled: Bool {
        ProcessInfo.processInfo.arguments.contains("--ui-testing-extension-tab")
    }

    var tabs: [ExtensionTab] {
        [ExtensionTab(id: "ui-testing", title: "Extension", systemImage: "puzzlepiece.extension") {
            Text("Extension tab content")
                .navigationTitle("Extension")
                .bugReportToolbarItem()
                .navigationBarTitleDisplayMode(.inline)
        }]
    }
}
