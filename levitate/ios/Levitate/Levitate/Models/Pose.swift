import Foundation
import CoreGraphics

/// An exercise figure (ADR 055, 3D since ADR 065): two key frames of a
/// 17-joint skeleton on a 160 box with the ground at y=150, drawn by
/// projecting it at a yaw. The API serves the resolved pose (family, else
/// movement) on movement, family and exercise payloads; `PoseFigureView`
/// draws it.
///
/// Axes: `x` forward, `y` down, `z` across the body with the midline at 80
/// and the figure's right side at higher `z`. A pose may carry a bench or
/// platform: its 2–4 point side profile, the same in both frames, extruded
/// across `z`.
///
/// Decoding reads v2, and reads v1 by lifting it (ADR 065's fixed rule), so a
/// cached payload, an older API and the bundled pattern icons still draw. It
/// is lenient about extras: unknown fields, joints and traces are ignored, as
/// is a bench that isn't 2–4 points, but a frame missing a joint (or a load
/// point its load needs) fails, so the caller keeps its old icon.
struct Pose: Codable, Hashable {
    enum Side: String, CaseIterable, Hashable {
        case right = "r", left = "l"
    }

    /// A limb joint, on either side.
    enum Part: String, CaseIterable, Hashable {
        case shoulder = "s", elbow = "e", hand = "w", hip = "p", knee = "k", ankle = "a", heel = "hl", toe = "t"

        /// ADR 065's lift: how far either side of the midline a v1 joint goes.
        var liftHalfWidth: Double {
            switch self {
            case .shoulder, .elbow, .hand: return 14
            case .hip, .knee, .ankle, .heel, .toe: return 8
            }
        }
    }

    enum Joint: Hashable {
        case head
        case limb(Part, Side)
        /// A barbell's centre or a single load.
        case load
        /// A dumbbell, in each hand.
        case sideLoad(Side)

        /// The joints every frame carries: the head, then each side's limbs.
        static let body: [Joint] = [.head] + Side.allCases.flatMap { side in Part.allCases.map { Joint.limb($0, side) } }

        init?(rawValue: String) {
            switch rawValue {
            case "h": self = .head
            case "load": self = .load
            case "rload": self = .sideLoad(.right)
            case "lload": self = .sideLoad(.left)
            default:
                guard let side = rawValue.first.flatMap({ Side(rawValue: String($0)) }),
                      let part = Part(rawValue: String(rawValue.dropFirst())) else { return nil }
                self = .limb(part, side)
            }
        }

        var rawValue: String {
            switch self {
            case .head: return "h"
            case .load: return "load"
            case .sideLoad(let side): return "\(side.rawValue)load"
            case .limb(let part, let side): return side.rawValue + part.rawValue
            }
        }
    }

    /// What the figure holds. A barbell's bar runs along `z`, `barHalfLength`
    /// either side of its centre, with a plate at each end.
    enum Load: String, CaseIterable, Hashable {
        case none, barbell, dumbbells, single

        /// The points every frame places for this load.
        var joints: [Joint] {
            switch self {
            case .none: return []
            case .barbell, .single: return [.load]
            case .dumbbells: return [.sideLoad(.right), .sideLoad(.left)]
            }
        }

        /// The point the load trace follows: the bar or load, or the right dumbbell.
        var traced: Joint? {
            switch self {
            case .none: return nil
            case .barbell, .single: return .load
            case .dumbbells: return .sideLoad(.right)
            }
        }
    }

    enum Trace: String, Hashable {
        case load, hip
    }

    /// One key position: joint → point in the 160 box.
    struct Frame: Hashable {
        var points: [Joint: SIMD3<Double>]

        subscript(joint: Joint) -> SIMD3<Double> {
            points[joint] ?? .zero
        }

        /// The hips' midpoint, which the hip trace follows.
        var hips: SIMD3<Double> {
            (self[.limb(.hip, .right)] + self[.limb(.hip, .left)]) / 2
        }
    }

    static let version = 2
    /// Asks the API for v2 poses on every request (ADR 065); without it, it
    /// serves each pose's v1 projection.
    static let requestHeaders = ["X-Pose-Version": "\(version)"]
    /// The ground's height on the box.
    static let ground: Double = 150
    /// The midline across the body, and the centre of the box.
    static let midline: Double = 80
    static let barHalfLength: Double = 36
    /// A bench is extruded this far either side of the midline.
    static let benchHalfWidth: Double = 12
    /// One A→B→A loop of the preview.
    static let loopDuration: TimeInterval = 2.4

    /// The start (A) and end (B) positions.
    let a: Frame
    let b: Frame
    let load: Load
    let trace: [Trace]
    /// The bench or platform's side profile, [x, y] points; empty without one.
    let bench: [SIMD2<Double>]
    /// The default view, in whole degrees: 0 is the side, 90 the front.
    let yaw: Int

    init(a: Frame, b: Frame, load: Load, trace: [Trace], bench: [SIMD2<Double>] = [], yaw: Int = 0) {
        self.a = a
        self.b = b
        self.load = load
        self.trace = trace
        self.bench = bench
        self.yaw = yaw
    }

    enum CodingKeys: String, CodingKey {
        case v, frames, load, trace, bench, yaw
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        let v = try c.decode(Int.self, forKey: .v)
        guard v == 1 || v == Self.version else {
            throw DecodingError.dataCorruptedError(forKey: .v, in: c, debugDescription: "unsupported pose version \(v)")
        }
        let raw = try c.decode([[String: [Double]]].self, forKey: .frames)
        guard raw.count == 2 else {
            throw DecodingError.dataCorruptedError(forKey: .frames, in: c, debugDescription: "a pose has two frames")
        }
        var frames: [Frame] = []
        if v == 1 {
            let loaded = try c.decodeIfPresent(Bool.self, forKey: .load) ?? false
            load = loaded ? .barbell : Load.none
            for entry in raw {
                guard let frame = Self.lift(entry, loaded: loaded) else {
                    throw DecodingError.dataCorruptedError(forKey: .frames, in: c, debugDescription: "a frame is missing a joint")
                }
                frames.append(frame)
            }
            yaw = 0
        } else {
            // An unknown load kind draws as none rather than losing the figure.
            load = (try? c.decodeIfPresent(String.self, forKey: .load)).flatMap { Load(rawValue: $0) } ?? Load.none
            let required = Joint.body + load.joints
            for entry in raw {
                var points: [Joint: SIMD3<Double>] = [:]
                for (key, xyz) in entry {
                    guard let joint = Joint(rawValue: key), xyz.count == 3 else { continue }
                    points[joint] = SIMD3(xyz[0], xyz[1], xyz[2])
                }
                guard required.allSatisfy({ points[$0] != nil }) else {
                    throw DecodingError.dataCorruptedError(forKey: .frames, in: c, debugDescription: "a frame is missing a joint")
                }
                frames.append(Frame(points: points))
            }
            yaw = (try? c.decodeIfPresent(Int.self, forKey: .yaw)) ?? 0
        }
        a = frames[0]
        b = frames[1]
        let traces = (try? c.decodeIfPresent([String].self, forKey: .trace)) ?? []
        var seen: Set<Trace> = []
        trace = traces.compactMap(Trace.init(rawValue:)).filter { seen.insert($0).inserted }
        let points = ((try? c.decodeIfPresent([[Double]].self, forKey: .bench)) ?? []).filter { $0.count == 2 }
        bench = (2...4).contains(points.count) ? points.map { SIMD2($0[0], $0[1]) } : []
    }

    /// ADR 065's fixed v1 → v2 lift of one frame: x and y copy to both sides,
    /// z is the midline ± each joint's half-width, the head and a load on the
    /// midline. Nil when the v1 frame is missing one of its nine joints, or
    /// its load when `loaded`.
    static func lift(_ v1: [String: [Double]], loaded: Bool) -> Frame? {
        func point(_ key: String) -> SIMD2<Double>? {
            guard let xy = v1[key], xy.count == 2 else { return nil }
            return SIMD2(xy[0], xy[1])
        }
        guard let head = point("h") else { return nil }
        var points: [Joint: SIMD3<Double>] = [.head: SIMD3(head.x, head.y, midline)]
        for part in Part.allCases {
            guard let xy = point(part.rawValue) else { return nil }
            points[.limb(part, .right)] = SIMD3(xy.x, xy.y, midline + part.liftHalfWidth)
            points[.limb(part, .left)] = SIMD3(xy.x, xy.y, midline - part.liftHalfWidth)
        }
        if loaded {
            guard let xy = point("load") else { return nil }
            points[.load] = SIMD3(xy.x, xy.y, midline)
        }
        return Frame(points: points)
    }

    func encode(to encoder: Encoder) throws {
        var c = encoder.container(keyedBy: CodingKeys.self)
        try c.encode(Self.version, forKey: .v)
        let frames = [a, b].map { frame in
            Dictionary(uniqueKeysWithValues: frame.points.map { ($0.key.rawValue, [$0.value.x, $0.value.y, $0.value.z]) })
        }
        try c.encode(frames, forKey: .frames)
        try c.encode(load.rawValue, forKey: .load)
        try c.encode(trace.map(\.rawValue), forKey: .trace)
        if !bench.isEmpty {
            try c.encode(bench.map { [$0.x, $0.y] }, forKey: .bench)
        }
        try c.encode(yaw, forKey: .yaw)
    }

    /// The figure `t` of the way from A (0) to B (1), each joint moved in a
    /// straight line, so planted feet and hands stay planted.
    func frame(at t: Double) -> Frame {
        var points: [Joint: SIMD3<Double>] = [:]
        for (joint, start) in a.points {
            guard let end = b.points[joint] else { continue }
            points[joint] = start + (end - start) * t
        }
        return Frame(points: points)
    }

    /// Where the preview loop is after `elapsed` seconds: an eased,
    /// symmetrical A→B→A, 0 at the start, 1 halfway through `loopDuration`.
    static func loopProgress(elapsed: TimeInterval) -> Double {
        let phase = abs(elapsed).truncatingRemainder(dividingBy: loopDuration) / loopDuration
        return (1 - cos(2 * .pi * phase)) / 2
    }
}

/// A point of the 160 box seen at a yaw (ADR 065): orthographic, 0° the side
/// view, 90° the front, where the viewer faces the figure and its right side
/// is on screen-left.
struct PoseProjection: Hashable {
    let yaw: Double
    private let cosine: Double
    private let sine: Double

    init(yaw: Double) {
        self.yaw = yaw
        let radians = yaw * .pi / 180
        cosine = cos(radians)
        sine = sin(radians)
    }

    /// The point on screen, in box units.
    func point(_ p: SIMD3<Double>) -> CGPoint {
        CGPoint(x: Pose.midline + (p.x - Pose.midline) * cosine - (p.z - Pose.midline) * sine, y: p.y)
    }

    /// How near the viewer a point is: larger is nearer.
    func depth(_ p: SIMD3<Double>) -> Double {
        (p.z - Pose.midline) * cosine + (p.x - Pose.midline) * sine
    }

    /// How much of a side-view offset survives the turn: 1 from the side, 0 from the front.
    var sideways: Double { abs(cosine) }

    /// How wide something `width` across the body looks: 0 from the side.
    func across(_ width: Double) -> Double { width * abs(sine) }
}
