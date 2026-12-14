import XCTest
@testable import Levitate

final class LegalLinksTests: XCTestCase {
    func testSupportUsesHostedSupportPage() {
        XCTAssertEqual(
            LegalLinks.support.absoluteString,
            "https://\(WebHost.current)/support"
        )
    }

    func testWebHostBuildsHTTPSLinks() {
        XCTAssertEqual(WebHost.url("/legal/terms", host: "levitate.example").absoluteString,
                       "https://levitate.example/legal/terms")
    }
}
