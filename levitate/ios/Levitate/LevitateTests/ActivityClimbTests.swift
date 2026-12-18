import XCTest
@testable import Levitate

/// A day of climbing's climbs: decoded with the activity, summed up for its
/// history row, and each worded for the detail screen.
final class ActivityClimbTests: XCTestCase {

    private func climb(
        _ route: String = "Route", grade: String? = "5.10a", type: String = "sport", style: String? = "lead",
        leadStyle: String? = "redpoint", pitches: Int = 1, notes: String? = nil, url: String? = nil
    ) -> ActivityClimb {
        ActivityClimb(id: UUID().uuidString, position: 0, routeName: route, grade: grade, routeType: type, style: style,
                      leadStyle: leadStyle, pitches: pitches, lengthMeters: nil, location: nil, notes: notes,
                      stars: nil, externalURL: url)
    }

    func testDecodesAnActivityWithItsClimbs() throws {
        let json = """
        {"id":"a1","user_id":"u1","sport":"climbing","name":"Climbing: Red Rock","started_at":"2026-10-10T12:00:00Z",
         "local_date":"2026-10-10","duration_seconds":null,"moving_seconds":null,"distance_meters":null,
         "elevation_gain_meters":null,"notes":null,"source":"mountain_project","external_id":"2026-10-10|Nevada",
         "external_url":null,"client_id":null,"created_at":"2026-10-10T12:00:00Z","updated_at":"2026-10-10T12:00:00Z",
         "climbs":[{"id":"c1","activity_id":"a1","position":0,"route_name":"Crimson Chrysalis","grade":"5.8",
           "route_type":"trad","style":"lead","lead_style":"onsight","pitches":9,"length_meters":304.8,
           "location":"Nevada > Southern Nevada > Red Rock","notes":"Long day.","stars":4,
           "external_url":"https://www.mountainproject.com/route/105732281/crimson-chrysalis"}]}
        """
        let a = try JSONDecoder().decode(Activity.self, from: Data(json.utf8))
        XCTAssertEqual(a.climbList.count, 1)
        let c = a.climbList[0]
        XCTAssertEqual(c.routeName, "Crimson Chrysalis")
        XCTAssertEqual(c.pitches, 9)
        XCTAssertEqual(c.lengthMeters, 304.8)
        XCTAssertEqual(c.leadStyle, "onsight")
        XCTAssertEqual(c.routeURL, URL(string: "https://www.mountainproject.com/route/105732281/crimson-chrysalis"))
    }

    func testAnActivityWithoutClimbsDecodes() throws {
        let json = """
        {"id":"a1","sport":"cycling","name":"Ride","started_at":"2026-12-15T07:00:00Z","local_date":"2026-12-15",
         "duration_seconds":3600,"moving_seconds":null,"distance_meters":null,"elevation_gain_meters":null,
         "notes":null,"source":"manual","external_id":null,"external_url":null}
        """
        let a = try JSONDecoder().decode(Activity.self, from: Data(json.utf8))
        XCTAssertEqual(a.climbList, [], "a cached activity from before climbs still reads")
        XCTAssertNil(ClimbFormat.summary(a.climbList))
    }

    func testGradesOrderWithinTheirScale() {
        let yds = ["5.6", "5.9", "5.9+", "5.10a", "5.10-", "5.10b", "5.10", "5.10c", "5.10+", "5.10d", "5.11a", "5.12a PG13"]
        for (lower, higher) in zip(yds, yds.dropFirst()) {
            XCTAssertGreaterThan(ClimbFormat.gradeRank(higher)!.rank, ClimbFormat.gradeRank(lower)!.rank, "\(higher) > \(lower)")
        }
        let v = ["VB", "V0", "V0+", "V3", "V3-4", "V4", "V10"]
        for (lower, higher) in zip(v, v.dropFirst()) {
            XCTAssertGreaterThan(ClimbFormat.gradeRank(higher)!.rank, ClimbFormat.gradeRank(lower)!.rank, "\(higher) > \(lower)")
        }
        XCTAssertEqual(ClimbFormat.gradeRank("5.10a")?.scale, .yds)
        XCTAssertEqual(ClimbFormat.gradeRank("V4")?.scale, .v)
        XCTAssertNil(ClimbFormat.gradeRank("WI4"))
        XCTAssertNil(ClimbFormat.gradeRank(nil))
    }

    func testASendHasAStyleAndNoFallOrAttempt() {
        XCTAssertTrue(climb().isSent)
        XCTAssertTrue(climb(style: "send", leadStyle: nil).isSent)
        XCTAssertTrue(climb(style: "lead", leadStyle: nil).isSent)
        XCTAssertFalse(climb(leadStyle: "fell_hung").isSent)
        XCTAssertFalse(climb(style: "attempt", leadStyle: nil).isSent)
        XCTAssertFalse(climb(style: nil, leadStyle: nil).isSent)
    }

    func testHardestSentIsTheHardestRouteAndBoulderAsWritten() {
        let climbs = [
            climb(grade: "5.11a"),
            climb(grade: "5.12a", leadStyle: "fell_hung"),
            climb(grade: "5.10d"),
            climb(grade: "V4", type: "boulder", style: "send", leadStyle: "flash"),
            climb(grade: "V6", type: "boulder", style: "attempt", leadStyle: nil),
        ]
        XCTAssertEqual(ClimbFormat.hardestSent(climbs), "5.11a, V4")
        XCTAssertEqual(ClimbFormat.hardestSent([climb(grade: "V2", type: "boulder", style: "send", leadStyle: nil)]), "V2")
        XCTAssertNil(ClimbFormat.hardestSent([climb(style: "attempt", leadStyle: nil)]))
        XCTAssertNil(ClimbFormat.hardestSent([]))
    }

    func testSummaryCountsTheClimbsAndNamesTheHardest() {
        XCTAssertEqual(ClimbFormat.summary([climb(grade: "5.11a"), climb(grade: "V4", type: "boulder", style: "send")]),
                       "2 climbs · hardest 5.11a, V4")
        XCTAssertEqual(ClimbFormat.summary([climb(style: "attempt", leadStyle: nil)]), "1 climb")
    }

    func testStyleTypeAndLine() {
        XCTAssertEqual(ClimbFormat.style(climb()), "Lead, redpoint")
        XCTAssertEqual(ClimbFormat.style(climb(style: "send", leadStyle: "flash")), "Send, flash")
        XCTAssertEqual(ClimbFormat.style(climb(style: "top_rope", leadStyle: nil)), "Top rope")
        XCTAssertEqual(ClimbFormat.style(climb(leadStyle: "fell_hung")), "Lead, fell/hung")
        XCTAssertNil(ClimbFormat.style(climb(style: nil, leadStyle: nil)))

        XCTAssertEqual(ClimbFormat.routeType("top_rope"), "Top rope")
        XCTAssertEqual(ClimbFormat.routeType("trad"), "Trad")
        XCTAssertEqual(ClimbFormat.routeType("something_new"), "Other")

        XCTAssertEqual(ClimbFormat.line(climb(grade: "5.8", type: "trad", leadStyle: "onsight", pitches: 9)),
                       "5.8 · Trad · Lead, onsight · 9 pitches")
        XCTAssertEqual(ClimbFormat.line(climb(grade: "5.10a")), "5.10a · Sport · Lead, redpoint · 1 pitch")
        XCTAssertEqual(ClimbFormat.line(climb(grade: "V4", type: "boulder", style: "send", leadStyle: "flash")),
                       "V4 · Boulder · Send, flash")
        XCTAssertEqual(ClimbFormat.line(climb(grade: nil, type: "other", style: nil, leadStyle: nil)), "Other · 1 pitch")
    }

    func testOnlyAWebLinkOpensTheRoute() {
        XCTAssertNotNil(climb(url: "https://www.mountainproject.com/route/1/x").routeURL)
        XCTAssertNil(climb(url: "javascript:alert(1)").routeURL)
        XCTAssertNil(climb(url: nil).routeURL)
    }

    func testMountainProjectRowPointsAtTheWebsite() {
        XCTAssertEqual(MountainProjectImport.websiteURL, WebHost.url("/settings/integrations"))
        XCTAssertEqual(MountainProjectImport.websiteURL.absoluteString, "https://\(WebHost.current)/settings/integrations")
        XCTAssertTrue(MountainProjectImport.explanation.contains("\(WebHost.current)/settings/integrations"))
    }
}
