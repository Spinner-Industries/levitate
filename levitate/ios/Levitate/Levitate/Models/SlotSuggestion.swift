import Foundation

// Tier 1–2 slots in workout mode (ADR 041): a card with the server's
// suggestion, Shuffle for the next one, and Change to drill down from the
// slot's tier to equipment.

enum SlotSuggestionCard {
    /// Movement and body-area slots get the card; a family slot keeps its
    /// equipment menu (ADR 040).
    static func applies(to slot: WorkoutExercise) -> Bool {
        slot.isMovementSlot || slot.isBodyAreaSlot
    }

    /// The picked exercise and its equipment, e.g. "Romanian Deadlift — Dumbbell".
    static func title(for slot: WorkoutExercise) -> String {
        guard let id = slot.chosenExerciseId,
              let option = slot.options?.first(where: { $0.exerciseId == id }) else { return slot.displayName }
        return title(of: option)
    }

    /// An option as the card names it: its exercise and equipment.
    static func title(of option: MovementSlotOption) -> String {
        FamilySlotCopy.pickedTitle(option.familyName ?? option.name, equipment: MovementSlotPicker.equipmentLabel(option))
    }

    /// The option App Leads' pick step offers: the last Shuffle result, else
    /// the server's suggestion, else the first option.
    static func suggestedOption(for slot: WorkoutExercise, shuffled: String?) -> MovementSlotOption? {
        let options = slot.options ?? []
        return options.first { $0.exerciseId == (shuffled ?? slot.selectedExerciseId) } ?? options.first
    }

    /// The slot's scope, e.g. "Any Hip Hinge" or "Any Hamstrings + Hips / Glutes".
    static func subtitle(for slot: WorkoutExercise) -> String? {
        slot.slotSubtitle
    }
}

/// The Equipment menu on a tier 1–2 slot's suggestion card: the other
/// equipment versions of the exercise on screen, so a trainee can switch from
/// "Romanian Deadlift — Dumbbell" to the barbell version without drilling
/// down through Change.
enum SlotEquipmentChoices {
    /// Every option in `option`'s family, else `option` alone (an exercise
    /// with no family has one version), ordered by equipment.
    static func choices(for option: MovementSlotOption, in slot: WorkoutExercise) -> [MovementSlotOption] {
        guard let family = option.familyId else { return [option] }
        return (slot.options ?? [])
            .filter { $0.familyId == family }
            .sorted {
                MovementSlotPicker.equipmentLabel($0)
                    .localizedCaseInsensitiveCompare(MovementSlotPicker.equipmentLabel($1)) == .orderedAscending
            }
    }

    /// The option the card is showing: the trainee's pick, else the server's
    /// preselection, else the first option.
    static func current(in slot: WorkoutExercise) -> MovementSlotOption? {
        let options = slot.options ?? []
        return options.first { $0.exerciseId == (slot.chosenExerciseId ?? slot.selectedExerciseId) } ?? options.first
    }
}

enum SlotShuffle {
    /// The ids to send as `exclude`: every suggestion shown this round, and
    /// the one on screen.
    static func exclude(shown: [String], current: String?) -> [String] {
        var ids = shown
        if let current, !ids.contains(current) { ids.append(current) }
        return ids
    }

    /// What has been shown after Shuffle returned `picked`. The server starts
    /// over once every option is excluded, so a repeat begins a new round.
    static func shown(afterExcluding excluded: [String], picked: String) -> [String] {
        excluded.contains(picked) ? [picked] : excluded + [picked]
    }

    /// Shuffle for a slot added mid-session (#2205), which the server doesn't
    /// have: the first option not excluded, starting over once all are.
    static func localPick(_ options: [MovementSlotOption], exclude: [String]) -> String? {
        (options.first { !exclude.contains($0.exerciseId) } ?? options.first)?.exerciseId
    }
}

enum SlotSuggestionPrefill {
    /// The last set logged for the exact exercise a slot now runs as, from
    /// the recent-sets map, for the weight pre-fill (ADR 041).
    static func lastLogged(for picked: WorkoutExercise, in recentSets: [String: [SetLog]]) -> SetLog? {
        let keys = RecentSetsMapper.lookupKeys(for: picked, loggedMovementName: picked.exerciseName)
        let history = keys.lazy.compactMap { recentSets[$0] }.first ?? []
        return FamilySlotHistory.sets(history, for: picked).last
    }
}

/// A slot's options as the drill-down's tree: movement → exercise (family) →
/// equipment, from the movement and family each option names.
enum SlotOptionTree {
    struct Family: Identifiable, Hashable {
        let id: String
        let name: String
        let options: [MovementSlotOption]

        /// Its versions share the family's figure.
        var pose: Pose? { options.lazy.compactMap(\.pose).first }
    }

    struct MovementNode: Identifiable, Hashable {
        let id: String
        let name: String
        let families: [Family]

        var pose: Pose? { families.lazy.flatMap(\.options).compactMap(\.movementPose).first }
    }

    /// A body-area slot starts at its movements; a movement slot at its
    /// exercises.
    static func startsAtMovements(_ slot: WorkoutExercise) -> Bool {
        slot.isBodyAreaSlot
    }

    static func movements(_ options: [MovementSlotOption]) -> [MovementNode] {
        let grouped = Dictionary(grouping: options) { $0.movementId ?? "" }
        return grouped.map { id, options in
            MovementNode(id: id, name: options.first?.movementName ?? "Other", families: families(options))
        }
        .sorted { $0.name.localizedCaseInsensitiveCompare($1.name) == .orderedAscending }
    }

    /// The options grouped by family, by name; an option without a family is
    /// an exercise of its own.
    static func families(_ options: [MovementSlotOption]) -> [Family] {
        let grouped = Dictionary(grouping: options) { $0.familyId ?? $0.exerciseId }
        return grouped.map { id, options in
            Family(id: id, name: options.first?.familyName ?? options.first?.name ?? "", options: options)
        }
        .sorted { $0.name.localizedCaseInsensitiveCompare($1.name) == .orderedAscending }
    }
}

/// User-facing copy for the suggestion card and picker. It never says
/// alternative or choice.
enum SlotSuggestionCopy {
    static let shuffle = "Shuffle"
    static let change = "Change"
    static let pickTitle = "Pick an Exercise"
    static let movementsHeader = "Movements"
    static let exercisesHeader = "Exercises"
    static let equipmentHeader = "Equipment"
    static let equipmentMenu = "Equipment"
    static let suggested = "Suggested"
    static let pickPrompt = "Do the suggestion, shuffle for another, or change it."

    static var all: [String] {
        [shuffle, change, pickTitle, movementsHeader, exercisesHeader, equipmentHeader, equipmentMenu, suggested, pickPrompt]
    }
}
