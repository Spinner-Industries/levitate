import SwiftUI
import UIKit

/// Presents the report sheet for the toolbar button.
///
/// The sheet is presented in the app's window, over whatever is on top, so its
/// text field gets the keyboard as usual.
final class BugReporter: NSObject, UIAdaptivePresentationControllerDelegate {
    static let shared = BugReporter()
    static let showButtonKey = "showBugButton"

    /// True while the report sheet is up, so a second tap doesn't stack another.
    private(set) var isPresenting = false

    private weak var appWindow: UIWindow?
    private weak var sheet: UIViewController?

    /// Remembers the app's window, to screenshot and present over. Safe to call again.
    func attach(to window: UIWindow) {
        appWindow = window
    }

    /// Screenshots the app as it is, then opens the report sheet over it.
    func present() {
        guard !isPresenting, let appWindow, var top = appWindow.rootViewController else { return }
        while let presented = top.presentedViewController, !presented.isBeingDismissed {
            top = presented
        }
        let image = BugReportScreenshot.capture(appWindow)
        let sheet = UIHostingController(rootView: BugReportSheet(
            screenshot: image,
            screenshotJPEG: BugReportScreenshot.encode(image)
        ) { [weak self] in
            self?.dismiss()
        })
        sheet.presentationController?.delegate = self
        self.sheet = sheet
        isPresenting = true
        top.present(sheet, animated: true)
    }

    private func dismiss() {
        sheet?.dismiss(animated: true)
        isPresenting = false
    }

    func presentationControllerDidDismiss(_ presentationController: UIPresentationController) {
        isPresenting = false
    }
}

/// Hands the window it ends up in to `onWindow`: for the bug reporter, and to
/// tell that Home's tip came up.
struct AppWindowReader: UIViewRepresentable {
    let onWindow: (UIWindow) -> Void

    func makeUIView(context: Context) -> ReaderView {
        let view = ReaderView()
        view.onWindow = onWindow
        return view
    }

    func updateUIView(_ uiView: ReaderView, context: Context) {}

    final class ReaderView: UIView {
        var onWindow: ((UIWindow) -> Void)?

        override func didMoveToWindow() {
            super.didMoveToWindow()
            if let window { onWindow?(window) }
        }
    }
}
