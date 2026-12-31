import SwiftUI
import XCTest
@testable import Levitate

/// A fork names its provider class in `EXTENSION_PROVIDER`; the app finds it by
/// that name and shows its tabs.
@MainActor
final class AppExtensionsTests: XCTestCase {
    func testLoadsAProviderByClassName() {
        let tabs = AppExtensions.load(className: "TestExtensionProvider")
        XCTAssertEqual(tabs.map(\.id), ["test"])
        XCTAssertEqual(tabs.map(\.title.description), ["Test"])
        XCTAssertEqual(tabs.map(\.systemImage), ["star"])
    }

    func testAnEmptyNameGivesNoTabs() {
        XCTAssertTrue(AppExtensions.load(className: "").isEmpty)
    }

    func testAnUnknownNameGivesNoTabs() {
        XCTAssertTrue(AppExtensions.load(className: "Levitate.NoSuchProvider").isEmpty)
    }

    func testAClassThatIsNotAProviderGivesNoTabs() {
        XCTAssertTrue(AppExtensions.load(className: "NSObject").isEmpty)
    }

    /// The app's tabs are those of the provider its Info.plist names: none, as it ships.
    func testTheAppReadsItsProviderFromTheInfoPlist() throws {
        let name = try XCTUnwrap(Bundle.main.object(forInfoDictionaryKey: "LevitateExtensionProvider") as? String)
        XCTAssertFalse(name.contains("$("), "EXTENSION_PROVIDER is not set")
        XCTAssertEqual(AppExtensions.tabs.map(\.id), AppExtensions.load(className: name).map(\.id))
    }
}

@MainActor
@objc(TestExtensionProvider)
final class TestExtensionProvider: NSObject, AppExtensionProvider {
    var tabs: [ExtensionTab] {
        [ExtensionTab(id: "test", title: "Test", systemImage: "star") { Text("Test") }]
    }
}
