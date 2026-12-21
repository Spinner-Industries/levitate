import XCTest
import Foundation
import AuthKit
@testable import Levitate

final class WorkoutSectionOrderingTests: XCTestCase {
    func testOrderedSectionsPreserveCustomNamesAndUseSortOrder() {
        let sections = [
            WorkoutSection(id: "cooldown", name: "Cooldown", sortOrder: 2),
            WorkoutSection(id: "strength", name: "Heavy Strength", sortOrder: 1),
            WorkoutSection(id: "warmup", name: "Warmup", sortOrder: 0),
        ]

        let ordered = WorkoutSection.ordered(sections)

        XCTAssertEqual(ordered.map(\.id), ["warmup", "strength", "cooldown"])
        XCTAssertEqual(ordered.map(\.name), ["Warmup", "Heavy Strength", "Cooldown"])
    }

    func testMovingSectionsProducesContiguousSortOrder() {
        let sections = [
            WorkoutSection(id: "warmup", name: "Warmup", sortOrder: 0),
            WorkoutSection(id: "strength", name: "Strength", sortOrder: 1),
            WorkoutSection(id: "cooldown", name: "Cooldown", sortOrder: 2),
        ]

        let moved = WorkoutSection.moving(sections, from: IndexSet(integer: 2), to: 0)

        XCTAssertEqual(moved.map(\.id), ["cooldown", "warmup", "strength"])
        XCTAssertEqual(moved.map(\.sortOrder), [0, 1, 2])
    }

    func testSelectionUsesDecodedCustomSectionID() {
        let sections = [
            WorkoutSection(id: "main-id", name: "Main", sortOrder: 0),
            WorkoutSection(id: "strength-id", name: "Heavy Strength", sortOrder: 1),
        ]

        XCTAssertEqual(
            WorkoutSection.selectedID(in: sections, sectionId: "strength-id", legacyName: "main"),
            "strength-id"
        )
    }

    func testSelectionFallsBackToLegacyNameThenFirstSection() {
        let sections = [
            WorkoutSection(id: "warmup-id", name: "Warmup", sortOrder: 0),
            WorkoutSection(id: "main-id", name: "Main", sortOrder: 1),
        ]

        XCTAssertEqual(
            WorkoutSection.selectedID(in: sections, sectionId: nil, legacyName: "MAIN"),
            "main-id"
        )
        XCTAssertEqual(
            WorkoutSection.selectedID(in: sections, sectionId: nil, legacyName: "missing"),
            "warmup-id"
        )
    }

    func testNilOrUnmatchedSectionIDRemainsVisibleViaFallback() {
        let sections = [
            WorkoutSection(id: "warmup-id", name: "Warmup", sortOrder: 0),
            WorkoutSection(id: "main-id", name: "Main", sortOrder: 1),
        ]

        XCTAssertEqual(
            WorkoutSection.selectedID(in: sections, sectionId: nil, legacyName: "main"),
            "main-id"
        )
        XCTAssertEqual(
            WorkoutSection.selectedID(in: sections, sectionId: "deleted-id", legacyName: nil),
            "warmup-id"
        )
    }

    func testExerciseRequestsSubmitSectionID() async throws {
        defer { WorkoutSectionURLProtocolMock.requestHandler = nil }
        let client = makeClient()
        var requestNumber = 0
        WorkoutSectionURLProtocolMock.requestHandler = { request in
            requestNumber += 1
            let body = try Self.jsonBody(from: request)
            XCTAssertEqual(body["section_id"] as? String, "custom-section-id")
            XCTAssertEqual(body["section"] as? String, "Custom Section")
            XCTAssertEqual(body["is_optional"] as? Bool, requestNumber == 1)
            let exerciseID = requestNumber == 1 ? "created-id" : "updated-id"
            return Self.response(for: request, status: requestNumber == 1 ? 201 : 200, body: #"""
            {
              "id":"\#(exerciseID)","workout_id":"workout-id","movement_id":null,
              "movement_name":"Squat","exercise_name":"Squat","exercise_type":"set",
              "section":"custom section","section_id":"custom-section-id","sort_order":0,
              "is_bilateral":false,"has_photo":false
            }
            """#)
        }

        _ = try await client.addExerciseToWorkout(
            workoutId: "workout-id", movementId: nil, movementName: "Squat",
            exerciseName: "Squat", exerciseType: "set", section: "Custom Section",
            sectionId: "custom-section-id", suggestedSets: nil, suggestedReps: nil,
            resistanceType: nil, weightType: nil, suggestedDuration: nil,
            suggestedDistance: nil, distanceUnit: nil, notes: nil, isOptional: true
        )
        _ = try await client.updateWorkoutExercise(
            workoutId: "workout-id", exerciseId: "exercise-id", movementId: nil,
            movementName: "Squat", exerciseName: "Squat", exerciseType: "set",
            section: "Custom Section", sectionId: "custom-section-id",
            suggestedSets: nil, suggestedReps: nil, resistanceType: nil, weightType: nil,
            suggestedDuration: nil, suggestedDistance: nil, distanceUnit: nil, notes: nil,
            isOptional: false
        )
    }

    func testSupersetUpdateSubmitsSectionID() async throws {
        defer { WorkoutSectionURLProtocolMock.requestHandler = nil }
        let client = makeClient()
        WorkoutSectionURLProtocolMock.requestHandler = { request in
            XCTAssertEqual(request.url?.path, "/my-workouts/workout-id/supersets/superset-id")
            XCTAssertEqual(request.httpMethod, "PUT")
            let body = try Self.jsonBody(from: request)
            XCTAssertEqual(body["section_id"] as? String, "custom-section-id")
            XCTAssertEqual(body["section"] as? String, "Custom Section")
            XCTAssertEqual(body["group_kind"] as? String, "choice")
            XCTAssertEqual(body["setup_sec"] as? Int, 20)
            return Self.response(for: request, status: 200, body: #"""
            {
              "id":"superset-id","workout_id":"workout-id","name":"Pair",
              "section":"custom section","section_id":"custom-section-id","sort_order":0,
              "rounds":1,"group_kind":"choice","is_optional":false,"rest_between_exercises_sec":0,
              "rest_after_round_sec":60
            }
            """#)
        }

        let updated = try await client.updateSuperset(
            workoutId: "workout-id", supersetId: "superset-id", name: "Pair",
            section: "Custom Section", sectionId: "custom-section-id", groupKind: .choice, rounds: 3,
            isOptional: false, restBetweenExercisesSec: 0, restAfterRoundSec: 60, setupSec: 20
        )

        XCTAssertEqual(updated.sectionId, "custom-section-id")
    }

    func testCreateChoiceGroupSubmitsKindAndExerciseIDs() async throws {
        defer { WorkoutSectionURLProtocolMock.requestHandler = nil }
        let client = makeClient()
        WorkoutSectionURLProtocolMock.requestHandler = { request in
            XCTAssertEqual(request.url?.path, "/my-workouts/workout-id/supersets/with-exercises")
            let body = try Self.jsonBody(from: request)
            XCTAssertEqual(body["group_kind"] as? String, "choice")
            XCTAssertEqual(body["exercise_ids"] as? [String], ["a", "b"])
            XCTAssertEqual(body["setup_sec"] as? Int, 15)
            return Self.response(for: request, status: 201, body: #"{"id":"workout-id","name":"Workout","workout_type":"personalized","default_session_mode":"youLead","default_rest_duration":60,"setup_duration":0,"edit_permission":"full","notes":null,"sport_id":null,"sport_name":null,"exercise_count":0,"root_id":"workout-id","version":1,"sections":[],"exercises":[],"supersets":[]}"#)
        }

        _ = try await client.createSupersetWithExercises(
            workoutId: "workout-id", name: "Pick one", section: "Main",
            sectionId: "main", groupKind: .choice, setupSec: 15, exerciseIds: ["a", "b"]
        )
    }

    func testSectionAPIRequestsAndResponses() async throws {
        defer { WorkoutSectionURLProtocolMock.requestHandler = nil }
        let client = makeClient()
        var requestNumber = 0
        WorkoutSectionURLProtocolMock.requestHandler = { request in
            requestNumber += 1
            switch requestNumber {
            case 1:
                XCTAssertEqual(request.url?.path, "/my-workouts/workout-id/sections")
                XCTAssertEqual(request.httpMethod, "POST")
                XCTAssertEqual(try Self.jsonBody(from: request)["name"] as? String, "Strength")
                XCTAssertEqual(try Self.jsonBody(from: request)["is_optional"] as? Bool, true)
                return Self.response(for: request, status: 201,
                    body: #"{"id":"section-id","name":"Strength","sort_order":3,"is_optional":true}"#)
            case 2:
                XCTAssertEqual(request.url?.path, "/my-workouts/workout-id/sections/section-id")
                XCTAssertEqual(request.httpMethod, "PUT")
                XCTAssertEqual(try Self.jsonBody(from: request)["name"] as? String, "Power")
                XCTAssertEqual(try Self.jsonBody(from: request)["is_optional"] as? Bool, false)
                XCTAssertEqual(try Self.jsonBody(from: request)["session_mode"] as? String, "appLeads")
                return Self.response(for: request, status: 200,
                    body: #"{"id":"section-id","name":"Power","sort_order":3,"session_mode":"appLeads"}"#)
            default:
                XCTAssertEqual(request.url?.path, "/my-workouts/workout-id/sections/reorder")
                XCTAssertEqual(request.httpMethod, "PUT")
                XCTAssertEqual(try Self.jsonBody(from: request)["section_ids"] as? [String], ["section-id", "main-id"])
                return Self.response(for: request, status: 200,
                    body: #"[{"id":"section-id","name":"Power","sort_order":0},{"id":"main-id","name":"Main","sort_order":1}]"#)
            }
        }

        let created = try await client.createWorkoutSection(workoutId: "workout-id", name: "Strength", isOptional: true)
        XCTAssertEqual(created.name, "Strength")
        let renamed = try await client.updateWorkoutSection(workoutId: "workout-id", sectionId: created.id, name: "Power",
                                                            isOptional: false, sessionMode: WorkoutSection.guided)
        XCTAssertEqual(renamed.name, "Power")
        XCTAssertEqual(renamed.sessionMode, "appLeads")
        let reordered = try await client.reorderWorkoutSections(workoutId: "workout-id", sectionIds: ["section-id", "main-id"])
        XCTAssertEqual(reordered.map(\.id), ["section-id", "main-id"])
    }

    // MARK: - How it runs

    func testSectionSessionModeRoundTripsWhenPresent() throws {
        let json = #"{"id":"s","name":"Finisher","sort_order":2,"is_optional":false,"session_mode":"appLeads"}"#
        let section = try JSONDecoder().decode(WorkoutSection.self, from: Data(json.utf8))
        XCTAssertEqual(section.sessionMode, WorkoutSection.guided)

        let again = try JSONDecoder().decode(WorkoutSection.self, from: JSONEncoder().encode(section))
        XCTAssertEqual(again, section)
        XCTAssertEqual(again.sessionMode, "appLeads")
    }

    func testSectionSessionModeIsAthletesChoiceWhenAbsentOrNull() throws {
        for json in [#"{"id":"s","name":"Main","sort_order":0}"#,
                     #"{"id":"s","name":"Main","sort_order":0,"session_mode":null}"#] {
            let section = try JSONDecoder().decode(WorkoutSection.self, from: Data(json.utf8))
            XCTAssertNil(section.sessionMode)
            let again = try JSONDecoder().decode(WorkoutSection.self, from: JSONEncoder().encode(section))
            XCTAssertEqual(again, section)
            XCTAssertNil(again.sessionMode)
        }
    }

    func testSessionModeChipLabels() {
        XCTAssertEqual(WorkoutSection.sessionModeLabel("appLeads"), "Guided")
        XCTAssertEqual(WorkoutSection.sessionModeLabel("youLead"), "Self-paced")
        XCTAssertNil(WorkoutSection.sessionModeLabel(nil))
    }

    func testReorderingAndMergingKeepTheSessionMode() {
        let sections = [
            WorkoutSection(id: "main", name: "Main", sortOrder: 0),
            WorkoutSection(id: "finisher", name: "Finisher", sortOrder: 1, sessionMode: WorkoutSection.guided),
        ]
        let moved = WorkoutSection.moving(sections, from: IndexSet(integer: 1), to: 0)
        XCTAssertEqual(moved.map(\.sessionMode), ["appLeads", nil])
    }

    /// Athlete's choice is sent as an explicit null, which is what clears a
    /// stored mode; an omitted one would leave it.
    func testUpdatingToAthletesChoiceSendsNull() async throws {
        defer { WorkoutSectionURLProtocolMock.requestHandler = nil }
        let client = makeClient()
        WorkoutSectionURLProtocolMock.requestHandler = { request in
            let body = try Self.jsonBody(from: request)
            XCTAssertTrue(body.keys.contains("session_mode"))
            XCTAssertTrue(body["session_mode"] is NSNull)
            return Self.response(for: request, status: 200,
                body: #"{"id":"section-id","name":"Main","sort_order":0,"session_mode":null}"#)
        }

        let updated = try await client.updateWorkoutSection(workoutId: "workout-id", sectionId: "section-id",
                                                            name: "Main", isOptional: false, sessionMode: nil)
        XCTAssertNil(updated.sessionMode)
    }

    func testDeleteSectionPropagatesConflict() async {
        defer { WorkoutSectionURLProtocolMock.requestHandler = nil }
        let client = makeClient()
        WorkoutSectionURLProtocolMock.requestHandler = { request in
            XCTAssertEqual(request.url?.path, "/my-workouts/workout-id/sections/section-id")
            XCTAssertEqual(request.httpMethod, "DELETE")
            return Self.response(for: request, status: 409, body: "section is not empty")
        }

        do {
            try await client.deleteWorkoutSection(workoutId: "workout-id", sectionId: "section-id")
            XCTFail("expected conflict")
        } catch APIError.conflict {
        } catch {
            XCTFail("unexpected error: \(error)")
        }
    }

    func testDeleteSectionWithContentsSendsQuery() async throws {
        defer { WorkoutSectionURLProtocolMock.requestHandler = nil }
        let client = makeClient()
        WorkoutSectionURLProtocolMock.requestHandler = { request in
            XCTAssertEqual(request.url?.path, "/my-workouts/workout-id/sections/section-id")
            XCTAssertEqual(request.url?.query, "contents=delete")
            XCTAssertEqual(request.httpMethod, "DELETE")
            return Self.response(for: request, status: 204, body: "")
        }

        try await client.deleteWorkoutSection(workoutId: "workout-id", sectionId: "section-id",
                                              deletingContents: true)
    }

    private func makeClient() -> APIClient {
        let configuration = URLSessionConfiguration.ephemeral
        configuration.protocolClasses = [WorkoutSectionURLProtocolMock.self]
        return APIClient(baseURL: "https://example.test", session: URLSession(configuration: configuration))
    }

    private static func jsonBody(from request: URLRequest) throws -> [String: Any] {
        let data: Data
        if let httpBody = request.httpBody {
            data = httpBody
        } else {
            let stream = try XCTUnwrap(request.httpBodyStream)
            stream.open()
            defer { stream.close() }
            var streamedBody = Data()
            var buffer = [UInt8](repeating: 0, count: 1024)
            while stream.hasBytesAvailable {
                let count = stream.read(&buffer, maxLength: buffer.count)
                if count < 0 { throw stream.streamError ?? URLError(.cannotDecodeContentData) }
                if count == 0 { break }
                streamedBody.append(contentsOf: buffer.prefix(count))
            }
            data = streamedBody
        }
        return try XCTUnwrap(JSONSerialization.jsonObject(with: data) as? [String: Any])
    }

    private static func response(for request: URLRequest, status: Int, body: String) -> (HTTPURLResponse, Data) {
        (HTTPURLResponse(url: request.url!, statusCode: status, httpVersion: nil,
                         headerFields: ["Content-Type": "application/json"])!, Data(body.utf8))
    }
}

private final class WorkoutSectionURLProtocolMock: URLProtocol {
    static var requestHandler: ((URLRequest) throws -> (HTTPURLResponse, Data))?

    override class func canInit(with request: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }

    override func startLoading() {
        guard let handler = Self.requestHandler else {
            XCTFail("WorkoutSectionURLProtocolMock.requestHandler was not set")
            return
        }
        do {
            let (response, data) = try handler(request)
            client?.urlProtocol(self, didReceive: response, cacheStoragePolicy: .notAllowed)
            client?.urlProtocol(self, didLoad: data)
            client?.urlProtocolDidFinishLoading(self)
        } catch {
            client?.urlProtocol(self, didFailWithError: error)
        }
    }

    override func stopLoading() {}
}
