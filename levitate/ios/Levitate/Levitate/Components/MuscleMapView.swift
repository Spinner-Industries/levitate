import SwiftUI
import MuscleMap

// The only file that imports MuscleMap. Screens draw muscles with
// `MuscleMapView`, so changing the library is a change to this file alone.

/// MuscleMap's muscle enum. The app's own `Muscle` (the catalog model) shadows
/// the library's name inside this module, so it is always spelled qualified.
typealias BodyMuscle = MuscleMap.Muscle

/// Turns the API's `body_region` — a MuscleMap `Muscle` case name — into a
/// `BodyMuscle`. An unknown name (a region added server-side after this build)
/// returns nil and is skipped.
enum BodyRegion {
    private static let muscles: [String: BodyMuscle] = [
        "abs": .abs,
        "adductors": .adductors,
        "ankles": .ankles,
        "biceps": .biceps,
        "calves": .calves,
        "chest": .chest,
        "deltoids": .deltoids,
        "feet": .feet,
        "forearm": .forearm,
        "frontDeltoid": .frontDeltoid,
        "gluteal": .gluteal,
        "hamstring": .hamstring,
        "hands": .hands,
        "head": .head,
        "hipFlexors": .hipFlexors,
        "innerQuad": .innerQuad,
        "knees": .knees,
        "lowerAbs": .lowerAbs,
        "lowerBack": .lowerBack,
        "lowerChest": .lowerChest,
        "lowerTrapezius": .lowerTrapezius,
        "neck": .neck,
        "obliques": .obliques,
        "outerQuad": .outerQuad,
        "quadriceps": .quadriceps,
        "rearDeltoid": .rearDeltoid,
        "rhomboids": .rhomboids,
        "rotatorCuff": .rotatorCuff,
        "serratus": .serratus,
        "tibialis": .tibialis,
        "trapezius": .trapezius,
        "triceps": .triceps,
        "upperAbs": .upperAbs,
        "upperBack": .upperBack,
        "upperChest": .upperChest,
        "upperTrapezius": .upperTrapezius,
    ]

    static func muscle(for name: String) -> BodyMuscle? {
        muscles[name]
    }

    /// The `body_region` name of a map muscle, e.g. the one tapped.
    static func name(for muscle: BodyMuscle) -> String? {
        muscles.first { $0.value == muscle }?.key
    }

    /// The regions a tap on `name` stands for: it and the sub-regions drawn
    /// inside it (the quadriceps hold innerQuad, outerQuad and hipFlexors), as
    /// the map hands back the parent for a tap on any of them.
    static func covered(by name: String) -> Set<String> {
        guard let muscle = muscle(for: name) else { return [name] }
        return Set([name] + muscle.subGroups.compactMap(Self.name(for:)))
    }

    /// The map's name for a region ("Hamstring"); the raw name when unknown.
    static func title(for name: String) -> String {
        muscle(for: name)?.displayName ?? name
    }
}

/// Front and back body diagrams with regions shaded from the body's grey to
/// the accent colour. Either primary regions in the accent and secondary ones
/// lighter, or each region by its intensity (the "Muscles worked" diagram).
/// Draws nothing when no region resolves.
struct MuscleMapView: View {
    /// The body drawn, chosen in Profile and stored under `storageKey`.
    enum Gender: String, CaseIterable {
        case male, female

        static let storageKey = "muscleMapBody"

        /// The stored choice; male when none is stored or it's unknown.
        static func stored(in defaults: UserDefaults = .standard) -> Gender {
            defaults.string(forKey: storageKey).flatMap(Gender.init(rawValue:)) ?? .male
        }

        var title: String {
            switch self {
            case .male: return "Male"
            case .female: return "Female"
            }
        }

        /// Width over height of one side's drawing, from MuscleMap's view boxes.
        var sideAspectRatio: CGFloat { self == .female ? 650.0 / 1450.0 : 727.0 / 1280.0 }

        fileprivate var bodyGender: BodyGender { self == .female ? .female : .male }
    }

    /// The regions to draw, each muscle once. A region in both lists is primary.
    struct Highlights {
        let primary: [BodyMuscle]
        let secondary: [BodyMuscle]

        var isEmpty: Bool { primary.isEmpty && secondary.isEmpty }
    }

    /// How far each muscle is shaded toward the accent colour, 0…1.
    private let shades: [(muscle: BodyMuscle, share: Double)]
    let gender: Gender

    /// Secondary regions sit a little under halfway from the body's grey to the accent.
    private static let secondaryShare = 0.45
    /// The palest a worked region gets, so a little work still shows.
    private static let minimumIntensityShare = 0.2

    init(primary: [String], secondary: [String], gender: Gender = .male) {
        let highlights = Self.highlights(primary: primary, secondary: secondary)
        shades = highlights.primary.map { (muscle: $0, share: 1.0) }
            + highlights.secondary.map { (muscle: $0, share: Self.secondaryShare) }
        self.gender = gender
    }

    /// Shades each region by its intensity, 0…1 (1 is the hardest-worked).
    /// Unknown regions and zero intensities are skipped.
    init(intensities: [String: Double], gender: Gender = .male) {
        shades = Self.intensityShares(intensities)
            .sorted { $0.key.rawValue < $1.key.rawValue }
            .map { (muscle: $0.key, share: $0.value) }
        self.gender = gender
    }

    static func highlights(primary: [String], secondary: [String]) -> Highlights {
        var seen: Set<BodyMuscle> = []
        func resolve(_ names: [String]) -> [BodyMuscle] {
            names.compactMap(BodyRegion.muscle(for:)).filter { seen.insert($0).inserted }
        }
        let primaryMuscles = resolve(primary)
        return Highlights(primary: primaryMuscles, secondary: resolve(secondary))
    }

    /// The shade for each region with work: intensity 1 is the accent, and any
    /// intensity above 0 is at least `minimumIntensityShare`.
    static func intensityShares(_ intensities: [String: Double]) -> [BodyMuscle: Double] {
        var shares: [BodyMuscle: Double] = [:]
        for (name, intensity) in intensities where intensity > 0 {
            guard let muscle = BodyRegion.muscle(for: name) else { continue }
            let share = minimumIntensityShare + (1 - minimumIntensityShare) * min(intensity, 1)
            shares[muscle] = max(shares[muscle] ?? 0, share)
        }
        return shares
    }

    var isHidden: Bool { shades.isEmpty }

    private static let bodyFill = Color(.systemGray4)
    private static let style = BodyViewStyle(defaultFillColor: bodyFill, headColor: Color(.systemGray3))

    /// Blends rather than lowering opacity: a translucent muscle would show the
    /// background, so a lightly worked one would look paler than an unworked one.
    private static func color(share: Double) -> Color {
        Color.Theme.accent.mix(with: bodyFill, by: 1 - share)
    }


    @Environment(\.colorScheme) private var colorScheme
    @Environment(\.displayScale) private var displayScale

    var body: some View {
        if !isHidden {
            HStack(spacing: 16) {
                ForEach([BodySide.front, .back], id: \.self) { side in
                    Color.clear
                        .aspectRatio(gender.sideAspectRatio, contentMode: .fit)
                        .overlay {
                            GeometryReader { proxy in
                                if let image = drawing(side: side, size: proxy.size) {
                                    Image(decorative: image, scale: displayScale)
                                }
                            }
                        }
                }
            }
        }
    }

    /// One side drawn to a bitmap. Shown live, BodyView overlays a "Not
    /// selected" button per region (40 for the two sides) that neither
    /// .accessibilityHidden nor a parent's .accessibilityElement(children:
    /// .ignore) suppresses, and installs a tap gesture that swallows taps meant
    /// for a surrounding row. An image has neither; callers label the diagram
    /// as a whole.
    @MainActor
    private func drawing(side: BodySide, size: CGSize) -> CGImage? {
        guard size.width > 0, size.height > 0 else { return nil }
        let view = shades.reduce(BodyView(gender: gender.bodyGender, side: side, style: Self.style)) { view, shade in
            view.highlight(shade.muscle, color: Self.color(share: shade.share))
        }
        // Sub-groups (innerQuad, frontDeltoid) are hidden by
        // default and would not draw; unhighlighted ones take
        // their parent's colour.
        .showSubGroups()
        .frame(width: size.width, height: size.height)
        // The renderer has no environment of its own: without this the
        // system greys resolve light in dark mode.
        .environment(\.colorScheme, colorScheme)
        let renderer = ImageRenderer(content: view)
        renderer.scale = displayScale
        return renderer.cgImage
    }
}

/// Front and back body maps to tap a muscle on, for browsing by muscle. Drawn
/// live, unlike `MuscleMapView`: each muscle is its own VoiceOver button, which
/// is what a picker wants. `onSelect` gets the tapped region's `body_region`
/// name; the selected one is in the accent.
struct MuscleMapPicker: View {
    var selected: String?
    var onSelect: (String) -> Void

    @AppStorage(MuscleMapView.Gender.storageKey) private var gender: MuscleMapView.Gender = .male

    private static let style = BodyViewStyle(defaultFillColor: Color(.systemGray4), selectionColor: Color.Theme.accent,
                                             selectionStrokeColor: Color.Theme.accent, headColor: Color(.systemGray3))

    enum Side: CaseIterable {
        case front, back

        fileprivate var bodySide: BodySide { self == .back ? .back : .front }
    }

    /// A muscle's VoiceOver element on one side of the map, where it sits in a
    /// side drawn at a given size.
    struct AccessibilityTarget {
        /// The `body_region` the element is labelled with.
        let region: String?
        let frame: CGRect
        let activationPoint: CGPoint
        /// The `body_region` a tap at `activationPoint` selects; nil for none.
        let tapped: String?
    }

    /// The elements VoiceOver and UI tests reach the muscles by (#2414).
    static func accessibilityTargets(gender: MuscleMapView.Gender, side: Side, size: CGSize) -> [AccessibilityTarget] {
        BodyView.accessibilityTargets(gender: gender.bodyGender, side: side.bodySide, size: size).map { target in
            let tapped = BodyView.muscle(at: target.activationPoint, gender: gender.bodyGender, side: side.bodySide, size: size)
            return AccessibilityTarget(region: BodyRegion.name(for: target.muscle), frame: target.frame,
                                       activationPoint: target.activationPoint, tapped: tapped.flatMap(BodyRegion.name(for:)))
        }
    }

    var body: some View {
        HStack(spacing: 16) {
            ForEach(Side.allCases, id: \.self) { side in
                BodyView(gender: gender.bodyGender, side: side.bodySide, style: Self.style)
                    .selected(selected.flatMap(BodyRegion.muscle(for:)))
                    .onMuscleSelected { muscle, _ in
                        if let name = BodyRegion.name(for: muscle) { onSelect(name) }
                    }
                    .aspectRatio(gender.sideAspectRatio, contentMode: .fit)
            }
        }
    }
}

#Preview("Hip Hinge (Conventional)") {
    MuscleMapView(primary: ["gluteal", "hamstring"], secondary: ["lowerBack", "adductors"])
        .frame(height: 280)
        .padding()
}

#Preview("Muscles worked") {
    MuscleMapView(intensities: ["quadriceps": 1, "gluteal": 0.8, "upperBack": 0.6, "biceps": 0.3, "hamstring": 0.25])
        .frame(height: 280)
        .padding()
}
