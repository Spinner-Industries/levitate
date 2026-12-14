import XCTest
import Foundation
import AuthKit
@testable import Levitate

final class LateralityTests: XCTestCase {

    // MARK: - Cycle

    func testCycleVisitsBothSidesWhenSidesAreAllowed() {
        var value = Laterality.bilateral
        var visited: [Laterality] = []
        for _ in 0..<4 {
            value = value.next(allowingSides: true)
            visited.append(value)
        }
        XCTAssertEqual(visited, [.unilateral, .left, .right, .bilateral])
    }

    func testCycleTogglesBilateralAndUnilateralWithoutSides() {
        XCTAssertEqual(Laterality.bilateral.next(allowingSides: false), .unilateral)
        XCTAssertEqual(Laterality.unilateral.next(allowingSides: false), .bilateral)
        XCTAssertEqual(Laterality.left.next(allowingSides: false), .bilateral)
        XCTAssertEqual(Laterality.right.next(allowingSides: false), .bilateral)
    }

    // MARK: - Presentation

    func testIconNames() {
        XCTAssertEqual(Laterality.allCases.map(\.iconName), ["barbell", "dumbbell", "dumbbell-left", "dumbbell-right"])
    }

    func testAccessibilityLabels() {
        XCTAssertEqual(Laterality.allCases.map(\.accessibilityLabel),
                       ["Both sides", "Each side separately", "Left side only", "Right side only"])
    }

    func testHelpers() {
        XCTAssertEqual(Laterality.allCases.map(\.isBilateral), [true, false, false, false])
        XCTAssertEqual(Laterality.allCases.map(\.isSingleSide), [false, false, true, true])
        XCTAssertEqual(Laterality(isBilateral: true), .bilateral)
        XCTAssertEqual(Laterality(isBilateral: false), .unilateral)
    }

    func testSettingIsBilateralKeepsAPinnedSide() {
        XCTAssertEqual(Laterality.left.settingIsBilateral(false), .left)
        XCTAssertEqual(Laterality.right.settingIsBilateral(false), .right)
        XCTAssertEqual(Laterality.unilateral.settingIsBilateral(false), .unilateral)
        XCTAssertEqual(Laterality.bilateral.settingIsBilateral(false), .unilateral)
        XCTAssertEqual(Laterality.left.settingIsBilateral(true), .bilateral)
    }

    // MARK: - Decoding

    func testExerciseDecodesLaterality() throws {
        let exercise = try decode(Exercise.self, Self.exerciseJSON(#""laterality": "unilateral", "is_bilateral": true"#))
        XCTAssertEqual(exercise.laterality, .unilateral, "laterality wins over is_bilateral")
        XCTAssertFalse(exercise.isBilateral)
    }

    func testExerciseFallsBackToIsBilateral() throws {
        XCTAssertEqual(try decode(Exercise.self, Self.exerciseJSON(#""is_bilateral": true"#)).laterality, .bilateral)
        XCTAssertEqual(try decode(Exercise.self, Self.exerciseJSON(#""is_bilateral": false"#)).laterality, .unilateral)
    }

    func testUnknownLateralityFallsBackToIsBilateral() throws {
        let exercise = try decode(Exercise.self, Self.exerciseJSON(#""laterality": "alternating", "is_bilateral": false"#))
        XCTAssertEqual(exercise.laterality, .unilateral)
    }

    func testWorkoutExerciseDecodesASide() throws {
        let exercise = try decode(WorkoutExercise.self, Self.workoutExerciseJSON(#""laterality": "left", "is_bilateral": false"#))
        XCTAssertEqual(exercise.laterality, .left)
        XCTAssertFalse(exercise.isBilateral)
        XCTAssertEqual(exercise.exerciseName, "Lunge")
        XCTAssertEqual(exercise.isOptional, false)
    }

    func testWorkoutExerciseFallsBackToIsBilateral() throws {
        XCTAssertEqual(try decode(WorkoutExercise.self, Self.workoutExerciseJSON(#""is_bilateral": false"#)).laterality, .unilateral)
        XCTAssertEqual(try decode(WorkoutExercise.self, Self.workoutExerciseJSON(#""is_bilateral": true"#)).laterality, .bilateral)
    }

    func testSlotOptionDecodesWithAndWithoutLaterality() throws {
        let option = #"{"exercise_id": "ex-1", "name": "Lunge", "equipment_type": "dumbbell", "resistance_type": "weight", "weight_type": "dumbbell", "is_custom": false, %@}"#
        let withKey = try decode(MovementSlotOption.self, String(format: option, #""laterality": "unilateral", "is_bilateral": false"#))
        XCTAssertEqual(withKey.laterality, .unilateral)
        let without = try decode(MovementSlotOption.self, String(format: option, #""is_bilateral": true"#))
        XCTAssertEqual(without.laterality, .bilateral)
    }

    func testCachedWorkoutExerciseKeepsItsSide() throws {
        let exercise = try decode(WorkoutExercise.self, Self.workoutExerciseJSON(#""laterality": "right", "is_bilateral": false"#))
        let cached = try JSONDecoder().decode(WorkoutExercise.self, from: JSONEncoder().encode(exercise))
        XCTAssertEqual(cached.laterality, .right)
    }

    func testCorrectingIsBilateralMidSessionKeepsASide() throws {
        var exercise = try decode(WorkoutExercise.self, Self.workoutExerciseJSON(#""laterality": "left", "is_bilateral": false"#))
        exercise.isBilateral = false
        XCTAssertEqual(exercise.laterality, .left)
        exercise.isBilateral.toggle()
        XCTAssertEqual(exercise.laterality, .bilateral)
        exercise.isBilateral.toggle()
        XCTAssertEqual(exercise.laterality, .unilateral)
    }

    func testSlotResolutionCopiesTheOptionsLaterality() throws {
        let slot = try decode(WorkoutExercise.self, Self.workoutExerciseJSON(#""laterality": "bilateral", "is_bilateral": true"#))
        let option = MovementSlotOption(exerciseId: "ex-1", name: "Lunge", equipmentType: "dumbbell",
                                        resistanceType: "weight", weightType: "dumbbell",
                                        laterality: .unilateral, isCustom: false)
        XCTAssertEqual(slot.resolvingSlot(choosing: option).laterality, .unilateral)
    }

    // MARK: - Requests

    func testAddExerciseToWorkoutSendsLateralityAndDerivedIsBilateral() async throws {
        defer { LateralityURLProtocolMock.requestHandler = nil }
        var body: [String: Any] = [:]
        LateralityURLProtocolMock.requestHandler = { request in
            body = try Self.jsonBody(from: request)
            return (Self.response(for: request), Data(Self.workoutExerciseJSON(#""laterality": "left", "is_bilateral": false"#).utf8))
        }

        let created = try await makeClient().addExerciseToWorkout(
            workoutId: "workout-1", movementId: nil, movementName: "Lunge", exerciseName: "Lunge",
            exerciseType: "set", section: "main", suggestedSets: 3, suggestedReps: 10,
            resistanceType: nil, weightType: nil, laterality: .left,
            suggestedDuration: nil, suggestedDistance: nil, distanceUnit: nil, notes: nil
        )

        XCTAssertEqual(body["laterality"] as? String, "left")
        XCTAssertEqual(body["is_bilateral"] as? Bool, false)
        XCTAssertEqual(created.laterality, .left)
    }

    func testCreateExerciseSendsLateralityAndDerivedIsBilateral() async throws {
        defer { LateralityURLProtocolMock.requestHandler = nil }
        var body: [String: Any] = [:]
        LateralityURLProtocolMock.requestHandler = { request in
            body = try Self.jsonBody(from: request)
            return (Self.response(for: request), Data(Self.exerciseJSON(#""laterality": "bilateral", "is_bilateral": true"#).utf8))
        }

        _ = try await makeClient().createExercise(
            name: "Squat", movementId: nil, movementName: "Squat", exerciseType: "set",
            suggestedSets: nil, suggestedReps: nil, resistanceType: nil, weightType: nil, bandTypeId: nil,
            laterality: .bilateral, suggestedDuration: nil, suggestedDistance: nil, distanceUnit: nil, notes: nil
        )

        XCTAssertEqual(body["laterality"] as? String, "bilateral")
        XCTAssertEqual(body["is_bilateral"] as? Bool, true)
    }

    // MARK: - Fixtures

    private func decode<T: Decodable>(_ type: T.Type, _ json: String) throws -> T {
        try JSONDecoder().decode(type, from: Data(json.utf8))
    }

    private static func exerciseJSON(_ lateralityFields: String) -> String {
        #"""
        {"id": "ex-1", "name": "Lunge", "movement_id": null, "movement_name": "Lunge", "exercise_type": "set",
         "is_custom": false, "catalog_status": "approved", "created_at": "2026-01-01T00:00:00Z", \#(lateralityFields)}
        """#
    }

    private static func workoutExerciseJSON(_ lateralityFields: String) -> String {
        #"""
        {"id": "we-1", "workout_id": "workout-1", "movement_id": null, "movement_name": "Lunge",
         "exercise_name": "Lunge", "exercise_type": "set", "section": "main", "section_id": null,
         "sort_order": 0, "has_photo": false, \#(lateralityFields)}
        """#
    }

    private func makeClient() -> APIClient {
        let configuration = URLSessionConfiguration.ephemeral
        configuration.protocolClasses = [LateralityURLProtocolMock.self]
        return APIClient(baseURL: "https://example.test", session: URLSession(configuration: configuration))
    }

    private static func response(for request: URLRequest) -> HTTPURLResponse {
        HTTPURLResponse(url: request.url!, statusCode: 200, httpVersion: nil,
                        headerFields: ["Content-Type": "application/json"])!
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
}

private final class LateralityURLProtocolMock: URLProtocol {
    static var requestHandler: ((URLRequest) throws -> (HTTPURLResponse, Data))?

    override class func canInit(with request: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }

    override func startLoading() {
        guard let handler = Self.requestHandler else {
            XCTFail("LateralityURLProtocolMock.requestHandler was not set")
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
