//
//  AccessibilityTargets.swift
//  MuscleMap
//
//  A local change to the vendored library (#2414); see README.md.
//

import SwiftUI

/// Where a muscle's VoiceOver element sits in a drawn body.
public struct MuscleAccessibilityTarget: Equatable, Sendable {
    public let muscle: Muscle
    /// The muscle's bounding box, which orders the elements top to bottom.
    public let boundingRect: CGRect
    /// The element's frame: centred on a point inside the muscle that a tap
    /// selects it at, so its activation point (the centre) does too.
    public let frame: CGRect

    public var activationPoint: CGPoint {
        CGPoint(x: frame.midX, y: frame.midY)
    }
}

extension BodyView {

    /// The VoiceOver element of each visible muscle in a body drawn at `size`,
    /// top to bottom. Head is left out.
    public static func accessibilityTargets(
        gender: BodyGender = .male,
        side: BodySide = .front,
        size: CGSize,
        showSubGroups: Bool = false
    ) -> [MuscleAccessibilityTarget] {
        renderer(gender: gender, side: side, showSubGroups: showSubGroups).accessibilityTargets(in: size)
    }

    /// The muscle a tap at `point` selects in a body drawn at `size`; nil for none.
    public static func muscle(
        at point: CGPoint,
        gender: BodyGender = .male,
        side: BodySide = .front,
        size: CGSize,
        showSubGroups: Bool = false
    ) -> Muscle? {
        renderer(gender: gender, side: side, showSubGroups: showSubGroups).hitTest(at: point, in: size)?.0
    }

    private static func renderer(gender: BodyGender, side: BodySide, showSubGroups: Bool) -> BodyRenderer {
        BodyRenderer(
            gender: gender,
            side: side,
            highlights: [:],
            style: .default,
            selectedMuscles: [],
            hideSubGroups: !showSubGroups
        )
    }
}

extension BodyRenderer {

    /// Samples per bounding-box side when looking for a muscle's deepest point.
    private static let gridSize = 24
    private static let targetCache = AccessibilityTargetCache()

    /// The VoiceOver element of each visible muscle, top to bottom. Worked out
    /// once per body at the drawing's own size and scaled to `size`.
    func accessibilityTargets(in size: CGSize) -> [MuscleAccessibilityTarget] {
        guard size.width > 0, size.height > 0 else { return [] }
        let viewBox = BodyPathProvider.viewBox(gender: gender, side: side)
        let key = AccessibilityTargetCache.Key(gender: gender, side: side, hideSubGroups: hideSubGroups)
        let targets = Self.targetCache.targets(for: key) { computeTargets(in: viewBox.size) }

        let scale = min(
            size.width / viewBox.size.width,
            size.height / viewBox.size.height
        )
        let transform = CGAffineTransform(
            translationX: (size.width - viewBox.size.width * scale) / 2,
            y: (size.height - viewBox.size.height * scale) / 2
        ).scaledBy(x: scale, y: scale)
        return targets.map {
            MuscleAccessibilityTarget(
                muscle: $0.muscle,
                boundingRect: $0.boundingRect.applying(transform),
                frame: $0.frame.applying(transform)
            )
        }
    }

    private func computeTargets(in size: CGSize) -> [MuscleAccessibilityTarget] {
        let bodyParts = BodyPathProvider.paths(gender: gender, side: side)
        var seen = Set<Muscle>()
        var targets: [MuscleAccessibilityTarget] = []

        for bodyPart in bodyParts {
            guard let muscle = bodyPart.slug.muscle,
                  !muscle.isCosmeticPart,
                  !seen.contains(muscle) else { continue }
            if hideSubGroups && muscle.isSubGroup && !muscle.isAlwaysVisibleSubGroup { continue }
            seen.insert(muscle)

            if let rect = boundingRect(for: muscle, in: size), !rect.isEmpty {
                targets.append(MuscleAccessibilityTarget(
                    muscle: muscle,
                    boundingRect: rect,
                    frame: elementFrame(for: muscle, boundingRect: rect, in: size)
                ))
            }
        }

        // Sort top-to-bottom (by minY) for anatomical VoiceOver traversal
        targets.sort { $0.boundingRect.minY < $1.boundingRect.minY }
        return targets
    }

    /// The largest box inside `rect` centred on the deepest sampled point of
    /// the muscle that a tap there selects it at (nearest the middle of `rect`
    /// on a tie). The bounding box itself when no sampled point qualifies.
    private func elementFrame(for muscle: Muscle, boundingRect rect: CGRect, in size: CGSize) -> CGRect {
        let viewBox = BodyPathProvider.viewBox(gender: gender, side: side)
        let scale = min(
            size.width / viewBox.size.width,
            size.height / viewBox.size.height
        )
        let offsetX = (size.width - viewBox.size.width * scale) / 2 - viewBox.origin.x * scale
        let offsetY = (size.height - viewBox.size.height * scale) / 2 - viewBox.origin.y * scale
        let paths = BodyPathProvider.paths(gender: gender, side: side)
            .filter { $0.slug.muscle == muscle }
            .flatMap(\.allPaths)
            .map { pathCache.path(for: $0, scale: scale, offsetX: offsetX, offsetY: offsetY) }

        let n = Self.gridSize
        let cellWidth = rect.width / CGFloat(n)
        let cellHeight = rect.height / CGFloat(n)
        let cellDiagonal = (cellWidth * cellWidth + cellHeight * cellHeight).squareRoot()
        func point(_ index: Int) -> CGPoint {
            CGPoint(
                x: rect.minX + (CGFloat(index % n) + 0.5) * cellWidth,
                y: rect.minY + (CGFloat(index / n) + 0.5) * cellHeight
            )
        }

        // Distance from each sample inside the muscle to the nearest one outside
        // it (beyond the grid counts as outside), by a two-pass chamfer transform.
        var depth = (0..<n * n).map { index in
            paths.contains { $0.contains(point(index)) } ? CGFloat.infinity : 0
        }
        func depthAt(_ column: Int, _ row: Int) -> CGFloat {
            (0..<n).contains(column) && (0..<n).contains(row) ? depth[row * n + column] : 0
        }
        for row in 0..<n {
            for column in 0..<n where depth[row * n + column] > 0 {
                let nearest = min(
                    depth[row * n + column],
                    depthAt(column - 1, row) + cellWidth,
                    depthAt(column, row - 1) + cellHeight,
                    depthAt(column - 1, row - 1) + cellDiagonal,
                    depthAt(column + 1, row - 1) + cellDiagonal
                )
                depth[row * n + column] = nearest
            }
        }
        for row in (0..<n).reversed() {
            for column in (0..<n).reversed() where depth[row * n + column] > 0 {
                let nearest = min(
                    depth[row * n + column],
                    depthAt(column + 1, row) + cellWidth,
                    depthAt(column, row + 1) + cellHeight,
                    depthAt(column + 1, row + 1) + cellDiagonal,
                    depthAt(column - 1, row + 1) + cellDiagonal
                )
                depth[row * n + column] = nearest
            }
        }

        // A tap on an always-visible sub-group selects its parent when sub-groups are hidden.
        let tapped = hideSubGroups && muscle.isAlwaysVisibleSubGroup ? muscle.parentGroup : muscle
        func offCentre(_ index: Int) -> CGFloat {
            let p = point(index)
            return (p.x - rect.midX) * (p.x - rect.midX) + (p.y - rect.midY) * (p.y - rect.midY)
        }
        let candidates = (0..<n * n)
            .filter { depth[$0] > 0 }
            .sorted { depth[$0] != depth[$1] ? depth[$0] > depth[$1] : offCentre($0) < offCentre($1) }
        // A sample can sit under another muscle drawn over this one; hit-test to skip those.
        guard let index = candidates.first(where: { hitTest(at: point($0), in: size)?.0 == tapped }) else {
            return rect
        }

        let centre = point(index)
        let halfWidth = min(centre.x - rect.minX, rect.maxX - centre.x)
        let halfHeight = min(centre.y - rect.minY, rect.maxY - centre.y)
        return CGRect(x: centre.x - halfWidth, y: centre.y - halfHeight, width: halfWidth * 2, height: halfHeight * 2)
    }
}

/// Accessibility targets per body, in the drawing's own coordinates.
private final class AccessibilityTargetCache: @unchecked Sendable {

    struct Key: Hashable {
        let gender: BodyGender
        let side: BodySide
        let hideSubGroups: Bool
    }

    private var cache: [Key: [MuscleAccessibilityTarget]] = [:]
    private let lock = NSLock()

    func targets(for key: Key, compute: () -> [MuscleAccessibilityTarget]) -> [MuscleAccessibilityTarget] {
        lock.lock()
        if let cached = cache[key] {
            lock.unlock()
            return cached
        }
        lock.unlock()

        let computed = compute()

        lock.lock()
        cache[key] = computed
        lock.unlock()

        return computed
    }
}
