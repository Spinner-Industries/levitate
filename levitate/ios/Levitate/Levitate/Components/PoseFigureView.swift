import SwiftUI

/// An exercise figure drawn from its pose (ADR 055) in the "technical" style:
/// hairlines with round caps, hollow joint dots, an outlined head, far-side
/// limbs offset and dashed in the secondary colour, and the load as an accent.
/// The 3D pose (ADR 065) is projected at `yaw`, the pose's default view unless
/// given.
///
/// `.icon` is the static bottom frame (B), cropped to the figure so it fills
/// its box, for list rows. `.preview` loops A→B→A with the load and hip paths
/// and markers moving along them, over the pose's bench or platform if it has
/// one; it pauses off screen, and under Reduce
/// Motion shows frame B with the paths.
struct PoseFigureView: View {
    enum Mode { case icon, preview }

    let pose: Pose
    var mode: Mode = .icon
    var yaw: Double? = nil

    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @State private var isVisible = false
    @State private var start = Date()

    var body: some View {
        if Self.isAnimating(mode: mode, reduceMotion: reduceMotion) {
            TimelineView(.animation(paused: !isVisible)) { timeline in
                canvas(elapsed: timeline.date.timeIntervalSince(start))
            }
            .onAppear { isVisible = true }
            .onDisappear { isVisible = false }
            .onScrollVisibilityChange { isVisible = $0 }
        } else {
            // A still figure tracks nothing, so list rows cost one draw each.
            canvas(elapsed: 0)
        }
    }

    private func canvas(elapsed: TimeInterval) -> some View {
        PoseFigureCanvas(pose: pose, mode: mode,
                         progress: Self.progress(mode: mode, reduceMotion: reduceMotion, elapsed: elapsed), yaw: yaw)
    }

    /// Only a preview moves, and not under Reduce Motion.
    static func isAnimating(mode: Mode, reduceMotion: Bool) -> Bool {
        mode == .preview && !reduceMotion
    }

    /// How far from A (0) to B (1) the figure is drawn: an icon and a
    /// Reduce Motion preview hold frame B.
    static func progress(mode: Mode, reduceMotion: Bool, elapsed: TimeInterval) -> Double {
        isAnimating(mode: mode, reduceMotion: reduceMotion) ? Pose.loopProgress(elapsed: elapsed) : 1
    }

    /// The load and hip paths are part of the preview, still or moving.
    static func showsTraces(mode: Mode) -> Bool { mode == .preview }

    /// So is the bench: an icon is the figure alone.
    static func showsBench(mode: Mode) -> Bool { mode == .preview }
}

/// One frame of a `PoseFigureView`, `progress` of the way from A to B.
struct PoseFigureCanvas: View {
    let pose: Pose
    let mode: PoseFigureView.Mode
    let progress: Double
    var yaw: Double? = nil

    var body: some View {
        Canvas { context, size in
            PoseFigureDrawing(pose: pose, mode: mode, size: size, yaw: yaw).draw(in: &context, progress: progress)
        }
        .accessibilityHidden(true)
    }
}


/// Figure geometry, in units of the pose's 160 box.
enum PoseFigureGeometry {
    static let headRadius: CGFloat = 7
    static let loadRingRadius: CGFloat = 10
    static let dumbbellRingRadius: CGFloat = 6
    static let loadMarkerRadius: CGFloat = 3
    static let hipRingRadius: CGFloat = 5
    /// Far-side limbs sit this far behind the near ones from the side, and
    /// less as the figure turns, none from the front.
    static let farOffset = CGVector(dx: -7, dy: 0)
    /// Of a left/right limb pair, one more than this much deeper is the far one.
    static let farDepth: Double = 4
    /// Within this many degrees of the front or back — the views named
    /// "front" and "back" — both limbs of every pair are near (#2872).
    static let squareOn: Double = 22.5
    /// Lines shorter than this (a shoulder line from the side) aren't drawn.
    static let minLine: CGFloat = 1
    static let padding: CGFloat = 4
    /// At or below this many points, strokes and dots stop shrinking with the figure.
    static let compactSide: CGFloat = 32

    static let arm: [Pose.Part] = [.shoulder, .elbow, .hand]
    static let leg: [Pose.Part] = [.hip, .knee, .ankle, .heel, .toe]
    /// The joints that get a hollow dot, on near-style limbs.
    static let dotted: [Pose.Part] = [.shoulder, .elbow, .hand, .hip, .knee, .ankle]

    /// Which side of a limb pair is drawn far-style at this view: the one more
    /// than `farDepth` deeper on average, or nil when both are near or the
    /// view is within `squareOn` of the front or back.
    static func farSide(of parts: [Pose.Part], in frame: Pose.Frame, at projection: PoseProjection) -> Pose.Side? {
        guard abs(abs(PoseTurn.normalized(projection.yaw)) - 90) > squareOn else { return nil }
        func depth(_ side: Pose.Side) -> Double {
            parts.map { projection.depth(frame[.limb($0, side)]) }.reduce(0, +) / Double(parts.count)
        }
        let gap = depth(.right) - depth(.left)
        if gap < -farDepth { return .right }
        if gap > farDepth { return .left }
        return nil
    }

    /// The far-limb offset at this view.
    static func farShift(at projection: PoseProjection) -> CGVector {
        CGVector(dx: farOffset.dx * CGFloat(projection.sideways), dy: farOffset.dy * CGFloat(projection.sideways))
    }

    /// A load ring on screen: plates face along the bar, so they narrow as the figure turns.
    struct Ring: Equatable {
        let center: CGPoint
        let radiusX: CGFloat
        let radiusY: CGFloat
    }

    /// The load at this view: a barbell's bar (when it shows as more than a
    /// point) with a plate at each end, a ring per dumbbell, or one ring.
    static func loadParts(of frame: Pose.Frame, load: Pose.Load, at projection: PoseProjection) -> (bar: [CGPoint]?, rings: [Ring]) {
        switch load {
        case .none:
            return (nil, [])
        case .barbell:
            let centre = frame[.load]
            let ends = [-Pose.barHalfLength, Pose.barHalfLength].map {
                projection.point(centre + SIMD3(0, 0, $0))
            }
            let plate = max(loadRingRadius * CGFloat(projection.sideways), 1)
            let bar = hypot(ends[1].x - ends[0].x, ends[1].y - ends[0].y) > minLine ? ends : nil
            return (bar, ends.map { Ring(center: $0, radiusX: plate, radiusY: loadRingRadius) })
        case .dumbbells:
            return (nil, Pose.Side.allCases.map {
                Ring(center: projection.point(frame[.sideLoad($0)]), radiusX: dumbbellRingRadius, radiusY: dumbbellRingRadius)
            })
        case .single:
            return (nil, [Ring(center: projection.point(frame[.load]), radiusX: loadRingRadius, radiusY: loadRingRadius)])
        }
    }

    /// A bench at this view: its side profile extruded across the body,
    /// `Pose.benchHalfWidth` either side of the midline — a pad along each
    /// edge, the edges joined, and legs straight down to the ground from the
    /// ends of the first segment. From the side the edges coincide: one pad.
    static func benchParts(_ bench: [SIMD2<Double>], at projection: PoseProjection) -> (pads: [[CGPoint]], edges: [[CGPoint]], legs: [[CGPoint]]) {
        guard bench.count >= 2 else { return ([], [], []) }
        func profile(_ z: Double) -> [CGPoint] { bench.map { projection.point(SIMD3($0.x, $0.y, z)) } }
        func legs(_ pad: [CGPoint]) -> [[CGPoint]] {
            pad.prefix(2).filter { $0.y < CGFloat(Pose.ground) - 2 }.map { [$0, CGPoint(x: $0.x, y: CGFloat(Pose.ground))] }
        }
        guard CGFloat(projection.across(2 * Pose.benchHalfWidth)) > minLine else {
            let pad = profile(Pose.midline)
            return ([pad], [], legs(pad))
        }
        let pads = [profile(Pose.midline - Pose.benchHalfWidth), profile(Pose.midline + Pose.benchHalfWidth)]
        let edges = zip(pads[0], pads[1]).map { [$0, $1] }
        return (pads, edges, pads.flatMap(legs))
    }

    /// The part of the box `frames` occupy at this view — every joint, the
    /// head and load rings, the far-side limbs — and any `bench` points, plus
    /// padding. An icon fits frame B; a preview fits both, so the figure
    /// doesn't jump while it moves.
    static func fitBox(frames: [Pose.Frame], load: Pose.Load, at projection: PoseProjection, bench: [CGPoint] = []) -> CGRect {
        var box = CGRect.null
        func include(_ p: CGPoint, radiusX: CGFloat = 0, radiusY: CGFloat = 0) {
            box = box.union(CGRect(x: p.x - radiusX, y: p.y - radiusY, width: radiusX * 2, height: radiusY * 2))
        }
        let shift = farShift(at: projection)
        for frame in frames {
            for joint in Pose.Joint.body {
                let p = projection.point(frame[joint])
                include(p)
                if case .limb = joint { include(CGPoint(x: p.x + shift.dx, y: p.y + shift.dy)) }
            }
            include(projection.point(frame[.head]), radiusX: headRadius, radiusY: headRadius)
            for ring in loadParts(of: frame, load: load, at: projection).rings {
                include(ring.center, radiusX: ring.radiusX, radiusY: ring.radiusY)
            }
        }
        for point in bench { include(point) }
        return box.insetBy(dx: -padding, dy: -padding)
    }

    /// Stroke width and joint-dot radius, in points, for a figure drawn
    /// `scale` points per unit in a view whose shorter side is `side`. Lines
    /// stay 1.5–2 pt; at icon sizes (≤ 32 pt) both stop shrinking so the figure
    /// survives 24 pt.
    struct Metrics: Equatable {
        let lineWidth: CGFloat
        let dotRadius: CGFloat

        /// How far a joint dot reaches past its point.
        var inset: CGFloat { dotRadius + lineWidth / 2 }
    }

    static func metrics(side: CGFloat, scale: CGFloat) -> Metrics {
        if side <= compactSide {
            return Metrics(lineWidth: 1.75, dotRadius: max(3 * scale, 2))
        }
        return Metrics(lineWidth: min(2, max(1.5, 1.75 * scale)), dotRadius: max(3 * scale, 2))
    }
}

/// Draws a pose into a Canvas of `size`, projected at `yaw` (the pose's
/// default view unless given), fitted and centred.
struct PoseFigureDrawing {
    let pose: Pose
    let mode: PoseFigureView.Mode
    let projection: PoseProjection
    /// The part of the projected box that is drawn.
    let box: CGRect
    /// Points per box unit.
    let scale: CGFloat
    let metrics: PoseFigureGeometry.Metrics
    private let origin: CGPoint

    private typealias G = PoseFigureGeometry

    init(pose: Pose, mode: PoseFigureView.Mode, size: CGSize, yaw: Double? = nil) {
        self.pose = pose
        self.mode = mode
        let projection = PoseProjection(yaw: yaw ?? Double(pose.yaw))
        let benchParts = G.benchParts(pose.bench, at: projection)
        let bench = PoseFigureView.showsBench(mode: mode) ? (benchParts.pads + benchParts.legs).flatMap { $0 } : []
        let box = G.fitBox(frames: mode == .icon ? [pose.b] : [pose.a, pose.b], load: pose.load, at: projection, bench: bench)
        func fit(inset: CGFloat) -> CGFloat {
            min(max(size.width - inset * 2, 1) / box.width, max(size.height - inset * 2, 1) / box.height)
        }
        // Inset so dots and strokes that stop shrinking at icon sizes aren't clipped.
        let metrics = G.metrics(side: min(size.width, size.height), scale: fit(inset: 0))
        let scale = fit(inset: metrics.inset)
        self.projection = projection
        self.box = box
        self.metrics = metrics
        self.scale = scale
        origin = CGPoint(x: (size.width - box.width * scale) / 2, y: (size.height - box.height * scale) / 2)
    }

    /// The projected box point `p` in view coordinates.
    func point(_ p: CGPoint) -> CGPoint {
        CGPoint(x: origin.x + (p.x - box.minX) * scale, y: origin.y + (p.y - box.minY) * scale)
    }

    /// A pose point, projected, in view coordinates.
    func place(_ p: SIMD3<Double>) -> CGPoint {
        point(projection.point(p))
    }

    func draw(in context: inout GraphicsContext, progress: Double) {
        let frame = pose.frame(at: progress)
        let m = metrics
        let line = StrokeStyle(lineWidth: m.lineWidth, lineCap: .round, lineJoin: .round)
        let dash = max(m.lineWidth * 1.6, 2)
        let dashed = StrokeStyle(lineWidth: m.lineWidth * 0.8, lineCap: .round, lineJoin: .round, dash: [dash, dash * 1.2])
        let accent = GraphicsContext.Shading.color(Color.Theme.accent)
        let figure = GraphicsContext.Shading.color(.primary)

        // The bench first, muted, so the figure sits on it.
        if PoseFigureView.showsBench(mode: mode), pose.bench.count >= 2 {
            let muted = GraphicsContext.Shading.color(Color.secondary.opacity(0.5))
            let parts = G.benchParts(pose.bench, at: projection)
            var frameLines = Path()
            for segment in parts.legs + parts.edges { frameLines.addLines(segment.map(point)) }
            context.stroke(frameLines, with: muted, style: line)
            var pads = Path()
            for pad in parts.pads { pads.addLines(pad.map(point)) }
            context.stroke(pads, with: muted, style: StrokeStyle(lineWidth: m.lineWidth * 2.6, lineCap: .round, lineJoin: .round))
        }

        if PoseFigureView.showsTraces(mode: mode) {
            for trace in pose.trace {
                guard let ends = traceEnds(trace) else { continue }
                var path = Path()
                path.move(to: place(ends.from))
                path.addLine(to: place(ends.to))
                context.stroke(path, with: accent, style: dashed)
            }
        }

        // Far side first, so the near limbs cross over it.
        let farArm = G.farSide(of: G.arm, in: frame, at: projection)
        let farLeg = G.farSide(of: G.leg, in: frame, at: projection)
        let shift = G.farShift(at: projection)
        let far = { (part: Pose.Part, side: Pose.Side) in
            place(frame[.limb(part, side)]).applying(CGAffineTransform(translationX: shift.dx * scale, y: shift.dy * scale))
        }
        var farPath = Path()
        if let side = farArm {
            farPath.addLines([far(.shoulder, side), far(.elbow, side), far(.hand, side)])
        }
        if let side = farLeg {
            farPath.addLines([far(.hip, side), far(.knee, side), far(.ankle, side)])
            farPath.addLines([far(.ankle, side), far(.heel, side), far(.toe, side), far(.ankle, side)])
        }
        context.stroke(farPath, with: .color(.secondary), style: dashed)

        // Near side: bones stop at the joint dots, so the dots stay hollow.
        let nearArms = Pose.Side.allCases.filter { $0 != farArm }
        let nearLegs = Pose.Side.allCases.filter { $0 != farLeg }
        let dots = nearArms.flatMap { side in [Pose.Part.shoulder, .elbow, .hand].map { place(frame[.limb($0, side)]) } }
            + nearLegs.flatMap { side in [Pose.Part.hip, .knee, .ankle].map { place(frame[.limb($0, side)]) } }
        func trim(at p: CGPoint) -> CGFloat {
            dots.contains { hypot($0.x - p.x, $0.y - p.y) < 0.5 } ? m.dotRadius : 0
        }
        let headRadius = max(G.headRadius * scale, m.dotRadius * 1.5)
        var bones = Path()
        func bone(_ start: CGPoint, _ end: CGPoint, headTrim: CGFloat? = nil) {
            let startTrim = trim(at: start), endTrim = headTrim ?? trim(at: end)
            let dx = end.x - start.x, dy = end.y - start.y
            let length = (dx * dx + dy * dy).squareRoot()
            guard length > startTrim + endTrim else { return }
            let ux = dx / length, uy = dy / length
            bones.move(to: CGPoint(x: start.x + ux * startTrim, y: start.y + uy * startTrim))
            bones.addLine(to: CGPoint(x: end.x - ux * endTrim, y: end.y - uy * endTrim))
        }
        func limbBone(_ from: Pose.Part, _ to: Pose.Part, _ side: Pose.Side) {
            bone(place(frame[.limb(from, side)]), place(frame[.limb(to, side)]))
        }

        // The trunk: neck and torso from the shoulders' and hips' midpoints,
        // and the shoulder and hip lines once the figure turns enough to show them.
        let shoulders = (frame[.limb(.shoulder, .right)] + frame[.limb(.shoulder, .left)]) / 2
        bone(place(shoulders), place(frame[.head]), headTrim: headRadius)
        bone(place(shoulders), place(frame.hips))
        for part in [Pose.Part.shoulder, .hip] {
            let right = projection.point(frame[.limb(part, .right)]), left = projection.point(frame[.limb(part, .left)])
            if hypot(right.x - left.x, right.y - left.y) > G.minLine { bone(point(right), point(left)) }
        }
        for side in nearArms {
            limbBone(.shoulder, .elbow, side)
            limbBone(.elbow, .hand, side)
        }
        for side in nearLegs {
            limbBone(.hip, .knee, side)
            limbBone(.knee, .ankle, side)
            limbBone(.ankle, .heel, side)
            limbBone(.heel, .toe, side)
            limbBone(.toe, .ankle, side)
        }
        context.stroke(bones, with: figure, style: line)

        context.stroke(circle(at: place(frame[.head]), radius: headRadius), with: figure, style: line)
        for dot in dots {
            context.stroke(circle(at: dot, radius: m.dotRadius), with: figure, style: line)
        }

        let load = G.loadParts(of: frame, load: pose.load, at: projection)
        if let bar = load.bar {
            var path = Path()
            path.addLines(bar.map(point))
            context.stroke(path, with: accent, style: line)
        }
        for ring in load.rings {
            let center = point(ring.center)
            let radiusY = max(ring.radiusY * scale, m.dotRadius * 2)
            let radiusX = ring.radiusX == ring.radiusY ? radiusY : max(ring.radiusX * scale, m.lineWidth / 2)
            context.stroke(Path(ellipseIn: CGRect(x: center.x - radiusX, y: center.y - radiusY, width: radiusX * 2, height: radiusY * 2)),
                           with: accent, style: line)
        }

        if PoseFigureView.showsTraces(mode: mode) {
            if let traced = pose.load.traced, pose.trace.contains(.load) {
                context.fill(circle(at: place(frame[traced]), radius: max(G.loadMarkerRadius * scale, m.dotRadius)), with: accent)
            }
            if pose.trace.contains(.hip) {
                context.stroke(circle(at: place(frame.hips), radius: max(G.hipRingRadius * scale, m.dotRadius * 1.6)),
                               with: accent, style: line)
            }
        }
    }

    /// Where a trace runs from frame A to frame B: the hips' midpoint, or the
    /// load's point; a load trace on a pose without a load draws nothing.
    func traceEnds(_ trace: Pose.Trace) -> (from: SIMD3<Double>, to: SIMD3<Double>)? {
        switch trace {
        case .hip: return (pose.a.hips, pose.b.hips)
        case .load:
            guard let joint = pose.load.traced else { return nil }
            return (pose.a[joint], pose.b[joint])
        }
    }

    private func circle(at center: CGPoint, radius: CGFloat) -> Path {
        Path(ellipseIn: CGRect(x: center.x - radius, y: center.y - radius, width: radius * 2, height: radius * 2))
    }
}
