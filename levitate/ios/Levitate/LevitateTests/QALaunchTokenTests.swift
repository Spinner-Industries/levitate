import XCTest
@testable import Levitate

/// Runs under both test schemes: Debug (no `QA_LOGIN`) and Staging (`QA_LOGIN`).
/// Branches on the app module's flag, since `#if` here would read the test
/// target's compilation conditions rather than the app's.
final class QALaunchTokenTests: XCTestCase {
    private let args = ["Levitate", "-qaToken", "header.payload.sig"]

    func testIgnoredWithoutCompilationCondition() throws {
        try XCTSkipIf(QALaunchToken.isCompiledIn, "Staging build carries QA login")
        XCTAssertNil(QALaunchToken.resolve(arguments: args, environment: ["LEVITATE_QA_TOKEN": "env.jwt.sig"]))
    }

    func testReadsLaunchArgument() throws {
        try XCTSkipUnless(QALaunchToken.isCompiledIn, "only the Staging build carries QA login")
        XCTAssertEqual(QALaunchToken.resolve(arguments: args, environment: [:]), "header.payload.sig")
    }

    func testFallsBackToEnvironment() throws {
        try XCTSkipUnless(QALaunchToken.isCompiledIn, "only the Staging build carries QA login")
        XCTAssertEqual(
            QALaunchToken.resolve(arguments: ["Levitate"], environment: ["LEVITATE_QA_TOKEN": "env.jwt.sig"]),
            "env.jwt.sig"
        )
    }

    func testIgnoresMissingOrEmptyValue() throws {
        try XCTSkipUnless(QALaunchToken.isCompiledIn, "only the Staging build carries QA login")
        XCTAssertNil(QALaunchToken.resolve(arguments: ["Levitate", "-qaToken"], environment: [:]))
        XCTAssertNil(QALaunchToken.resolve(arguments: ["Levitate", "-qaToken", " "], environment: ["LEVITATE_QA_TOKEN": ""]))
    }
}
