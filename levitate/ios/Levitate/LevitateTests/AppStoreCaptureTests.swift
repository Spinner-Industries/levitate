import XCTest
@testable import Levitate

/// `-appStoreScreenshots` drops the staging tint, and only in the Staging build.
final class AppStoreCaptureTests: XCTestCase {
    func testFlagIsIgnoredOutsideTheStagingBuild() throws {
        try XCTSkipIf(QALaunchToken.isCompiledIn, "Staging build honours the flag")
        XCTAssertFalse(AppStoreCapture.isActive(arguments: ["Levitate", AppStoreCapture.argument]))
    }

    func testFlagIsReadInTheStagingBuild() throws {
        try XCTSkipUnless(QALaunchToken.isCompiledIn, "only the Staging build honours the flag")
        XCTAssertTrue(AppStoreCapture.isActive(arguments: ["Levitate", AppStoreCapture.argument]))
        XCTAssertFalse(AppStoreCapture.isActive(arguments: ["Levitate"]))
    }
}
