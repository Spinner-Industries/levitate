import Foundation

// The add flow (ADR 042): the author picks a level — Body area, Movement,
// Exercise (any equipment) or Exact exercise — and adds from one list for it.
// Adding at a body area makes a body-area slot (ADR 041), at a movement a
// movement slot, at an exercise a family slot (ADR 040), and an exact exercise
// a plain row. A movement row drills down to its exercises and an exercise row
// to its equipment.

enum SlotDrillDown {
    /// How specific the thing being added is.
    enum Level: String, CaseIterable, Identifiable {
        case bodyArea, movement, family, exact

        var id: String { rawValue }

        var title: String {
            switch self {
            case .bodyArea: return SlotDrillDownCopy.levelBodyArea
            case .movement: return SlotDrillDownCopy.levelMovement
            case .family: return SlotDrillDownCopy.levelFamily
            case .exact: return SlotDrillDownCopy.levelExact
            }
        }
    }

    /// The `UserDefaults` key holding the last level added from.
    static let lastLevelKey = "slotDrillDown.lastLevel"

    /// The levels offered, into any group: a Choose one group can hold slots
    /// of every kind (#1816).
    static let levels = Level.allCases

    /// The level the sheet opens on: the last one used if it's offered,
    /// otherwise Exact exercise.
    static func initialLevel(stored: String?) -> Level {
        guard let level = stored.flatMap(Level.init(rawValue:)), levels.contains(level) else {
            return .exact
        }
        return level
    }

    private static func matches(_ text: String, _ search: String) -> Bool {
        let trimmed = search.trimmingCharacters(in: .whitespaces)
        return trimmed.isEmpty || text.localizedCaseInsensitiveContains(trimmed)
    }

    /// The body areas whose name matches `search`.
    static func searchGroups(_ groups: [String], search: String) -> [String] {
        groups.filter { matches($0, search) }
    }

    /// The Movement level's list: the movements the chips allow (`movements`),
    /// whose name matches `search`.
    static func listedMovements(_ all: [Movement], muscles: [Muscle], groups: Set<String>, search: String) -> [Movement] {
        movements(all, muscles: muscles, groups: groups).filter { matches($0.name, search) }
    }

    /// The Exercise level's list, by name: families matching `search` by name,
    /// movement or alias, those with a movement first and the movement-less ones
    /// apart, listed under Other.
    static func familySections(_ families: [ExerciseFamily], search: String) -> (withMovement: [ExerciseFamily], other: [ExerciseFamily]) {
        let listed = families
            .filter { $0.matchesSearch(search) }
            .sorted {
                let order = $0.name.localizedCaseInsensitiveCompare($1.name)
                return order == .orderedSame ? $0.id < $1.id : order == .orderedAscending
            }
        return (listed.filter { $0.movementId != nil }, listed.filter { $0.movementId == nil })
    }

    /// The Exercise level's list narrowed to a muscle tapped on the map: the
    /// families of the movements that work it, in their movements' order
    /// (`movements(_:workingRegion:)`) and by name within one. Families with no
    /// movement drop out. Without a region, `familySections(_:search:)`.
    static func familySections(_ families: [ExerciseFamily], search: String, movements all: [Movement],
                               region: String?) -> (withMovement: [ExerciseFamily], other: [ExerciseFamily]) {
        let listed = familySections(families, search: search)
        guard let region else { return listed }
        let ranked = movements(all, workingRegion: region, familyCounts: familyCounts(families)).map(\.id)
        let position = Dictionary(ranked.enumerated().map { ($1, $0) }, uniquingKeysWith: { first, _ in first })
        let working = listed.withMovement
            .compactMap { family in family.movementId.flatMap { position[$0] }.map { (family, $0) } }
            .enumerated()
            .sorted { ($0.element.1, $0.offset) < ($1.element.1, $1.offset) }
            .map(\.element.0)
        return (working, [])
    }

    /// How many of `families` each movement has, by movement id.
    static func familyCounts(_ families: [ExerciseFamily]) -> [String: Int] {
        families.reduce(into: [:]) { counts, family in
            if let id = family.movementId { counts[id, default: 0] += 1 }
        }
    }

    /// The movements whose muscle links include `region`, or a sub-region the
    /// map draws inside it, most directly working it first: primary on the
    /// region itself, primary on a sub-region, then secondary on each the same
    /// way (#2428). Within a rank, those linking more of its muscles lead, then
    /// those linking more muscles anywhere in the region and its sub-regions
    /// (#2445: on staging Hip Hinge and Explosive Hinge both link all three
    /// hamstring muscles as primary, and only Hip Hinge also works the
    /// adductors drawn inside them), then the standard patterns (`isPattern`,
    /// #2448), then those with more exercise families (`familyCounts`), so a
    /// staple variant beats one linking the same muscles (#2442), then by name.
    /// All of `movements`, as they are, when no region is picked.
    static func movements(_ movements: [Movement], workingRegion region: String?,
                          familyCounts: [String: Int] = [:]) -> [Movement] {
        guard let region else { return movements }
        let regions = BodyRegion.covered(by: region)
        func rank(_ movement: Movement) -> (tier: Int, links: Int, covered: Int)? {
            let links = movement.muscleLinks.filter { $0.bodyRegion.map(regions.contains) == true }
            let tiers: [(primary: Bool, own: Bool)] = [(true, true), (true, false), (false, true), (false, false)]
            for (tier, criterion) in tiers.enumerated() {
                let matching = links.filter { $0.isPrimary == criterion.primary && ($0.bodyRegion == region) == criterion.own }
                if !matching.isEmpty { return (tier, matching.count, links.count) }
            }
            return nil
        }
        return movements
            .compactMap { movement in rank(movement).map { (movement, $0) } }
            .sorted {
                if $0.1.tier != $1.1.tier { return $0.1.tier < $1.1.tier }
                if $0.1.links != $1.1.links { return $0.1.links > $1.1.links }
                if $0.1.covered != $1.1.covered { return $0.1.covered > $1.1.covered }
                let pattern = (isPattern($0.0.name), isPattern($1.0.name))
                if pattern.0 != pattern.1 { return pattern.0 }
                let counts = (familyCounts[$0.0.id] ?? 0, familyCounts[$1.0.id] ?? 0)
                if counts.0 != counts.1 { return counts.0 > counts.1 }
                let order = $0.0.name.localizedCaseInsensitiveCompare($1.0.name)
                return order == .orderedSame ? $0.0.id < $1.0.id : order == .orderedAscending
            }
            .map(\.0)
    }

    /// The standard strength patterns families are relinked onto (ADR 041,
    /// `seed_movement_patterns`), by lowercased name.
    private static let patterns: Set<String> = [
        "hip hinge", "squat", "lunge", "step-up", "hip extension", "knee flexion", "knee extension",
        "hip abduction", "hip adduction", "calf raise", "horizontal push", "vertical push",
        "horizontal pull", "vertical pull", "elbow flexion", "elbow extension", "shoulder abduction",
        "shoulder external rotation", "carry", "anti-extension", "anti-rotation", "trunk flexion",
        "trunk rotation",
    ]

    /// Whether `name` is one of the standard patterns, in any case.
    static func isPattern(_ name: String) -> Bool {
        patterns.contains(name.trimmingCharacters(in: .whitespaces).lowercased())
    }

    /// An Exercise row's subtitle: its movement, then its equipment versions.
    static func familySubtitle(_ family: ExerciseFamily) -> String {
        let equipment = family.versions
            .map { MovementSlotEquipment.label($0.equipmentType.isEmpty ? "no_equipment" : $0.equipmentType) }
            .joined(separator: ", ")
        return [family.movementName ?? "", equipment].filter { !$0.isEmpty }.joined(separator: " · ")
    }

    /// The body areas: the muscles' named groups, alphabetically.
    static func muscleGroups(_ muscles: [Muscle]) -> [String] {
        Set(muscles.map(\.muscleGroup).filter { !$0.isEmpty }).sorted()
    }

    /// `selected` in the order the body areas are listed, so a slot's name
    /// doesn't depend on tap order.
    static func orderedGroups(_ selected: Set<String>, in all: [String]) -> [String] {
        all.filter(selected.contains)
    }

    /// The movements that train one of `groups` as a primary muscle, as the
    /// server resolves a body-area slot's options, by name; every movement
    /// when no group is picked.
    static func movements(_ movements: [Movement], muscles: [Muscle], groups: Set<String>) -> [Movement] {
        let sorted = movements.sorted { $0.name.localizedCaseInsensitiveCompare($1.name) == .orderedAscending }
        guard !groups.isEmpty else { return sorted }
        let groupOf = Dictionary(muscles.map { ($0.name, $0.muscleGroup) }, uniquingKeysWith: { first, _ in first })
        return sorted.filter { movement in
            movement.muscleLinks.contains { $0.isPrimary && groups.contains(groupOf[$0.name] ?? "") }
        }
    }

    /// The exercises a body-area slot on `groups` offers, for its editor's
    /// hidden list: the catalog and the user's own set exercises of the
    /// matching movements, by name.
    static func bodyAreaExercises(groups: [String], movements all: [Movement], muscles: [Muscle],
                                  catalog: [Exercise], mine: [Exercise]) -> [MovementSlotExercise] {
        let movementIds = Set(movements(all, muscles: muscles, groups: Set(groups)).map(\.id))
        guard !groups.isEmpty else { return [] }
        var seen = Set<String>()
        return (mine + catalog)
            .filter { exercise in
                exercise.exerciseType == "set" && exercise.movementId.map(movementIds.contains) == true
                    && seen.insert(exercise.id).inserted
            }
            .map {
                MovementSlotExercise(id: $0.id, name: $0.name,
                                     equipmentType: MovementSlotEquipment.type(resistanceType: $0.resistanceType,
                                                                               weightType: $0.weightType),
                                     isCustom: $0.isCustom, pose: $0.pose)
            }
            .sorted { $0.name.localizedCaseInsensitiveCompare($1.name) == .orderedAscending }
    }

    /// The exercise an equipment version is, from the user's own and the
    /// catalog's.
    static func exercise(id: String, catalog: [Exercise], mine: [Exercise]) -> Exercise? {
        mine.first { $0.id == id } ?? catalog.first { $0.id == id }
    }

    /// The exercise that adding `family` gives when it can't be a family slot.
    /// A slot is sets and reps, so a family of timed or distance exercises
    /// (Stationary Bike, Sled Push) adds one of them, with its own duration or
    /// distance: the catalog's version, else the user's own. Nil for a family
    /// with a sets-and-reps version, which adds as a slot.
    static func exactExercise(for family: ExerciseFamily, catalog: [Exercise], mine: [Exercise]) -> Exercise? {
        let versions = family.versions.compactMap { exercise(id: $0.exerciseId, catalog: catalog, mine: mine) }
        guard !versions.contains(where: { $0.exerciseType == "set" }) else { return nil }
        return versions.first { !$0.isCustom } ?? versions.first
    }
}

/// User-facing copy for the add flow. Like the slot copy, it never says
/// alternative or choice.
enum SlotDrillDownCopy {
    static let menuItem = "Add Exercise…"
    static let title = "Add Exercise"
    static let addBy = "Add by"
    static let levelBodyArea = "Body Area"
    static let levelMovement = "Movement"
    static let levelFamily = "Exercise (Any Equipment)"
    static let levelExact = "Exact Exercise"
    static let addAtThisLevel = "Add at This Level"
    static let bodyAreaTitle = "Body Area"
    static let bodyAreaHeader = "Body Area"
    static let bodyAreaFooter = "Pick one or more to add \"any\" exercise for them."
    static let noBodyAreas = "No body areas match."
    static let searchBodyAreas = "Search body areas"
    static let movementsHeader = "Movements"
    static let allMovementsHeader = "All Movements"
    static let movementsFooter = "Tap a movement to add any exercise of it, or its arrow to see its exercises."
    static let noMovements = "No movements train these as a primary muscle."
    static let noMatchingMovements = "No movements match."
    static let searchMovements = "Search movements"
    static let familiesFooter = "Tap an exercise to add it with any equipment, or its arrow to see its equipment."
    static let otherHeader = "Other"
    static let otherFooter = "These exercises have no movement."
    static let noFamilies = "No exercises match."
    static let searchExercises = "Search exercises"
    static let byMuscle = "By Muscle"
    static let showExercises = "Show Exercises"
    static let showEquipment = "Show Equipment"
    static let exercisesHeader = "Exercises"
    static let noExercises = "This movement has no exercises yet."
    static let createExercise = "Create Exercise"
    static let equipmentHeader = "Equipment"
    static let equipmentFooter = "Pick equipment to add this exact exercise."
    static let bodyAreaEditTitle = "Edit Body Area"
    static let newBodyAreaTitle = "Add Body Area"
    static let bodyAreaPickerFooter = "The trainee picks a movement and exercise that train these muscles."
    static let bodyAreaSetsFooter = "Reps and reps in reserve are the same whichever exercise is picked. The weight comes from the trainee's history."
    static let bodyAreaExercisesFooter = "Turn off any exercise you don't want offered."
    static let noBodyAreaExercises = "No exercises train these muscles yet."

    static func clearMuscle(_ muscle: String) -> String { "Clear \(muscle) filter" }
    static func addMovement(_ movementName: String) -> String { "Add \(MovementSlotCopy.title(movementName))" }
    static func addFamily(_ exerciseName: String) -> String { "Add \(FamilySlotCopy.title(exerciseName))" }
    static func addBodyArea(_ groups: [String]) -> String {
        groups.isEmpty ? addAtThisLevel : "Add \(MovementSlotCopy.bodyAreaTitle(groups))"
    }

    static var all: [String] {
        [menuItem, title, addBy, levelBodyArea, levelMovement, levelFamily, levelExact, addAtThisLevel, bodyAreaTitle,
         bodyAreaHeader, bodyAreaFooter, noBodyAreas, searchBodyAreas, movementsHeader, allMovementsHeader,
         movementsFooter, noMovements, noMatchingMovements, searchMovements, familiesFooter, otherHeader, otherFooter,
         noFamilies, searchExercises, byMuscle, showExercises, showEquipment, exercisesHeader, noExercises, createExercise, equipmentHeader, equipmentFooter, bodyAreaEditTitle,
         newBodyAreaTitle, bodyAreaPickerFooter, bodyAreaSetsFooter, bodyAreaExercisesFooter, noBodyAreaExercises,
         clearMuscle("Hamstring"), addMovement("Hip Hinge"), addFamily("Deadlift"), addBodyArea(["Hamstrings"])]
    }
}
