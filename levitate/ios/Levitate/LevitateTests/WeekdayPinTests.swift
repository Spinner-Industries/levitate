import XCTest
import Foundation
import AuthKit
@testable import Levitate

/// This Week entries pinned to weekdays (#3464): which day each pinned
/// workout shows under, what Today offers, and what reaches the API.
final class WeekdayPinTests: XCTestCase {

    private func queued(_ id: String, weekdays: [Int] = [], done: [Int] = [], skipped: [Int] = [],
                        times: Int = 1) -> QueuedWorkout {
        let json = """
        {"id": "\(id)", "user_id": "u-1", "workout_name": "Workout \(id)", "times_per_week": \(times),
         "week_start": "2026-11-29", "weekdays": \(weekdays), "done_weekdays": \(done),
         "skipped_weekdays": \(skipped)}
        """
        return try! JSONDecoder().decode(QueuedWorkout.self, from: Data(json.utf8))
    }

    /// Wednesday 2026-12-02, noon local: weekday 3.
    private var wednesday: Date {
        var cal = Calendar(identifier: .gregorian)
        cal.timeZone = .current
        return cal.date(from: DateComponents(year: 2026, month: 12, day: 2, hour: 12))!
    }

    // MARK: - Model

    func testAnOlderServerWithoutWeekdaysDecodesUnpinned() throws {
        let json = """
        {"id": "a", "user_id": "u-1", "workout_name": "A", "week_start": "2026-11-29"}
        """
        let item = try JSONDecoder().decode(QueuedWorkout.self, from: Data(json.utf8))
        XCTAssertFalse(item.isPinned)
        XCTAssertEqual(item.weekdays, [])
        XCTAssertEqual(item.doneWeekdays, [])
        XCTAssertEqual(item.skippedWeekdays, [])
    }

    func testAPinnedDayIsOpenUntilDoneOrSkipped() {
        let item = queued("a", weekdays: [1, 3, 5], done: [1], skipped: [5], times: 3)
        XCTAssertTrue(item.isPinned)
        XCTAssertFalse(item.isOpen(onWeekday: 1), "done")
        XCTAssertTrue(item.isOpen(onWeekday: 3))
        XCTAssertFalse(item.isOpen(onWeekday: 5), "skipped")
        XCTAssertFalse(item.isOpen(onWeekday: 2), "not pinned")
    }

    func testPinnedDaysLabelNamesEachDayInWeekOrder() {
        var cal = Calendar(identifier: .gregorian)
        cal.locale = Locale(identifier: "en_US")
        XCTAssertEqual(queued("a", weekdays: [1, 4]).pinnedDaysLabel(calendar: cal), "Mon, Thu")
        XCTAssertEqual(queued("b", weekdays: [0, 6]).pinnedDaysLabel(calendar: cal), "Sun, Sat")
        XCTAssertEqual(queued("c").pinnedDaysLabel(calendar: cal), "")
    }

    /// A pinned entry's caption is its days, not "3× per week".
    func testAPinnedEntrysCaptionIsItsDays() {
        var cal = Calendar(identifier: .gregorian)
        cal.locale = Locale(identifier: "en_US")
        XCTAssertEqual(queued("a", weekdays: [1, 3, 5], times: 3).scheduleCaption(calendar: cal), "Mon, Wed, Fri")
        XCTAssertEqual(queued("b", times: 3).scheduleCaption(calendar: cal), "3× per week")
        XCTAssertEqual(queued("c").scheduleCaption(calendar: cal), "")
    }

    // MARK: - Week

    func testWeekdayIsSundayZeroInTheLocalCalendar() {
        XCTAssertEqual(ScheduleWeek.weekday(wednesday), 3)
        XCTAssertEqual(ScheduleWeek.weekday(wednesday.addingTimeInterval(-3 * 86_400)), 0)
    }

    func testTodayOffersOnlyWorkoutsPinnedToTodayAndStillOpen() {
        let items = [
            queued("wed", weekdays: [1, 3]),
            queued("wedDone", weekdays: [3], done: [3]),
            queued("wedSkipped", weekdays: [3, 5], skipped: [3]),
            queued("thu", weekdays: [4]),
            queued("unpinned"),
        ]
        XCTAssertEqual(ScheduleWeek.pinnedToday(items, now: wednesday).map(\.id), ["wed"])
    }

    func testTheWeekListsEachLaterDaysPinnedWorkoutsUnderThatDay() {
        let items = [
            queued("monThu", weekdays: [1, 4]),
            queued("thuSat", weekdays: [4, 6]),
            queued("satSkipped", weekdays: [6], skipped: [6]),
            queued("wed", weekdays: [3]),
            queued("unpinned"),
        ]
        let days = ScheduleWeek.pinnedDays(items, includesToday: false, now: wednesday)
        XCTAssertEqual(days.map(\.weekday), [4, 6], "Monday has passed, Wednesday is today's")
        XCTAssertEqual(days.first?.items.map(\.id), ["monThu", "thuSat"])
        XCTAssertEqual(days.last?.items.map(\.id), ["thuSat"])
        XCTAssertEqual(days.first.map { ScheduleWeek.dayKey($0.date) }, "2026-12-03")
    }

    func testTheWeekCanStartWithToday() {
        let days = ScheduleWeek.pinnedDays([queued("wed", weekdays: [3])], includesToday: true, now: wednesday)
        XCTAssertEqual(days.map(\.weekday), [3])
    }

    // MARK: - Editor

    func testPinnedDaysSetHowOftenAnEntryRuns() {
        XCTAssertEqual(QueuedWorkoutEditor.timesPerWeek(weekdays: [1, 3, 5], chosen: 1), 3)
        XCTAssertEqual(QueuedWorkoutEditor.timesPerWeek(weekdays: [], chosen: 2), 2)
    }

    func testTheWeekdayChoiceRunsSundayToSaturdayWithFullNames() {
        var cal = Calendar(identifier: .gregorian)
        cal.locale = Locale(identifier: "en_US")
        let days = WeekdayPicker.days(calendar: cal)
        XCTAssertEqual(days.map(\.weekday), Array(0...6))
        XCTAssertEqual(days.first?.name, "Sunday")
        XCTAssertEqual(days[1].short, "Mon")
    }
}

/// The weekdays reach the This Week endpoints, and a log carries the device's
/// weekday so it settles the pinned day it was done on.
@MainActor
final class WeekdayPinRequestTests: XCTestCase {
    private static let item = """
    {"id": "q1", "user_id": "u-1", "workout_name": "Upper", "week_start": "2026-11-29", "weekdays": [1, 4]}
    """

    func testCreateSendsTheWeekdays() async throws {
        defer { WeekdayPinURLProtocolMock.requestHandler = nil }
        var sent: [String: Any] = [:]
        WeekdayPinURLProtocolMock.requestHandler = { request in
            sent = try Self.json(request)
            return Self.response(for: request, status: 201, body: Self.item)
        }
        let saved = try await Self.client().createQueuedWorkout(workoutId: nil, workoutName: "Upper", weekdays: [1, 4])
        XCTAssertEqual(sent["weekdays"] as? [Int], [1, 4])
        XCTAssertEqual(saved.weekdays, [1, 4])
    }

    func testUpdateWithoutWeekdaysLeavesThemOut() async throws {
        defer { WeekdayPinURLProtocolMock.requestHandler = nil }
        var sent: [String: Any] = [:]
        WeekdayPinURLProtocolMock.requestHandler = { request in
            sent = try Self.json(request)
            return Self.response(for: request, body: Self.item)
        }
        _ = try await Self.client().updateQueuedWorkout(id: "q1", repeatWeekly: true, timesPerWeek: 2, sortOrder: 0, notes: nil)
        XCTAssertNil(sent["weekdays"], "nil keeps the entry's days on the server")

        _ = try await Self.client().updateQueuedWorkout(id: "q1", repeatWeekly: true, timesPerWeek: 2, sortOrder: 0,
                                                        notes: nil, weekdays: [])
        XCTAssertEqual(sent["weekdays"] as? [Int], [], "an empty list unpins")
    }

    func testSkipSendsTheWeekday() async throws {
        defer { WeekdayPinURLProtocolMock.requestHandler = nil }
        WeekdayPinURLProtocolMock.requestHandler = { request in
            XCTAssertEqual(request.httpMethod, "POST")
            XCTAssertEqual(request.url?.path, "/queued-workouts/q1/skip")
            XCTAssertEqual(try Self.json(request)["weekday"] as? Int, 4)
            return Self.response(for: request, body: Self.item)
        }
        _ = try await Self.client().skipQueuedWorkoutDay(id: "q1", weekday: 4)
    }

    func testALogCarriesTheDevicesWeekday() async throws {
        defer { WeekdayPinURLProtocolMock.requestHandler = nil }
        var sent: [String: Any] = [:]
        WeekdayPinURLProtocolMock.requestHandler = { request in
            sent = try Self.json(request)
            return Self.response(for: request, status: 400, body: "")
        }
        _ = try? await Self.client().createWorkoutLog(workoutID: "w1", scheduledWorkoutID: nil, durationSeconds: 60,
                                                       sessionMode: "youLead", notes: nil, sets: [])
        XCTAssertEqual(sent["local_weekday"] as? Int, ScheduleWeek.weekday(Date()))
    }

    private static func client() -> APIClient {
        let configuration = URLSessionConfiguration.ephemeral
        configuration.protocolClasses = [WeekdayPinURLProtocolMock.self]
        return APIClient(baseURL: "https://example.test", session: URLSession(configuration: configuration))
    }

    private static func json(_ request: URLRequest) throws -> [String: Any] {
        var data = request.httpBody ?? Data()
        if data.isEmpty, let stream = request.httpBodyStream {
            stream.open()
            defer { stream.close() }
            var buffer = [UInt8](repeating: 0, count: 4096)
            while stream.hasBytesAvailable {
                let n = stream.read(&buffer, maxLength: buffer.count)
                if n <= 0 { break }
                data.append(buffer, count: n)
            }
        }
        return try XCTUnwrap(JSONSerialization.jsonObject(with: data) as? [String: Any])
    }

    private static func response(for request: URLRequest, status: Int = 200, body: String) -> (HTTPURLResponse, Data) {
        let response = HTTPURLResponse(url: request.url!, statusCode: status, httpVersion: nil, headerFields: ["Content-Type": "application/json"])!
        return (response, Data(body.utf8))
    }
}

private final class WeekdayPinURLProtocolMock: URLProtocol {
    static var requestHandler: ((URLRequest) throws -> (HTTPURLResponse, Data))?

    override class func canInit(with request: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }

    override func startLoading() {
        do {
            let (response, data) = try XCTUnwrap(Self.requestHandler)(request)
            client?.urlProtocol(self, didReceive: response, cacheStoragePolicy: .notAllowed)
            client?.urlProtocol(self, didLoad: data)
            client?.urlProtocolDidFinishLoading(self)
        } catch {
            client?.urlProtocol(self, didFailWithError: error)
        }
    }

    override func stopLoading() {}
}
