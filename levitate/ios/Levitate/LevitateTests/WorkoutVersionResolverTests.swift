import AuthKit
import XCTest
@testable import Levitate

final class WorkoutVersionResolverTests: XCTestCase {
    func testSucceedsOnTheGivenVersionWithoutResolving() async throws {
        var workoutId = "v1"
        var resolved = 0
        let result = try await WorkoutVersionResolver.onLatest(
            &workoutId,
            resolve: { _ in resolved += 1; return "v2" }
        ) { id in id }
        XCTAssertEqual(result, "v1")
        XCTAssertEqual(workoutId, "v1")
        XCTAssertEqual(resolved, 0)
    }

    func testConflictResolvesTheLatestVersionAndRetriesThere() async throws {
        var workoutId = "v1"
        var attempts: [String] = []
        let result = try await WorkoutVersionResolver.onLatest(
            &workoutId,
            resolve: { _ in "v3" }
        ) { id -> String in
            attempts.append(id)
            if id == "v1" { throw APIError.conflict("stale workout version") }
            return "added to \(id)"
        }
        XCTAssertEqual(result, "added to v3")
        XCTAssertEqual(attempts, ["v1", "v3"])
        // Later calls in the same flow go straight to the latest version.
        XCTAssertEqual(workoutId, "v3")
    }

    func testConflictOnTheLatestVersionIsNotRetried() async {
        var workoutId = "v3"
        var attempts = 0
        do {
            _ = try await WorkoutVersionResolver.onLatest(
                &workoutId,
                resolve: { _ in "v3" }
            ) { _ -> Void in
                attempts += 1
                throw APIError.conflict("section is not empty")
            }
            XCTFail("expected conflict")
        } catch APIError.conflict {
        } catch {
            XCTFail("unexpected error: \(error)")
        }
        XCTAssertEqual(attempts, 1)
    }

    func testOtherErrorsAreNotRetried() async {
        var workoutId = "v1"
        var resolved = 0
        do {
            _ = try await WorkoutVersionResolver.onLatest(
                &workoutId,
                resolve: { _ in resolved += 1; return "v2" }
            ) { _ -> Void in throw URLError(.notConnectedToInternet) }
            XCTFail("expected error")
        } catch {}
        XCTAssertEqual(resolved, 0)
        XCTAssertEqual(workoutId, "v1")
    }

    func testReplacementIsTheNewestVersionAfterAConflictOnAReplacedVersion() async {
        var looked: [String] = []
        let latest = await WorkoutVersionResolver.replacement(
            of: "v1", after: APIError.conflict("This workout has changed since you opened it.")
        ) { id in looked.append(id); return "v3" }
        XCTAssertEqual(latest, "v3")
        XCTAssertEqual(looked, ["v1"])
    }

    func testAConflictOnTheLatestVersionIsNotAReplacement() async {
        // A duplicate name or a non-empty section is a 409 on the newest version.
        let latest = await WorkoutVersionResolver.replacement(
            of: "v3", after: APIError.conflict("A section with that name already exists.")
        ) { _ in "v3" }
        XCTAssertNil(latest)
    }

    func testOtherErrorsAreNotAReplacementAndAreNotLookedUp() async {
        for error: Error in [APIError.httpError(404, "not found"), URLError(.notConnectedToInternet)] {
            let latest = await WorkoutVersionResolver.replacement(of: "v1", after: error) { _ in
                XCTFail("no lookup for \(error)")
                return "v2"
            }
            XCTAssertNil(latest)
        }
    }

    func testAFailedLookupIsNotAReplacement() async {
        let latest = await WorkoutVersionResolver.replacement(
            of: "v1", after: APIError.conflict("stale")
        ) { _ in throw URLError(.timedOut) }
        XCTAssertNil(latest, "the caller reports the original error instead")
    }

    func testLatestOrSameFallsBackWhenTheLookupFails() async {
        let latest = await WorkoutVersionResolver.latestOrSame("v1") { _ in "v4" }
        XCTAssertEqual(latest, "v4")
        let fallback = await WorkoutVersionResolver.latestOrSame("v1") { _ in throw URLError(.timedOut) }
        XCTAssertEqual(fallback, "v1")
        let empty = await WorkoutVersionResolver.latestOrSame("") { _ in XCTFail("no lookup for an empty id"); return "x" }
        XCTAssertEqual(empty, "")
    }
}
