import XCTest
@testable import Levitate

/// The bundled privacy manifest must agree with the App Store privacy label
/// (`docs/app-store/privacy-label.md`).
final class PrivacyManifestTests: XCTestCase {
    private func collectedDataTypes() throws -> [[String: Any]] {
        let url = try XCTUnwrap(Bundle.main.url(forResource: "PrivacyInfo", withExtension: "xcprivacy"))
        let manifest = try XCTUnwrap(
            PropertyListSerialization.propertyList(from: Data(contentsOf: url), format: nil) as? [String: Any])
        XCTAssertEqual(manifest["NSPrivacyTracking"] as? Bool, false)
        return try XCTUnwrap(manifest["NSPrivacyCollectedDataTypes"] as? [[String: Any]])
    }

    /// The app uploads MetricKit crash reports against the account (ADR 048).
    func testCrashDataIsLinkedForAppFunctionalityWithoutTracking() throws {
        let crash = try XCTUnwrap(collectedDataTypes().first {
            $0["NSPrivacyCollectedDataType"] as? String == "NSPrivacyCollectedDataTypeCrashData"
        })
        XCTAssertEqual(crash["NSPrivacyCollectedDataTypeLinked"] as? Bool, true)
        XCTAssertEqual(crash["NSPrivacyCollectedDataTypeTracking"] as? Bool, false)
        XCTAssertEqual(crash["NSPrivacyCollectedDataTypePurposes"] as? [String],
                       ["NSPrivacyCollectedDataTypePurposeAppFunctionality"])
    }

    /// The APNs token stored against the account (Device ID) and the follow
    /// lists (Contacts, as a social graph) are declared from 1.3.0.
    func testDeviceIDAndContactsAreLinkedForAppFunctionalityWithoutTracking() throws {
        let types = try collectedDataTypes()
        for name in ["NSPrivacyCollectedDataTypeDeviceID", "NSPrivacyCollectedDataTypeContacts"] {
            let type = try XCTUnwrap(types.first { $0["NSPrivacyCollectedDataType"] as? String == name }, name)
            XCTAssertEqual(type["NSPrivacyCollectedDataTypeLinked"] as? Bool, true, name)
            XCTAssertEqual(type["NSPrivacyCollectedDataTypeTracking"] as? Bool, false, name)
            XCTAssertEqual(type["NSPrivacyCollectedDataTypePurposes"] as? [String],
                           ["NSPrivacyCollectedDataTypePurposeAppFunctionality"], name)
        }
    }

    /// Only exit counts leave a metric payload, so Performance Data is never
    /// declared, and every declared type is linked.
    func testEveryDeclaredTypeIsLinkedAndPerformanceDataIsAbsent() throws {
        let types = try collectedDataTypes()
        XCTAssertEqual(types.count, 11)
        XCTAssertFalse(types.contains {
            $0["NSPrivacyCollectedDataType"] as? String == "NSPrivacyCollectedDataTypePerformanceData"
        })
        for type in types {
            XCTAssertEqual(type["NSPrivacyCollectedDataTypeLinked"] as? Bool, true,
                           "\(type["NSPrivacyCollectedDataType"] ?? "?")")
        }
    }
}
