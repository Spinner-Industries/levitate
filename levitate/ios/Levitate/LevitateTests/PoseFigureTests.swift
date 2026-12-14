import XCTest
import SwiftUI
import UIKit
@testable import Levitate

@MainActor
final class PoseFigureTests: XCTestCase {
    /// The generated back squat (levitate/scripts/gen-poses/poses.json): a load,
    /// tracing the load and the hip.
    static let backSquatJSON = #"""
    {"v": 1, "load": true, "trace": ["load", "hip"], "frames": [
      {"a": [80.0, 145.0], "e": [73.2, 57.8], "h": [80.0, 26.0], "hl": [75.0, 150.0], "k": [80.0, 111.0],
       "load": [77.0, 36.0], "p": [80.0, 77.0], "s": [80.0, 39.0], "t": [92.0, 150.0], "w": [79.7, 39.9]},
      {"a": [80.0, 145.0], "e": [72.1, 96.8], "h": [90.4, 69.7], "hl": [75.0, 150.0], "k": [97.0, 115.6],
       "load": [81.9, 78.5], "p": [63.1, 112.6], "s": [84.9, 81.5], "t": [92.0, 150.0], "w": [86.6, 84.6]}
    ]}
    """#

    private func decodePose(_ json: String) throws -> Pose {
        try JSONDecoder().decode(Pose.self, from: Data(json.utf8))
    }

    private var squat: Pose { get throws { try decodePose(Self.backSquatJSON) } }

    // MARK: Decoding

    func testLiftsAV1PoseOnDecode() throws {
        let pose = try squat
        XCTAssertEqual(pose.load, .barbell)
        XCTAssertEqual(pose.trace, [.load, .hip])
        XCTAssertEqual(pose.yaw, 0)
        XCTAssertEqual(pose.a[.limb(.hip, .right)], SIMD3(80, 77, 88))
        XCTAssertEqual(pose.a[.limb(.hip, .left)], SIMD3(80, 77, 72))
        XCTAssertEqual(pose.b[.limb(.shoulder, .right)], SIMD3(84.9, 81.5, 94))
        XCTAssertEqual(pose.b[.limb(.hand, .left)], SIMD3(86.6, 84.6, 66))
        XCTAssertEqual(pose.b[.head], SIMD3(90.4, 69.7, 80))
        XCTAssertEqual(pose.b[.load], SIMD3(81.9, 78.5, 80))
        XCTAssertEqual(Set(pose.a.points.keys), Set(Pose.Joint.body + [.load]))
        XCTAssertEqual(Pose.Joint.body.count, 17)
    }

    /// The shared v1 → v2 fixture (#2707): the Go and web lifts test against it too.
    func testTheLiftMatchesTheSharedFixture() throws {
        let url = URL(fileURLWithPath: #filePath)
            .deletingLastPathComponent()   // LevitateTests
            .deletingLastPathComponent()   // Levitate (project)
            .deletingLastPathComponent()   // ios
            .deletingLastPathComponent()   // levitate
            .appendingPathComponent("api/internal/db/testdata/lift-fixture.json")
        struct Fixture: Decodable {
            struct Pair: Decodable {
                let name: String
                let v1: Pose
                let v2: Pose
            }
            let pairs: [Pair]
        }
        let fixture = try JSONDecoder().decode(Fixture.self, from: Data(contentsOf: url))
        XCTAssertGreaterThanOrEqual(fixture.pairs.count, 4)
        for pair in fixture.pairs {
            XCTAssertEqual(pair.v1, pair.v2, pair.name)
        }
        XCTAssertTrue(fixture.pairs.contains { !$0.v2.bench.isEmpty }, "the fixture has a bench")
    }

    /// A v2 pose: the squat lifted, with `change` applied to its JSON object.
    private func v2Squat(_ change: (inout [String: Any]) -> Void = { _ in }) throws -> Pose {
        var object = try XCTUnwrap(JSONSerialization.jsonObject(with: JSONEncoder().encode(try squat)) as? [String: Any])
        change(&object)
        return try JSONDecoder().decode(Pose.self, from: JSONSerialization.data(withJSONObject: object))
    }

    func testDecodesAV2PoseWithItsLoadKindAndYaw() throws {
        let pose = try v2Squat { object in
            object["yaw"] = 35
            object["load"] = "dumbbells"
            object["frames"] = self.frames(object).map { frame in
                var f = frame
                f["rload"] = [84.0, 80.0, 98.0]
                f["lload"] = [84.0, 80.0, 62.0]
                f["load"] = nil
                return f
            }
        }
        XCTAssertEqual(pose.yaw, 35)
        XCTAssertEqual(pose.load, .dumbbells)
        XCTAssertEqual(pose.b[.sideLoad(.left)], SIMD3(84, 80, 62))
        XCTAssertNil(pose.b.points[.load])
        XCTAssertEqual(try JSONDecoder().decode(Pose.self, from: JSONEncoder().encode(pose)), pose)
        XCTAssertEqual(try v2Squat { $0["load"] = "single" }.load, .single)
        XCTAssertEqual(try v2Squat { $0["load"] = "anvil" }.load, Pose.Load.none, "an unknown load kind draws without one")
        XCTAssertEqual(try v2Squat { $0["yaw"] = nil }.yaw, 0)
    }

    /// The back squat with `change` applied to its v1 JSON object.
    private func editedSquat(_ change: (inout [String: Any]) -> Void) throws -> Pose {
        var object = try XCTUnwrap(JSONSerialization.jsonObject(with: Data(Self.backSquatJSON.utf8)) as? [String: Any])
        change(&object)
        return try JSONDecoder().decode(Pose.self, from: JSONSerialization.data(withJSONObject: object))
    }

    private func frames(_ object: [String: Any]) -> [[String: Any]] {
        object["frames"] as? [[String: Any]] ?? []
    }

    func testIgnoresUnknownFieldsJointsAndTraces() throws {
        let pose = try editedSquat { object in
            object["rig"] = "wide"
            object["trace"] = ["hip", "knee", "hip"]
            var edited = frames(object)
            edited[0]["foot2"] = [1.0, 2.0]
            object["frames"] = edited
        }
        XCTAssertEqual(pose.trace, [.hip])
        XCTAssertEqual(Set(pose.a.points.keys), Set(Pose.Joint.body + [.load]))
        let v2 = try v2Squat { object in
            object["rig"] = "wide"
            var edited = frames(object)
            edited[1]["tail"] = [1.0, 2.0, 3.0]
            object["frames"] = edited
        }
        XCTAssertEqual(Set(v2.b.points.keys), Set(Pose.Joint.body + [.load]))
    }

    func testRejectsAnotherVersionAMissingJointOrThreeFrames() throws {
        XCTAssertThrowsError(try editedSquat { $0["v"] = 3 })
        XCTAssertThrowsError(try editedSquat { object in
            var edited = frames(object)
            edited[1]["k"] = nil
            object["frames"] = edited
        })
        // With a load, a frame must place it.
        XCTAssertThrowsError(try editedSquat { object in
            var edited = frames(object)
            edited[0]["load"] = nil
            object["frames"] = edited
        })
        XCTAssertThrowsError(try editedSquat { object in
            object["frames"] = frames(object) + [frames(object)[1]]
        })
        // Without a load, no load joint is needed.
        XCTAssertNoThrow(try editedSquat { object in
            object["load"] = false
            object["frames"] = frames(object).map { var f = $0; f["load"] = nil; return f }
        })
        // v2: every one of the 17 joints, with three coordinates, and the load's points.
        XCTAssertThrowsError(try v2Squat { object in
            var edited = frames(object)
            edited[0]["lhl"] = nil
            object["frames"] = edited
        })
        XCTAssertThrowsError(try v2Squat { object in
            var edited = frames(object)
            edited[0]["rk"] = [80.0, 111.0]
            object["frames"] = edited
        })
        XCTAssertThrowsError(try v2Squat { $0["load"] = "dumbbells" })
        // A v2 pose's v1 joints are not its joints.
        XCTAssertThrowsError(try editedSquat { $0["v"] = 2 })
    }

    func testDecodesABenchAndDropsOneItCannotDraw() throws {
        let pose = try editedSquat { $0["bench"] = [[40.0, 115.0], [120.0, 115.0], [130.0, 80.0]] }
        XCTAssertEqual(pose.bench, [SIMD2(40, 115), SIMD2(120, 115), SIMD2(130, 80)])
        XCTAssertEqual(try JSONDecoder().decode(Pose.self, from: JSONEncoder().encode(pose)), pose)

        XCTAssertTrue(try squat.bench.isEmpty)
        XCTAssertTrue(try editedSquat { $0["bench"] = [[40.0, 115.0]] }.bench.isEmpty)
        XCTAssertTrue(try editedSquat { $0["bench"] = "flat" }.bench.isEmpty)
    }

    func testABenchIsOnePadFromTheSideAndExtrudedWhenTurned() {
        let bench: [SIMD2<Double>] = [SIMD2(40, 115), SIMD2(120, 115), SIMD2(130, 80)]
        let side = PoseFigureGeometry.benchParts(bench, at: PoseProjection(yaw: 0))
        XCTAssertEqual(side.pads, [[CGPoint(x: 40, y: 115), CGPoint(x: 120, y: 115), CGPoint(x: 130, y: 80)]])
        XCTAssertTrue(side.edges.isEmpty)
        // Legs drop from the ends of the first segment only.
        XCTAssertEqual(side.legs, [
            [CGPoint(x: 40, y: 115), CGPoint(x: 40, y: 150)],
            [CGPoint(x: 120, y: 115), CGPoint(x: 120, y: 150)],
        ])
        // A pad on the ground has no legs.
        XCTAssertTrue(PoseFigureGeometry.benchParts([SIMD2(40, 149), SIMD2(120, 149)], at: PoseProjection(yaw: 0)).legs.isEmpty)

        let front = PoseFigureGeometry.benchParts(bench, at: PoseProjection(yaw: 90))
        XCTAssertEqual(front.pads.count, 2, "an edge each side of the midline")
        XCTAssertEqual(front.edges.count, 3, "each profile point joined across")
        XCTAssertEqual(front.legs.count, 4)
        XCTAssertEqual(front.edges[0][0].x, 92, accuracy: 1e-9, "12 either side: the left edge on screen-right from the front")
        XCTAssertEqual(front.edges[0][1].x, 68, accuracy: 1e-9)
        XCTAssertTrue(PoseFigureGeometry.benchParts([SIMD2(40, 115)], at: PoseProjection(yaw: 90)).pads.isEmpty)
    }

    func testPreviewFitsTheBenchAndAnIconLeavesItOut() throws {
        let pose = try editedSquat { $0["bench"] = [[2.0, 115.0], [120.0, 115.0]] }
        XCTAssertTrue(PoseFigureView.showsBench(mode: .preview))
        XCTAssertFalse(PoseFigureView.showsBench(mode: .icon))
        let size = CGSize(width: 200, height: 200)
        let preview = PoseFigureDrawing(pose: pose, mode: .preview, size: size)
        XCTAssertLessThanOrEqual(preview.box.minX, 2)
        XCTAssertEqual(PoseFigureDrawing(pose: pose, mode: .icon, size: size).box,
                       PoseFigureDrawing(pose: try squat, mode: .icon, size: size).box)
    }

    func testRoundTripsThroughEncodingAsV2() throws {
        let pose = try squat
        let data = try JSONEncoder().encode(pose)
        let object = try XCTUnwrap(JSONSerialization.jsonObject(with: data) as? [String: Any])
        XCTAssertEqual(object["v"] as? Int, 2)
        XCTAssertEqual(object["load"] as? String, "barbell")
        XCTAssertEqual(try JSONDecoder().decode(Pose.self, from: data), pose)
    }

    func testEveryRequestAsksForV2Poses() {
        XCTAssertEqual(Pose.requestHeaders, ["X-Pose-Version": "2"])
    }

    func testThePatternIconsLiftAndDraw() throws {
        XCTAssertFalse(MovementIcon.patternPoses.isEmpty)
        for (name, pose) in MovementIcon.patternPoses {
            XCTAssertEqual(pose.yaw, 0, name)
            XCTAssertEqual(pose.b[.limb(.knee, .right)].z, 88, name)
            let drawing = PoseFigureDrawing(pose: pose, mode: .icon, size: CGSize(width: 36, height: 36))
            XCTAssertFalse(drawing.box.isEmpty, name)
        }
    }

    func testMovementDecodesItsPoseAndDropsOneItCannotDraw() throws {
        func movement(pose: String) throws -> Movement {
            try JSONDecoder().decode(Movement.self, from: Data("""
            {"id": "m1", "name": "Squat", "category": "Legs", "muscle_targeted": [], "icon": "figure.strengthtraining.traditional",
             "is_custom": false, "catalog_status": "approved", "created_at": "2026-01-01T00:00:00Z", "has_photo": false,
             "pose": \(pose), "pose_source": "movement"}
            """.utf8))
        }
        XCTAssertEqual(try movement(pose: Self.backSquatJSON).pose, try squat)
        XCTAssertEqual(try movement(pose: String(decoding: try JSONEncoder().encode(try squat), as: UTF8.self)).pose, try squat)
        XCTAssertNil(try movement(pose: "null").pose)
        XCTAssertNil(try movement(pose: #"{"v": 2, "frames": []}"#).pose)
    }

    func testExerciseAndFamilyDecodeTheResolvedPose() throws {
        let exercise = try JSONDecoder().decode(Exercise.self, from: Data("""
        {"id": "e1", "name": "Back Squat", "movement_name": "Squat", "exercise_type": "set", "is_bilateral": true,
         "is_custom": false, "catalog_status": "approved", "created_at": "2026-01-01T00:00:00Z",
         "pose": \(Self.backSquatJSON), "pose_source": "family"}
        """.utf8))
        XCTAssertEqual(exercise.pose, try squat)

        let families = try JSONDecoder().decode([ExerciseFamily].self, from: Data("""
        [{"id": "f1", "name": "Back Squat", "movement_id": "m1", "movement_name": "Squat", "versions": [],
          "pose": \(Self.backSquatJSON), "pose_source": "family"},
         {"id": "f2", "name": "Odd", "movement_id": null, "movement_name": null, "versions": [], "pose": {"v": 9}}]
        """.utf8))
        XCTAssertEqual(families.map(\.pose), [try squat, nil])
    }

    // MARK: Projection, depth and the near/far rule

    func testProjectionAtZeroThirtyFiveAndNinetyDegrees() {
        // The right hand, forward of the midline.
        let hand = SIMD3<Double>(100, 70, 94)
        let side = PoseProjection(yaw: 0)
        XCTAssertEqual(side.point(hand), CGPoint(x: 100, y: 70))
        XCTAssertEqual(side.depth(hand), 14, accuracy: 1e-9, "from the side the right side is nearer")
        XCTAssertEqual(side.sideways, 1, accuracy: 1e-9)

        let front = PoseProjection(yaw: 90)
        XCTAssertEqual(front.point(hand).x, 66, accuracy: 1e-9, "from the front the right hand is on screen-left")
        XCTAssertEqual(front.point(hand).y, 70)
        XCTAssertEqual(front.depth(hand), 20, accuracy: 1e-9, "forward is nearer")
        XCTAssertEqual(front.sideways, 0, accuracy: 1e-9)

        let quarter = PoseProjection(yaw: 35)
        let r = 35 * Double.pi / 180
        XCTAssertEqual(quarter.point(hand).x, 80 + 20 * cos(r) - 14 * sin(r), accuracy: 1e-9)
        XCTAssertEqual(quarter.depth(hand), 14 * cos(r) + 20 * sin(r), accuracy: 1e-9)
        XCTAssertEqual(quarter.across(24), 24 * sin(r), accuracy: 1e-9)
    }

    /// A standing frame, symmetrical: each arm `armDz` and each leg `legDz` from the midline.
    private func standing(armDz: Double = 14, legDz: Double = 8) -> Pose.Frame {
        var points: [Pose.Joint: SIMD3<Double>] = [.head: SIMD3(80, 26, 80)]
        let at: [Pose.Part: SIMD2<Double>] = [.shoulder: SIMD2(80, 39), .elbow: SIMD2(80, 59), .hand: SIMD2(80, 78),
                                              .hip: SIMD2(80, 77), .knee: SIMD2(80, 111), .ankle: SIMD2(80, 145),
                                              .heel: SIMD2(75, 150), .toe: SIMD2(92, 150)]
        for (part, xy) in at {
            let dz = PoseFigureGeometry.arm.contains(part) ? armDz : legDz
            points[.limb(part, .right)] = SIMD3(xy.x, xy.y, 80 + dz)
            points[.limb(part, .left)] = SIMD3(xy.x, xy.y, 80 - dz)
        }
        return Pose.Frame(points: points)
    }

    func testTheDeeperLimbIsFarPastFourUnitsAndNearWithin() {
        let g = PoseFigureGeometry.self
        let side = PoseProjection(yaw: 0)
        XCTAssertEqual(g.farSide(of: g.arm, in: standing(), at: side), .left, "from the side, the left is far")
        XCTAssertEqual(g.farSide(of: g.leg, in: standing(), at: side), .left)
        XCTAssertEqual(g.farSide(of: g.arm, in: standing(), at: PoseProjection(yaw: 180)), .right, "turned around, the right")
        XCTAssertNil(g.farSide(of: g.arm, in: standing(), at: PoseProjection(yaw: 90)), "from the front, both near")
        XCTAssertEqual(g.farSide(of: g.arm, in: standing(), at: PoseProjection(yaw: 35)), .left)
        // Arms 1.9 or 2.1 either side: 3.8 apart is within the 4 units, 4.2 past them.
        XCTAssertNil(g.farSide(of: g.arm, in: standing(armDz: 1.9), at: side))
        XCTAssertEqual(g.farSide(of: g.arm, in: standing(armDz: 2.1), at: side), .left)
        XCTAssertEqual(g.farSide(of: g.arm, in: standing(armDz: -2.1), at: side), .right)

        XCTAssertEqual(g.farShift(at: side), g.farOffset)
        XCTAssertEqual(g.farShift(at: PoseProjection(yaw: 90)).dx, 0, accuracy: 1e-9, "no offset from the front")
        XCTAssertEqual(g.farShift(at: PoseProjection(yaw: 60)).dx, g.farOffset.dx / 2, accuracy: 1e-9, "scaled by |cos(yaw)|")
    }

    /// Anywhere the view reads "front" or "back", both arms and both legs are
    /// near, though from 68° the arms are still 10 units apart in depth (#2872).
    func testNoLimbIsFarInTheFrontOrBackView() throws {
        let g = PoseFigureGeometry.self
        let pose = try squat
        for yaw in [67.5, 70, 75, 80, 100, 112.4, -67.5, -75, -90, -112.4] {
            let projection = PoseProjection(yaw: yaw)
            XCTAssertTrue(["front", "back"].contains(PoseTurn.viewName(yaw: yaw)), "\(yaw)")
            for frame in [standing(), pose.a, pose.b] {
                XCTAssertNil(g.farSide(of: g.arm, in: frame, at: projection), "arm at \(yaw)")
                XCTAssertNil(g.farSide(of: g.leg, in: frame, at: projection), "leg at \(yaw)")
            }
        }
        // Just outside it, in the three-quarter views, the deeper side is far again.
        for (yaw, far) in [(67.4, Pose.Side.left), (112.6, .right), (-67.4, .left), (-112.6, .right)] {
            XCTAssertTrue(PoseTurn.viewName(yaw: yaw).contains("three-quarter"), "\(yaw)")
            XCTAssertEqual(g.farSide(of: g.arm, in: standing(), at: PoseProjection(yaw: yaw)), far, "arm at \(yaw)")
            XCTAssertEqual(g.farSide(of: g.leg, in: standing(), at: PoseProjection(yaw: yaw)), far, "leg at \(yaw)")
        }
    }

    func testEachLoadKind() {
        let g = PoseFigureGeometry.self
        var points = standing().points
        points[.load] = SIMD3(94, 80, 80)
        points[.sideLoad(.right)] = SIMD3(94, 80, 98)
        points[.sideLoad(.left)] = SIMD3(94, 80, 62)
        let frame = Pose.Frame(points: points)
        let side = PoseProjection(yaw: 0), front = PoseProjection(yaw: 90)

        XCTAssertNil(g.loadParts(of: frame, load: .none, at: side).bar)
        XCTAssertTrue(g.loadParts(of: frame, load: .none, at: side).rings.isEmpty)

        let barSide = g.loadParts(of: frame, load: .barbell, at: side)
        XCTAssertNil(barSide.bar, "end-on the bar is a point")
        XCTAssertEqual(barSide.rings, [PoseFigureGeometry.Ring(center: CGPoint(x: 94, y: 80), radiusX: 10, radiusY: 10),
                                       PoseFigureGeometry.Ring(center: CGPoint(x: 94, y: 80), radiusX: 10, radiusY: 10)], "v1's one ring")
        let barFront = g.loadParts(of: frame, load: .barbell, at: front)
        let bar = barFront.bar ?? []
        XCTAssertEqual(bar.count, 2, "the bar across the screen")
        // From the front the bar's left end (z 44) is on screen-right, as the left side is.
        XCTAssertEqual(bar.first?.x ?? 0, 116, accuracy: 1e-9)
        XCTAssertEqual(bar.last?.x ?? 0, 44, accuracy: 1e-9)
        XCTAssertEqual(barFront.rings.count, 2, "a plate at each end")
        XCTAssertEqual(barFront.rings[0].radiusX, 1, "edge-on from the front")

        let pair = g.loadParts(of: frame, load: .dumbbells, at: front)
        XCTAssertNil(pair.bar)
        XCTAssertEqual(pair.rings.map(\.center.x), [62, 98].map { CGFloat($0) }, "the right dumbbell on screen-left")
        XCTAssertTrue(pair.rings.allSatisfy { $0.radiusX == g.dumbbellRingRadius && $0.radiusY == g.dumbbellRingRadius })

        let single = g.loadParts(of: frame, load: .single, at: front)
        XCTAssertEqual(single.rings.count, 1)
        XCTAssertEqual(single.rings[0].center.x, 80, accuracy: 1e-9)

        XCTAssertEqual(Pose.Load.dumbbells.traced, .sideLoad(.right), "the load trace follows the right dumbbell")
        XCTAssertNil(Pose.Load.none.traced)
    }

    func testTracesFollowTheHipsMidpointAndTheLoad() throws {
        let drawing = PoseFigureDrawing(pose: try squat, mode: .preview, size: CGSize(width: 100, height: 100))
        let hip = try XCTUnwrap(drawing.traceEnds(.hip))
        XCTAssertEqual(hip.from, SIMD3(80, 77, 80))
        XCTAssertEqual(hip.to, SIMD3(63.1, 112.6, 80))
        XCTAssertEqual(drawing.traceEnds(.load)?.to, SIMD3(81.9, 78.5, 80))
        let unloaded = try editedSquat { object in
            object["load"] = false
            object["frames"] = frames(object).map { var f = $0; f["load"] = nil; return f }
        }
        XCTAssertNil(PoseFigureDrawing(pose: unloaded, mode: .preview, size: CGSize(width: 100, height: 100)).traceEnds(.load))
    }

    // MARK: Interpolation and playback

    func testInterpolationAtStartMiddleAndEnd() throws {
        let pose = try squat
        let start = pose.frame(at: 0), middle = pose.frame(at: 0.5), end = pose.frame(at: 1)
        for joint in Pose.Joint.body + [.load] {
            XCTAssertEqual(start[joint], pose.a[joint], joint.rawValue)
            for axis in 0..<3 {
                XCTAssertEqual(end[joint][axis], pose.b[joint][axis], accuracy: 1e-9, joint.rawValue)
                XCTAssertEqual(middle[joint][axis], (pose.a[joint][axis] + pose.b[joint][axis]) / 2, accuracy: 1e-9, joint.rawValue)
            }
        }
        // A planted joint stays planted.
        XCTAssertEqual(middle[.limb(.ankle, .right)], pose.a[.limb(.ankle, .right)])
    }

    func testLoopEasesAToBAndBackIn2Point4Seconds() {
        XCTAssertEqual(Pose.loopDuration, 2.4)
        XCTAssertEqual(Pose.loopProgress(elapsed: 0), 0, accuracy: 1e-9)
        XCTAssertEqual(Pose.loopProgress(elapsed: 1.2), 1, accuracy: 1e-9)
        XCTAssertEqual(Pose.loopProgress(elapsed: 2.4), 0, accuracy: 1e-9)
        XCTAssertEqual(Pose.loopProgress(elapsed: 0.6), 0.5, accuracy: 1e-9)
        // Symmetrical, and eased: slow at the ends.
        XCTAssertEqual(Pose.loopProgress(elapsed: 0.4), Pose.loopProgress(elapsed: 2.0), accuracy: 1e-9)
        XCTAssertLessThan(Pose.loopProgress(elapsed: 0.1), 0.1 / 0.6 * 0.5)
        XCTAssertEqual(Pose.loopProgress(elapsed: 3.0), Pose.loopProgress(elapsed: 0.6), accuracy: 1e-9)
    }

    func testPreviewAnimatesWithTracesAndReduceMotionHoldsFrameBWithTraces() {
        XCTAssertTrue(PoseFigureView.isAnimating(mode: .preview, reduceMotion: false))
        XCTAssertEqual(PoseFigureView.progress(mode: .preview, reduceMotion: false, elapsed: 0), 0)
        XCTAssertEqual(PoseFigureView.progress(mode: .preview, reduceMotion: false, elapsed: 1.2), 1, accuracy: 1e-9)

        XCTAssertFalse(PoseFigureView.isAnimating(mode: .preview, reduceMotion: true))
        for elapsed in [0, 0.6, 1.9] {
            XCTAssertEqual(PoseFigureView.progress(mode: .preview, reduceMotion: true, elapsed: elapsed), 1)
        }
        XCTAssertTrue(PoseFigureView.showsTraces(mode: .preview))
    }

    func testIconIsAlwaysStillFrameBWithoutTraces() {
        XCTAssertFalse(PoseFigureView.isAnimating(mode: .icon, reduceMotion: false))
        XCTAssertEqual(PoseFigureView.progress(mode: .icon, reduceMotion: false, elapsed: 0.6), 1)
        XCTAssertFalse(PoseFigureView.showsTraces(mode: .icon))
    }

    // MARK: Fit and metrics

    /// The fit box the v1 renderer drew a pose's frame in: its nine joints,
    /// the far limbs offset, the head and load rings, plus padding.
    private func v1FitBox(_ json: String, frame index: Int) throws -> CGRect {
        let object = try XCTUnwrap(JSONSerialization.jsonObject(with: Data(json.utf8)) as? [String: Any])
        let frame = try XCTUnwrap((object["frames"] as? [[String: [Double]]])?[index])
        let g = PoseFigureGeometry.self
        var box = CGRect.null
        func include(_ xy: [Double]?, radius: CGFloat = 0, dx: CGFloat = 0) {
            guard let xy else { return }
            box = box.union(CGRect(x: xy[0] + dx - radius, y: xy[1] - radius, width: radius * 2, height: radius * 2))
        }
        for key in ["h", "s", "e", "w", "p", "k", "a", "hl", "t"] { include(frame[key]) }
        for key in ["s", "e", "w", "p", "k", "a", "hl", "t"] { include(frame[key], dx: g.farOffset.dx) }
        include(frame["h"], radius: g.headRadius)
        if object["load"] as? Bool == true { include(frame["load"], radius: g.loadRingRadius) }
        return box.insetBy(dx: -g.padding, dy: -g.padding)
    }

    func testALiftedPoseAtYawZeroFitsTheBoxV1Drew() throws {
        let side = PoseProjection(yaw: 0)
        func assertSame(_ a: CGRect, _ b: CGRect, _ message: String) {
            for (x, y) in [(a.minX, b.minX), (a.minY, b.minY), (a.maxX, b.maxX), (a.maxY, b.maxY)] {
                XCTAssertEqual(x, y, accuracy: 1e-9, message)
            }
        }
        for json in [Self.backSquatJSON] {
            let pose = try decodePose(json)
            assertSame(PoseFigureGeometry.fitBox(frames: [pose.b], load: pose.load, at: side), try v1FitBox(json, frame: 1), "frame B")
            assertSame(PoseFigureGeometry.fitBox(frames: [pose.a], load: pose.load, at: side), try v1FitBox(json, frame: 0), "frame A")
        }
        // And draws its near limbs on the right, its far limbs offset on the left, as v1 did.
        let pose = try squat
        XCTAssertEqual(PoseFigureGeometry.farSide(of: PoseFigureGeometry.arm, in: pose.b, at: side), .left)
        XCTAssertEqual(PoseFigureGeometry.farSide(of: PoseFigureGeometry.leg, in: pose.b, at: side), .left)
        XCTAssertEqual(PoseFigureDrawing(pose: pose, mode: .icon, size: CGSize(width: 40, height: 40)).projection, side)
    }

    func testIconBoxFitsFrameBWithPaddingAndIsSmallerThanTheWholeBox() throws {
        let pose = try squat
        let side = PoseProjection(yaw: 0)
        let box = PoseFigureGeometry.fitBox(frames: [pose.b], load: pose.load, at: side)
        let g = PoseFigureGeometry.self
        for joint in Pose.Joint.body + [.load] {
            XCTAssertTrue(box.insetBy(dx: g.padding - 0.01, dy: g.padding - 0.01).contains(side.point(pose.b[joint])), joint.rawValue)
        }
        XCTAssertLessThanOrEqual(box.minY, pose.b[.head].y - g.headRadius - g.padding + 1e-9)
        XCTAssertLessThanOrEqual(box.minX, pose.b[.load].x - g.loadRingRadius - g.padding + 1e-9)
        // The far-side limbs, offset behind the near ones, are inside too.
        XCTAssertLessThanOrEqual(box.minX, pose.b[.limb(.hip, .left)].x + g.farOffset.dx - g.padding + 1e-9)
        // The ground is the bottom edge, plus padding.
        XCTAssertEqual(box.maxY, 150 + g.padding, accuracy: 1e-9)
        XCTAssertLessThan(box.width, 160)
        XCTAssertLessThan(box.height, 160)
    }

    func testTheFitBoxAtThirtyFiveAndNinetyDegreesHoldsTheProjectedFigure() throws {
        let pose = try squat
        let g = PoseFigureGeometry.self
        for yaw in [0.0, 35, 90] {
            let projection = PoseProjection(yaw: yaw)
            let box = g.fitBox(frames: [pose.b], load: pose.load, at: projection)
            for joint in Pose.Joint.body {
                XCTAssertTrue(box.contains(projection.point(pose.b[joint])), "\(yaw): \(joint.rawValue)")
            }
            for ring in g.loadParts(of: pose.b, load: pose.load, at: projection).rings {
                XCTAssertLessThanOrEqual(box.minX, ring.center.x - ring.radiusX + 1e-9, "\(yaw)")
                XCTAssertGreaterThanOrEqual(box.maxX, ring.center.x + ring.radiusX - 1e-9, "\(yaw)")
            }
        }
        // From the front the bar spans 72 and its plates sit at the ends: the box is wider than from the side.
        let front = g.fitBox(frames: [pose.b], load: pose.load, at: PoseProjection(yaw: 90))
        XCTAssertGreaterThanOrEqual(front.width, 72 + 2 * g.padding)
        XCTAssertLessThanOrEqual(front.minX, 80 - 36 - 1 - g.padding + 1e-9)
        // A standing figure from the front is as wide as its shoulders, plus the head's ring and padding.
        let standingFront = g.fitBox(frames: [standing()], load: .none, at: PoseProjection(yaw: 90))
        XCTAssertEqual(standingFront.minX, 66 - g.padding, accuracy: 1e-9)
        XCTAssertEqual(standingFront.maxX, 94 + g.padding, accuracy: 1e-9)
    }

    func testTheDrawingUsesThePosesDefaultViewUnlessGiven() throws {
        let turned = try v2Squat { $0["yaw"] = 90 }
        let size = CGSize(width: 40, height: 40)
        XCTAssertEqual(PoseFigureDrawing(pose: turned, mode: .icon, size: size).projection.yaw, 90)
        XCTAssertEqual(PoseFigureDrawing(pose: turned, mode: .icon, size: size, yaw: 35).projection.yaw, 35)
        XCTAssertNotEqual(PoseFigureDrawing(pose: turned, mode: .icon, size: size).box,
                          PoseFigureDrawing(pose: try squat, mode: .icon, size: size).box, "an icon is frame B at the pose's yaw")
    }

    func testPreviewBoxCoversBothFrames() throws {
        let pose = try squat
        let side = PoseProjection(yaw: 0)
        let box = PoseFigureGeometry.fitBox(frames: [pose.a, pose.b], load: pose.load, at: side)
        for joint in Pose.Joint.body {
            XCTAssertTrue(box.contains(side.point(pose.a[joint])), joint.rawValue)
            XCTAssertTrue(box.contains(side.point(pose.b[joint])), joint.rawValue)
        }
        XCTAssertTrue(box.contains(PoseFigureGeometry.fitBox(frames: [pose.b], load: pose.load, at: side)))
    }

    func testDrawingFillsItsBoxAndIsCentred() throws {
        let pose = try squat
        for side: CGFloat in [24, 40, 160] {
            let drawing = PoseFigureDrawing(pose: pose, mode: .icon, size: CGSize(width: side, height: side))
            let topLeft = drawing.point(CGPoint(x: drawing.box.minX, y: drawing.box.minY))
            let bottomRight = drawing.point(CGPoint(x: drawing.box.maxX, y: drawing.box.maxY))
            // The taller dimension reaches the edges, less the inset for the dots.
            XCTAssertEqual(bottomRight.y - topLeft.y, side - drawing.metrics.inset * 2, accuracy: 1e-6)
            XCTAssertEqual(topLeft.y, drawing.metrics.inset, accuracy: 1e-6)
            XCTAssertEqual((topLeft.x + bottomRight.x) / 2, side / 2, accuracy: 1e-6)
        }
    }

    func testStrokesThickenAtIconSizesAndStayHairlinesOtherwise() throws {
        let pose = try squat
        func metrics(_ side: CGFloat, _ mode: PoseFigureView.Mode = .icon) -> PoseFigureGeometry.Metrics {
            PoseFigureDrawing(pose: pose, mode: mode, size: CGSize(width: side, height: side)).metrics
        }
        let small = metrics(24), medium = metrics(40), large = metrics(240, .preview)
        // Relative to the figure, a 24 pt icon's lines and dots are heavier.
        XCTAssertGreaterThan(small.lineWidth / 24, medium.lineWidth / 40)
        XCTAssertGreaterThanOrEqual(small.lineWidth, 1.5)
        XCTAssertGreaterThanOrEqual(small.dotRadius, 2)
        for m in [medium, large] {
            XCTAssertGreaterThanOrEqual(m.lineWidth, 1.5)
            XCTAssertLessThanOrEqual(m.lineWidth, 2)
        }
        XCTAssertGreaterThan(large.dotRadius, medium.dotRadius)
    }

    // MARK: Snapshots

    /// Renders one frame and checks what a reference image would: it draws,
    /// fills its box, takes its colours from the scheme. Each image is attached
    /// to the test result for a look.
    private func snapshot(_ mode: PoseFigureView.Mode, side: CGFloat, progress: Double,
                          scheme: ColorScheme, name: String, pose: Pose? = nil) throws -> Ink {
        let view = PoseFigureCanvas(pose: try pose ?? squat, mode: mode, progress: progress)
            .frame(width: side, height: side)
            .environment(\.colorScheme, scheme)
        let renderer = ImageRenderer(content: view)
        renderer.scale = 3
        let image = try XCTUnwrap(renderer.cgImage, name)
        XCTAssertEqual(image.width, Int(side * 3), name)
        XCTAssertEqual(image.height, Int(side * 3), name)

        let attachment = XCTAttachment(image: UIImage(cgImage: image))
        attachment.name = name
        attachment.lifetime = .keepAlways
        add(attachment)

        let ink = try XCTUnwrap(Ink(image), "\(name) drew nothing")
        // Fitted to the figure: the ink reaches near the top and bottom of the box.
        XCTAssertGreaterThan(ink.bounds.height, CGFloat(image.height) * 0.7, name)
        return ink
    }

    func testIconSnapshotsAt24And40InLightAndDark() throws {
        for side: CGFloat in [24, 40] {
            let light = try snapshot(.icon, side: side, progress: 1, scheme: .light, name: "icon-\(Int(side))-light")
            let dark = try snapshot(.icon, side: side, progress: 1, scheme: .dark, name: "icon-\(Int(side))-dark")
            // The figure is .primary: dark on light, light on dark.
            XCTAssertGreaterThan(dark.brightness, light.brightness + 0.2, "\(side)")
        }
    }

    func testPreviewFirstFrameSnapshotsInLightAndDark() throws {
        for side: CGFloat in [40, 160] {
            let light = try snapshot(.preview, side: side, progress: 0, scheme: .light, name: "preview-\(Int(side))-light")
            let dark = try snapshot(.preview, side: side, progress: 0, scheme: .dark, name: "preview-\(Int(side))-dark")
            XCTAssertGreaterThan(dark.brightness, light.brightness + 0.2, "\(side)")
            // The first frame is A, standing, not the held frame B.
            let held = try snapshot(.preview, side: side, progress: 1, scheme: .light, name: "preview-\(Int(side))-held")
            XCTAssertNotEqual(light.pixels, held.pixels, "\(side)")
        }
    }

    /// A pose saved with a front default view draws from the front, icon and preview.
    func testAFrontDefaultViewDrawsFromTheFront() throws {
        let front = try v2Squat { object in
            object["yaw"] = 90
            object["bench"] = [[40.0, 115.0], [120.0, 115.0]]
        }
        for (mode, side) in [(PoseFigureView.Mode.icon, CGFloat(40)), (.preview, 160)] {
            let turned = try snapshot(mode, side: side, progress: 1, scheme: .light, name: "front-\(mode)-\(Int(side))", pose: front)
            let sideOn = try snapshot(mode, side: side, progress: 1, scheme: .light, name: "side-\(mode)-\(Int(side))")
            XCTAssertNotEqual(turned.pixels, sideOn.pixels, "\(mode)")
        }
    }
}

/// The drawn (non-transparent) pixels of a rendered image.
private struct Ink {
    let bounds: CGRect
    /// Mean brightness of the drawn pixels, 0…1.
    let brightness: Double
    let pixels: [UInt8]

    init?(_ image: CGImage) {
        let width = image.width, height = image.height
        var data = [UInt8](repeating: 0, count: width * height * 4)
        guard let context = CGContext(data: &data, width: width, height: height, bitsPerComponent: 8,
                                      bytesPerRow: width * 4, space: CGColorSpaceCreateDeviceRGB(),
                                      bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue) else { return nil }
        context.draw(image, in: CGRect(x: 0, y: 0, width: width, height: height))
        var minX = width, minY = height, maxX = -1, maxY = -1
        var total = 0.0, count = 0
        for y in 0..<height {
            for x in 0..<width {
                let i = (y * width + x) * 4
                let alpha = data[i + 3]
                guard alpha > 64 else { continue }
                minX = min(minX, x); maxX = max(maxX, x)
                minY = min(minY, y); maxY = max(maxY, y)
                let a = Double(alpha)
                total += (Double(data[i]) + Double(data[i + 1]) + Double(data[i + 2])) / (3 * a)
                count += 1
            }
        }
        guard count > 0 else { return nil }
        bounds = CGRect(x: minX, y: minY, width: maxX - minX + 1, height: maxY - minY + 1)
        brightness = total / Double(count)
        pixels = data
    }
}
