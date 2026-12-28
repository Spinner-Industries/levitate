import XCTest
@testable import Levitate

/// The API clears a movement's photo when an edit sends an empty one, so a
/// save sends the photo only when the user changed it.
@MainActor
final class EditedPhotoTests: XCTestCase {
    private let current = Data("current".utf8)
    private let chosen = Data("chosen".utf8)

    override func tearDown() {
        EditedPhotoURLProtocolMock.statusCode = 200
        super.tearDown()
    }

    func testAPhotoThatLoadedIsShownAndNotSentAgain() {
        var photo = EditedPhoto()
        photo.finishLoad(.success(current))
        XCTAssertEqual(photo.data, current)
        XCTAssertFalse(photo.isChanged)
        XCTAssertFalse(photo.loadFailed)
    }

    func testAPhotoThatFailedToLoadIsReportedAndNotRemoved() {
        var photo = EditedPhoto()
        photo.finishLoad(.failure(URLError(.notConnectedToInternet)))
        XCTAssertTrue(photo.loadFailed)
        XCTAssertFalse(photo.isChanged)
    }

    func testAChoiceTakenBackAfterAFailedLoadDoesNotRemoveThePhoto() {
        var photo = EditedPhoto()
        photo.finishLoad(.failure(URLError(.notConnectedToInternet)))
        photo.data = chosen
        XCTAssertTrue(photo.isChanged)
        photo.data = nil
        XCTAssertFalse(photo.isChanged)
    }

    func testReplacingOrRemovingALoadedPhotoIsAChange() {
        var photo = EditedPhoto()
        photo.finishLoad(.success(current))
        photo.data = chosen
        XCTAssertTrue(photo.isChanged)
        photo.data = nil
        XCTAssertTrue(photo.isChanged)
    }

    func testAPhotoChosenWhileTheCurrentOneLoadsIsKept() {
        var photo = EditedPhoto()
        photo.data = chosen
        photo.finishLoad(.success(current))
        XCTAssertEqual(photo.data, chosen)
        XCTAssertTrue(photo.isChanged)
    }

    func testACancelledLoadIsNotAFailure() {
        var photo = EditedPhoto()
        photo.finishLoad(.failure(CancellationError()))
        XCTAssertFalse(photo.loadFailed)
    }

    func testFetchReturnsThePhoto() async throws {
        let data = try await fetch(statusCode: 200)
        XCTAssertEqual(data, EditedPhotoURLProtocolMock.body)
    }

    /// An error answer has a body too, which is not a photo.
    func testFetchFailsOnAnErrorStatus() async {
        do {
            _ = try await fetch(statusCode: 500)
            XCTFail("a 500's body was taken as the photo")
        } catch {}
    }

    private func fetch(statusCode: Int) async throws -> Data {
        EditedPhotoURLProtocolMock.statusCode = statusCode
        let configuration = URLSessionConfiguration.ephemeral
        configuration.protocolClasses = [EditedPhotoURLProtocolMock.self]
        return try await EditedPhoto.fetch(from: URL(string: "https://example.test/movements/m1/photo")!,
                                           session: URLSession(configuration: configuration))
    }
}

private final class EditedPhotoURLProtocolMock: URLProtocol {
    static let body = Data("body".utf8)
    static var statusCode = 200

    override class func canInit(with request: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }

    override func startLoading() {
        let response = HTTPURLResponse(url: request.url!, statusCode: Self.statusCode, httpVersion: nil, headerFields: nil)!
        client?.urlProtocol(self, didReceive: response, cacheStoragePolicy: .notAllowed)
        client?.urlProtocol(self, didLoad: Self.body)
        client?.urlProtocolDidFinishLoading(self)
    }

    override func stopLoading() {}
}
