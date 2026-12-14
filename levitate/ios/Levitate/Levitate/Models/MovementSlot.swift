import Foundation

// Movement slots (ADR 039): a workout entry that names only a movement — shown
// as "Any <movement>" — so the trainee picks the exercise at workout time.
// Sets, reps and reps in reserve are shared; the target weight is set per
// equipment type, per set.

/// A movement slot set's target weight for one equipment type.
struct WorkoutExerciseSetLoad: Codable, Hashable {
    let equipmentType: String
    let targetWeight: Double
    let targetWeightUnit: String

    enum CodingKeys: String, CodingKey {
        case equipmentType    = "equipment_type"
        case targetWeight     = "target_weight"
        case targetWeightUnit = "target_weight_unit"
    }
}

/// One exercise the trainee may pick for a slot, as resolved by the server.
struct MovementSlotOption: Codable, Hashable, Identifiable {
    let exerciseId: String
    let name: String
    let equipmentType: String
    let resistanceType: String?
    let weightType: String?
    let laterality: Laterality
    let isCustom: Bool
    /// The option's movement and family, sent for movement and body-area
    /// slots so the drill-down picker needs no more requests (ADR 041).
    var movementId: String? = nil
    var movementName: String? = nil
    var familyId: String? = nil
    var familyName: String? = nil
    /// The option's figure (ADR 055): its family's, else its movement's.
    var pose: Pose? = nil
    /// The movement's own figure, sent with the movement fields.
    var movementPose: Pose? = nil

    var id: String { exerciseId }

    var isBilateral: Bool { laterality.isBilateral }

    enum CodingKeys: String, CodingKey {
        case name
        case exerciseId     = "exercise_id"
        case equipmentType  = "equipment_type"
        case resistanceType = "resistance_type"
        case weightType     = "weight_type"
        case laterality
        case isCustom       = "is_custom"
        case movementId     = "movement_id"
        case movementName   = "movement_name"
        case familyId       = "family_id"
        case familyName     = "family_name"
        case pose
        case movementPose   = "movement_pose"
    }
}

extension MovementSlotOption {
    /// Decodes `laterality` with its `is_bilateral` fallback; the rest as
    /// synthesized decoding would.
    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        exerciseId = try c.decode(String.self, forKey: .exerciseId)
        name = try c.decode(String.self, forKey: .name)
        equipmentType = try c.decode(String.self, forKey: .equipmentType)
        resistanceType = try c.decodeIfPresent(String.self, forKey: .resistanceType)
        weightType = try c.decodeIfPresent(String.self, forKey: .weightType)
        laterality = try Laterality.decode(from: decoder)
        isCustom = try c.decode(Bool.self, forKey: .isCustom)
        movementId = try c.decodeIfPresent(String.self, forKey: .movementId)
        movementName = try c.decodeIfPresent(String.self, forKey: .movementName)
        familyId = try c.decodeIfPresent(String.self, forKey: .familyId)
        familyName = try c.decodeIfPresent(String.self, forKey: .familyName)
        // Lenient: a pose this build can't draw is no pose.
        pose = try? c.decodeIfPresent(Pose.self, forKey: .pose)
        movementPose = try? c.decodeIfPresent(Pose.self, forKey: .movementPose)
    }
}

extension WorkoutExercise {
    var isMovementSlot: Bool { slotKind == "movement" }

    /// "<Exercise> — any equipment" (ADR 040): the trainee picks the
    /// equipment version at workout time.
    var isFamilySlot: Bool { slotKind == "family" }

    /// "Any <muscle groups>" (ADR 041): the trainee picks the movement,
    /// exercise and equipment at workout time.
    var isBodyAreaSlot: Bool { slotKind == "body_area" }

    /// Any kind of slot: authored with the slot editor, alone or in a group.
    var isSlot: Bool { isMovementSlot || isFamilySlot || isBodyAreaSlot }

    /// A slot whose exercise (or, for a family slot, equipment) hasn't been
    /// picked for this session yet.
    var needsSlotPick: Bool { isSlot && chosenExerciseId == nil }

    /// "Any <movement>" or "Any <groups>", shown under a picked slot's
    /// exercise name.
    var slotSubtitle: String? {
        isMovementSlot || isBodyAreaSlot ? MovementSlotCopy.title(movementName.isEmpty ? exerciseName : movementName) : nil
    }

    /// A slot's own title whatever has been picked for it — "Any Deadlift",
    /// "Deadlift — any equipment" — naming it as an option of a Choose one
    /// group. Nil for a specific exercise.
    var slotTitle: String? {
        isFamilySlot ? FamilySlotCopy.title(exerciseName) : slotSubtitle
    }

    /// The option a slot opens on: the server's preselection (the trainee's
    /// last-done version), else its first. Nil for anything else.
    var preselectedSlotOption: MovementSlotOption? {
        guard isSlot, let options, let first = options.first else { return nil }
        return options.first { $0.exerciseId == selectedExerciseId } ?? first
    }

    /// The name a picked slot's sets log under: the exercise's own, so history
    /// and progress follow it. Nil before a pick, when the movement name is sent.
    var slotLoggedName: String? { chosenExerciseId == nil ? nil : exerciseName }

    /// This slot running as `option`: its name, equipment and laterality, and
    /// each set's target weight taken from that equipment's load (none where
    /// the author set none). The id stays the slot's, so sets log against it,
    /// and the loads stay so the trainee can switch again.
    func resolvingSlot(choosing option: MovementSlotOption) -> WorkoutExercise {
        let resolvedSets = sets?.map { set in
            let load = set.loads?.first { $0.equipmentType == option.equipmentType }
            return WorkoutExerciseSet(
                id: set.id, workoutExerciseId: set.workoutExerciseId, setIndex: set.setIndex, setType: set.setType,
                repsLo: set.repsLo, repsHi: set.repsHi, durationSec: set.durationSec, tempo: set.tempo,
                targetRirLo: set.targetRirLo, targetRirHi: set.targetRirHi,
                targetWeight: load?.targetWeight, targetWeightUnit: load?.targetWeightUnit,
                weightHint: set.weightHint, restAfterSec: set.restAfterSec, notes: set.notes, loads: set.loads
            )
        }
        var picked = WorkoutExercise(
            id: id, workoutId: workoutId, movementId: movementId, movementName: movementName,
            exerciseName: option.name, exerciseType: exerciseType, section: section, sectionId: sectionId,
            sortOrder: sortOrder, suggestedSets: suggestedSets, suggestedReps: suggestedReps,
            resistanceType: option.resistanceType, weightType: option.weightType, laterality: option.laterality,
            suggestedDuration: suggestedDuration, suggestedDistance: suggestedDistance, distanceUnit: distanceUnit,
            restDuration: restDuration, interSideRestSec: interSideRestSec, notes: notes, supersetId: supersetId,
            isOptional: isOptional, movementNotes: movementNotes, videoURL: videoURL, hasPhoto: hasPhoto,
            movementInstructions: movementInstructions, exerciseCatalogId: option.exerciseId,
            sets: resolvedSets, alternatives: alternatives, interval: interval, cardio: cardio,
            slotKind: slotKind, familyId: familyId, muscleGroups: muscleGroups,
            defaultExerciseId: defaultExerciseId, excludedExerciseIds: excludedExerciseIds,
            options: options, selectedExerciseId: selectedExerciseId, pose: pose
        )
        picked.chosenExerciseId = option.exerciseId
        return picked
    }

    /// A slot resolved to its current pick, else the server's preselection,
    /// else its first option. Anything else, or a slot with no options, is
    /// returned as is.
    func resolvingSlotSelection() -> WorkoutExercise {
        guard isSlot, let options, let first = options.first else { return self }
        let id = chosenExerciseId ?? selectedExerciseId
        return resolvingSlot(choosing: options.first { $0.exerciseId == id } ?? first)
    }

    /// This slot with `option` added to its options, e.g. an equipment version
    /// created mid-workout, so it can be picked at once.
    func addingSlotOption(_ option: MovementSlotOption) -> WorkoutExercise {
        var copy = self
        var list = options ?? []
        if !list.contains(where: { $0.exerciseId == option.exerciseId }) { list.append(option) }
        copy.options = list
        return copy
    }
}

extension MovementSlotOption {
    /// An exercise as a slot option, e.g. one just created.
    init(exercise: Exercise) {
        self.init(exerciseId: exercise.id, name: exercise.name,
                  equipmentType: MovementSlotEquipment.type(resistanceType: exercise.resistanceType, weightType: exercise.weightType),
                  resistanceType: exercise.resistanceType, weightType: exercise.weightType,
                  laterality: exercise.laterality, isCustom: exercise.isCustom, pose: exercise.pose)
    }
}

enum MovementSlotPicker {
    /// How a picker row names `option` of `slot`: a movement slot's option by
    /// its own name; a family slot's — whose options share the family's name —
    /// by its equipment and that equipment's load for the set at `setIndex`,
    /// e.g. "Barbell · 225 lb".
    static func rowTitle(_ option: MovementSlotOption, in slot: WorkoutExercise, setIndex: Int) -> String {
        guard slot.isFamilySlot else { return option.name }
        let label = equipmentLabel(option)
        let sets = slot.sets ?? []
        let row = sets.first(where: { $0.setIndex == setIndex }) ?? sets.last(where: { $0.setType == "working" }) ?? sets.last
        guard let load = row?.loads?.first(where: { $0.equipmentType == option.equipmentType }) else { return label }
        return "\(label) · \(MovementSlotDraft.format(load.targetWeight)) \(load.targetWeightUnit)"
    }

    /// An option's equipment, e.g. "Barbell"; "Band" or "Bodyweight" for
    /// the no-load kinds.
    static func equipmentLabel(_ option: MovementSlotOption) -> String {
        if !option.equipmentType.isEmpty { return MovementSlotEquipment.label(option.equipmentType) }
        return option.resistanceType.map { MovementSlotEquipment.label($0) } ?? "No Equipment"
    }

    struct Group: Identifiable {
        let title: String
        let options: [MovementSlotOption]
        var id: String { title }
    }

    /// A slot's options grouped by equipment, in label order, with the
    /// no-equipment ones last.
    static func groups(_ options: [MovementSlotOption]) -> [Group] {
        let byEquipment = Dictionary(grouping: options, by: \.equipmentType)
        let ordered = byEquipment.keys.filter { !$0.isEmpty }.sorted {
            MovementSlotEquipment.label($0) < MovementSlotEquipment.label($1)
        } + (byEquipment[""] == nil ? [] : [""])
        return ordered.map { equipment in
            Group(title: equipment.isEmpty ? "No Equipment" : MovementSlotEquipment.label(equipment),
                  options: byEquipment[equipment] ?? [])
        }
    }
}

enum MovementSlotPrefill {
    /// The weight to pre-fill for a picked slot's `setIndex`-th set: that
    /// equipment's load, in the trainee's unit, else the weight last logged
    /// for the exercise, else blank.
    static func weightText(for exercise: WorkoutExercise, setIndex: Int, weightUnit: String, lastLogged: SetLog?) -> String {
        if let row = exercise.sets?.first(where: { $0.setIndex == setIndex }), let weight = row.targetWeight {
            return MovementSlotDraft.format(PrescribedTarget.convert(weight, from: row.targetWeightUnit ?? "lb", to: weightUnit))
        }
        if let last = lastLogged, let weight = last.weight {
            return MovementSlotDraft.format(PrescribedTarget.convert(weight, from: last.weightUnit, to: weightUnit))
        }
        return ""
    }
}

enum MovementSlotEquipment {
    /// The equipment type loads are keyed by, matching the server's
    /// `EquipmentType`: the weight type for free weights, else the machine or
    /// cable; empty for bodyweight and bands, which take no load.
    static func type(resistanceType: String?, weightType: String?) -> String {
        switch resistanceType {
        case "weight": return weightType ?? ""
        case "machine": return "machine"
        case "dumbbell", "barbell", "kettlebell": return resistanceType ?? ""
        case "cable": return "cable_pulley"
        default: return ""
        }
    }

    /// "cable_pulley" → "Cable Pulley".
    static func label(_ equipment: String) -> String {
        equipment.split(separator: "_").map { $0.prefix(1).uppercased() + $0.dropFirst() }.joined(separator: " ")
    }
}

/// An exercise of the slot's movement, as listed in the slot editor.
struct MovementSlotExercise: Identifiable, Hashable {
    let id: String
    let name: String
    let equipmentType: String
    let isCustom: Bool
    var pose: Pose? = nil

    /// The catalog and the user's own exercises of `movementId`, by name.
    static func of(movementId: String, catalog: [Exercise], mine: [Exercise]) -> [MovementSlotExercise] {
        var seen = Set<String>()
        return (mine + catalog)
            .filter { $0.movementId == movementId && seen.insert($0.id).inserted }
            .map {
                MovementSlotExercise(id: $0.id, name: $0.name,
                                     equipmentType: MovementSlotEquipment.type(resistanceType: $0.resistanceType,
                                                                               weightType: $0.weightType),
                                     isCustom: $0.isCustom, pose: $0.pose)
            }
            .sorted { $0.name.localizedCaseInsensitiveCompare($1.name) == .orderedAscending }
    }

    /// The catalog and the user's own equipment versions of `familyId`. They
    /// share the family's name, so each is named by its equipment.
    static func of(familyId: String, catalog: [Exercise], mine: [Exercise]) -> [MovementSlotExercise] {
        var seen = Set<String>()
        return (mine + catalog)
            .filter { $0.familyId == familyId && seen.insert($0.id).inserted }
            .map {
                let equipment = MovementSlotEquipment.type(resistanceType: $0.resistanceType, weightType: $0.weightType)
                return MovementSlotExercise(id: $0.id, name: $0.equipmentLabel ?? "No Equipment",
                                            equipmentType: equipment, isCustom: $0.isCustom, pose: $0.pose)
            }
            .sorted { $0.name.localizedCaseInsensitiveCompare($1.name) == .orderedAscending }
    }
}

/// The slot editor's state, free of view code so it can be tested.
struct MovementSlotDraft: Equatable {
    struct SetRow: Identifiable, Equatable {
        var id = UUID()
        var setType = "working"
        var repsLo = ""
        var repsHi = ""
        var rirLo = ""
        var rirHi = ""
    }

    var sets: [SetRow]
    /// Weight text by equipment type, then by set row.
    private(set) var weights: [String: [UUID: String]] = [:]
    private(set) var units: [String: String] = [:]
    private(set) var hiddenExerciseIds: Set<String> = []
    var defaultExerciseId: String?

    init() {
        sets = (0..<3).map { _ in SetRow(repsLo: "8", repsHi: "10") }
    }

    /// `setCount` working sets of `reps`, no loads: a slot added from an
    /// exercise's suggested sets and reps.
    init(setCount: Int, reps: Int?) {
        let text = reps.map(String.init) ?? ""
        sets = (0..<max(setCount, 1)).map { _ in SetRow(repsLo: text, repsHi: text) }
    }

    init(exercise: WorkoutExercise) {
        let stored = (exercise.sets ?? []).sorted { $0.setIndex < $1.setIndex }
        sets = []
        for set in stored {
            let row = SetRow(setType: set.setType,
                             repsLo: set.repsLo.map(String.init) ?? "",
                             repsHi: set.repsHi.map(String.init) ?? "",
                             rirLo: set.targetRirLo.map(String.init) ?? "",
                             rirHi: set.targetRirHi.map(String.init) ?? "")
            sets.append(row)
            for load in set.loads ?? [] {
                weights[load.equipmentType, default: [:]][row.id] = Self.format(load.targetWeight)
                units[load.equipmentType] = load.targetWeightUnit
            }
        }
        if sets.isEmpty { sets = MovementSlotDraft().sets }
        hiddenExerciseIds = Set(exercise.excludedExerciseIds ?? [])
        defaultExerciseId = exercise.defaultExerciseId
    }

    static func format(_ value: Double) -> String {
        value.truncatingRemainder(dividingBy: 1) == 0 ? String(Int(value)) : String(value)
    }

    func weightText(equipment: String, setID: UUID) -> String {
        weights[equipment]?[setID] ?? ""
    }

    mutating func setWeightText(_ text: String, equipment: String, setID: UUID) {
        weights[equipment, default: [:]][setID] = text
    }

    func unit(for equipment: String) -> String {
        units[equipment] ?? "lb"
    }

    mutating func setUnit(_ unit: String, for equipment: String) {
        units[equipment] = unit
    }

    /// Adds a set copying the last one, loads included.
    mutating func addSet() {
        var row = sets.last ?? SetRow(repsLo: "8", repsHi: "10")
        let source = row.id
        row.id = UUID()
        sets.append(row)
        for equipment in weights.keys {
            let copied = weights[equipment]?[source]
            weights[equipment]?[row.id] = copied
        }
    }

    mutating func removeSets(at offsets: IndexSet) {
        let removed = offsets.map { sets[$0].id }
        for index in offsets.reversed() { sets.remove(at: index) }
        for equipment in weights.keys {
            for id in removed { weights[equipment]?[id] = nil }
        }
    }

    /// Hides or shows an exercise. Hiding the default clears it.
    mutating func toggleHidden(_ exerciseId: String) {
        if hiddenExerciseIds.remove(exerciseId) == nil {
            hiddenExerciseIds.insert(exerciseId)
            if defaultExerciseId == exerciseId { defaultExerciseId = nil }
        }
    }

    /// Hidden exercises and the default belong to one movement; a new
    /// movement starts with every exercise shown and no default.
    mutating func resetForNewMovement() {
        hiddenExerciseIds = []
        defaultExerciseId = nil
    }

    var excludedExerciseIds: [String] { hiddenExerciseIds.sorted() }

    private func hasLoads(_ equipment: String) -> Bool {
        sets.contains { Double(weightText(equipment: equipment, setID: $0.id)) != nil }
    }

    /// Whether the editor shows Loads for a slot of `slotKind`. Tiers 1–2
    /// take no author weights (ADR 041): a body-area slot never, a movement
    /// slot only to keep or clear loads it already has. A family slot (tier 3)
    /// keeps its per-equipment loads.
    func showsLoads(slotKind: String) -> Bool {
        switch slotKind {
        case "family": return true
        case "movement": return weights.keys.contains(where: hasLoads)
        default: return false
        }
    }

    /// The equipment types that get a row of per-set weights: every type among
    /// the visible exercises, plus any that already has a load so it can be
    /// cleared.
    func equipmentTypes(exercises: [MovementSlotExercise]) -> [String] {
        var types = Set(exercises.filter { !hiddenExerciseIds.contains($0.id) }.map(\.equipmentType))
        types.formUnion(weights.keys.filter(hasLoads))
        types.remove("")
        return types.sorted()
    }

    func setBodies() -> [MovementSlotSetBody] {
        sets.enumerated().map { index, row in
            let loads = weights.keys.sorted().compactMap { equipment -> WorkoutExerciseSetLoadBody? in
                guard let weight = Double(weightText(equipment: equipment, setID: row.id)), weight > 0 else { return nil }
                return WorkoutExerciseSetLoadBody(equipment_type: equipment, target_weight: weight,
                                                  target_weight_unit: unit(for: equipment))
            }
            return MovementSlotSetBody(set_index: index, set_type: row.setType,
                                       reps_lo: Int(row.repsLo), reps_hi: Int(row.repsHi),
                                       target_rir_lo: Int(row.rirLo), target_rir_hi: Int(row.rirHi),
                                       loads: loads)
        }
    }
}

struct WorkoutExerciseSetLoadBody: Encodable, Equatable {
    let equipment_type: String
    let target_weight: Double
    let target_weight_unit: String
}

/// A slot set: the shared prescription, and its loads always sent explicitly
/// (an empty list clears them).
struct MovementSlotSetBody: Encodable, Equatable {
    let set_index: Int
    let set_type: String
    let reps_lo: Int?
    let reps_hi: Int?
    let target_rir_lo: Int?
    let target_rir_hi: Int?
    let loads: [WorkoutExerciseSetLoadBody]
}

/// Create/update body for a movement slot, or for a family slot when
/// `familyId` is set (ADR 040). The server names the slot after the movement
/// or family and clears any equipment of its own.
struct MovementSlotBody: Encodable {
    let movementId: String?
    let movementName: String
    var familyId: String? = nil
    var familyName: String? = nil
    /// Set for a body-area slot (ADR 041), which names no movement.
    var muscleGroups: [String]? = nil
    let section: String
    let sectionId: String?
    let supersetId: String?
    let isOptional: Bool
    let restDuration: Int?
    let notes: String?
    let videoURL: String?
    let defaultExerciseId: String?
    let excludedExerciseIds: [String]
    let sets: [MovementSlotSetBody]

    init(movementId: String?, movementName: String, familyId: String? = nil, familyName: String? = nil,
         section: String, sectionId: String?, supersetId: String?,
         isOptional: Bool, restDuration: Int?, notes: String?, videoURL: String?, draft: MovementSlotDraft) {
        self.movementId = movementId
        self.movementName = movementName
        self.familyId = familyId
        self.familyName = familyName
        self.section = section
        self.sectionId = sectionId
        self.supersetId = supersetId
        self.isOptional = isOptional
        self.restDuration = restDuration
        self.notes = notes
        self.videoURL = videoURL
        self.defaultExerciseId = draft.defaultExerciseId
        self.excludedExerciseIds = draft.excludedExerciseIds
        self.sets = draft.setBodies()
    }

    /// A body-area slot on `groups`. It never carries loads.
    init(bodyArea groups: [String], section: String, sectionId: String?, supersetId: String?,
         isOptional: Bool, restDuration: Int?, notes: String?, videoURL: String?, draft: MovementSlotDraft) {
        let name = MovementSlotCopy.bodyAreaName(groups)
        self.init(movementId: nil, movementName: name, section: section, sectionId: sectionId, supersetId: supersetId,
                  isOptional: isOptional, restDuration: restDuration, notes: notes, videoURL: videoURL, draft: draft)
        self.muscleGroups = groups
    }

    enum CodingKeys: String, CodingKey {
        case section, notes, sets
        case movementId          = "movement_id"
        case movementName        = "movement_name"
        case exerciseName        = "exercise_name"
        case exerciseType        = "exercise_type"
        case slotKind            = "slot_kind"
        case familyId            = "family_id"
        case muscleGroups        = "muscle_groups"
        case sectionId           = "section_id"
        case supersetId          = "superset_id"
        case isOptional          = "is_optional"
        case restDuration        = "rest_duration"
        case videoURL            = "video_url"
        case defaultExerciseId   = "default_exercise_id"
        case excludedExerciseIds = "excluded_exercise_ids"
    }

    func encode(to encoder: Encoder) throws {
        var c = encoder.container(keyedBy: CodingKeys.self)
        try c.encodeIfPresent(movementId, forKey: .movementId)
        try c.encode(movementName, forKey: .movementName)
        try c.encode(familyName ?? movementName, forKey: .exerciseName)
        try c.encode("set", forKey: .exerciseType)
        try c.encode(muscleGroups != nil ? "body_area" : familyId == nil ? "movement" : "family", forKey: .slotKind)
        try c.encodeIfPresent(familyId, forKey: .familyId)
        try c.encodeIfPresent(muscleGroups, forKey: .muscleGroups)
        try c.encode(section, forKey: .section)
        try c.encodeIfPresent(sectionId, forKey: .sectionId)
        try c.encodeIfPresent(supersetId, forKey: .supersetId)
        try c.encode(isOptional, forKey: .isOptional)
        try c.encodeIfPresent(restDuration, forKey: .restDuration)
        try c.encodeIfPresent(notes, forKey: .notes)
        try c.encodeIfPresent(videoURL, forKey: .videoURL)
        // Explicit null: an omitted default keeps the stored one on update.
        try c.encode(defaultExerciseId, forKey: .defaultExerciseId)
        try c.encode(excludedExerciseIds, forKey: .excludedExerciseIds)
        try c.encode(sets, forKey: .sets)
    }
}

enum MovementSlotDisplay {
    /// Each equipment type's load range across the slot's sets, e.g.
    /// "Barbell 95–145 lb · Dumbbell 22.5–25 kg"; nil with no loads.
    static func loadsSummary(_ sets: [WorkoutExerciseSet]) -> String? {
        var byEquipment: [String: [WorkoutExerciseSetLoad]] = [:]
        for load in sets.flatMap({ $0.loads ?? [] }) {
            byEquipment[load.equipmentType, default: []].append(load)
        }
        guard !byEquipment.isEmpty else { return nil }
        return byEquipment.keys.sorted().map { equipment in
            let loads = byEquipment[equipment] ?? []
            let weights = loads.map(\.targetWeight)
            let lo = weights.min() ?? 0, hi = weights.max() ?? 0
            let range = lo == hi ? MovementSlotDraft.format(lo)
                : "\(MovementSlotDraft.format(lo))–\(MovementSlotDraft.format(hi))"
            return "\(MovementSlotEquipment.label(equipment)) \(range) \(loads.first?.targetWeightUnit ?? "lb")"
        }.joined(separator: " · ")
    }
}

/// User-facing copy for slots. It never calls a slot an alternative or a
/// choice, which name two other features.
enum MovementSlotCopy {
    static let newTitle = "Add Movement"
    static let editTitle = "Edit Movement"
    static let loadsFooter = "Leave a weight blank for no prescribed weight on that equipment."
    static let exercisesFooter = "Turn off any exercise you don't want offered for this movement."
    static let defaultFooter = "Always selected when set. Otherwise a different exercise is suggested each day."
    static let noDefault = "First exercise"

    static func title(_ movementName: String) -> String { "Any \(movementName)" }

    /// A body-area slot's name, e.g. "Hamstrings + Hips / Glutes", matching
    /// the server's.
    static func bodyAreaName(_ groups: [String]) -> String { groups.joined(separator: " + ") }

    /// "Any Hamstrings + Hips / Glutes".
    static func bodyAreaTitle(_ groups: [String]) -> String { title(bodyAreaName(groups)) }

    static var all: [String] {
        [newTitle, editTitle, loadsFooter, exercisesFooter, defaultFooter, noDefault]
    }
}

enum FamilySlotHistory {
    /// The sets of `history` that show as a picked slot's previous session,
    /// and pre-fill its weight. Equipment versions share their family's name,
    /// so name-keyed history mixes equipment; only the picked exercise's sets,
    /// or sets logged on its equipment, count — for any slot, since a movement
    /// or body-area slot's options are versions too (ADR 041). Any other
    /// exercise's history is returned as is.
    static func sets(_ history: [SetLog], for exercise: WorkoutExercise) -> [SetLog] {
        guard exercise.isSlot, let chosen = exercise.chosenExerciseId else { return history }
        let equipment = MovementSlotEquipment.type(resistanceType: exercise.resistanceType, weightType: exercise.weightType)
        return history.filter { set in
            set.chosenExerciseID == chosen || (!equipment.isEmpty && set.equipmentType == equipment)
        }
    }
}

enum FamilySlotVersions {
    /// `slot` after "Add equipment version" from its picker, and the option to
    /// pick: a new version joins the options at once; an existing one is
    /// picked if the slot offers it. Nil means the slot hides it.
    static func apply(_ outcome: EquipmentVersionOutcome, to slot: WorkoutExercise) -> (slot: WorkoutExercise, pick: MovementSlotOption?) {
        switch outcome {
        case .created(let exercise):
            var option = MovementSlotOption(exercise: exercise)
            var updated = slot
            // A new version belongs to the exercise it was copied from, so it
            // takes that option's movement, and its family unless the server
            // named one: without them a tier 1–2 slot would list it as an
            // exercise of its own.
            if let index = slot.options?.firstIndex(where: { $0.exerciseId == sourceExerciseId(of: slot) }),
               var source = slot.options?[index] {
                option.movementId = source.movementId
                option.movementName = source.movementName
                option.familyId = exercise.familyId ?? source.familyId
                option.familyName = exercise.familyName ?? source.familyName
                // A source with no family joins the one the server put the
                // new version in, so the two list as versions of each other.
                if source.familyId == nil, let family = option.familyId {
                    source.familyId = family
                    source.familyName = option.familyName
                    updated.options?[index] = source
                }
            }
            return (updated.addingSlotOption(option), option)
        case .exists(let resistanceType, let weightType):
            return (slot, EquipmentVersionMatch.option(resistanceType: resistanceType, weightType: weightType, in: versions(of: slot)))
        }
    }

    /// The options a 409 may pick from: the source's versions. A family
    /// slot's options all are; a movement or body-area slot's are many
    /// exercises, so only the source's family — or the source alone, if it
    /// has none — so another exercise with that equipment isn't picked.
    static func versions(of slot: WorkoutExercise) -> [MovementSlotOption] {
        let options = slot.options ?? []
        guard !slot.isFamilySlot,
              let source = options.first(where: { $0.exerciseId == sourceExerciseId(of: slot) }) else { return options }
        guard let family = source.familyId else { return [source] }
        return options.filter { $0.familyId == family }
    }

    /// The exercise "Add equipment version" copies name and movement from:
    /// the picked version, else any option.
    static func sourceExerciseId(of slot: WorkoutExercise) -> String? {
        slot.chosenExerciseId ?? slot.selectedExerciseId ?? slot.options?.first?.exerciseId
    }

    /// The exercise and movement names the "Add equipment version" sheet
    /// shows: the source option's, since a movement or body-area slot's own
    /// names are its scope ("Hamstrings + Hips / Glutes"), not the exercise.
    static func sheetNames(of slot: WorkoutExercise) -> (exercise: String, movement: String) {
        guard let source = slot.options?.first(where: { $0.exerciseId == sourceExerciseId(of: slot) }) else {
            return (slot.exerciseName, slot.movementName)
        }
        return (source.familyName ?? source.name, source.movementName ?? slot.movementName)
    }
}

enum EquipmentVersionMatch {
    /// The option with this equipment: the version a 409 from "Add equipment
    /// version" means already exists.
    static func option(resistanceType: String, weightType: String?, in options: [MovementSlotOption]) -> MovementSlotOption? {
        options.first { $0.resistanceType == resistanceType && ($0.weightType ?? "") == (weightType ?? "") }
    }
}

/// User-facing copy for family slots (ADR 040). A family is an "exercise" and
/// a version is its "equipment"; never a variant, alternative or choice.
enum FamilySlotCopy {
    static let chooseEquipmentToggle = "Choose equipment during the workout"
    static let chooseEquipmentFooter = "The trainee picks the equipment each time. Turn off to add this exact equipment."
    static let editTitle = "Edit Exercise"
    static let pickerFooter = "The trainee picks which equipment to use."
    static let setsFooter = "Reps and reps in reserve are the same whichever equipment is picked."
    static let noLoads = "None of this exercise's equipment takes a weight."
    static let versionsHeader = "Equipment"
    static let noVersions = "This exercise has no equipment versions yet."
    static let versionsFooter = "Turn off any equipment you don't want offered for this exercise."
    static let defaultFooter = "Selected the first time. After that, the equipment last used for this exercise is selected."
    static let noDefault = "First equipment"

    static let addVersionRow = "Add equipment version…"
    static let addVersionTitle = "Add Equipment"
    static let addVersionFooter = "A new version of this exercise with different equipment. It's yours until you submit it for review."
    static let pickPrompt = "Pick equipment"
    static let existingHidden = "This exercise already has that equipment, but it isn't offered in this workout."
    static let existingVersion = "This exercise already has that equipment."

    static func title(_ exerciseName: String) -> String { "\(exerciseName) — any equipment" }

    /// A picked family slot's title, e.g. "Deadlift — Barbell".
    static func pickedTitle(_ exerciseName: String, equipment: String) -> String { "\(exerciseName) — \(equipment)" }

    static func hidden(_ count: Int) -> String { "\(count) equipment hidden" }

    static var all: [String] {
        [chooseEquipmentToggle, chooseEquipmentFooter, editTitle, pickerFooter, setsFooter, noLoads,
         versionsHeader, noVersions, versionsFooter, defaultFooter, noDefault, title("Deadlift"), hidden(2),
         addVersionRow, addVersionTitle, addVersionFooter, pickPrompt, existingHidden, existingVersion,
         pickedTitle("Deadlift", equipment: "Barbell")]
    }
}
