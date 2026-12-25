import Foundation

@propertyWrapper
struct DefaultFalse: Codable, Hashable {
    var wrappedValue = false

    init() {}
    init(wrappedValue: Bool) { self.wrappedValue = wrappedValue }

    init(from decoder: Decoder) throws {
        wrappedValue = try decoder.singleValueContainer().decode(Bool.self)
    }

    func encode(to encoder: Encoder) throws {
        var container = encoder.singleValueContainer()
        try container.encode(wrappedValue)
    }
}

extension KeyedDecodingContainer {
    func decode(_ type: DefaultFalse.Type, forKey key: Key) throws -> DefaultFalse {
        try decodeIfPresent(type, forKey: key) ?? DefaultFalse()
    }
}

enum SupersetGroupKind: String, Codable, Hashable {
    case superset
    case choice

    /// What the app calls a group of this kind when it has no name of its own.
    /// A Choose one group is never called a superset.
    var defaultName: String {
        switch self {
        case .superset: return "Superset"
        case .choice: return "Choose one"
        }
    }

    init(from decoder: Decoder) throws {
        let rawValue = try decoder.singleValueContainer().decode(String.self)
        self = Self(rawValue: rawValue) ?? .superset
    }
}

enum WorkoutGroupAuthoring {
    static let removeFromGroupTitle = "Remove from Group"

    static func canCreate(kind: SupersetGroupKind, selectedCount: Int, containsOptionalExercise: Bool) -> Bool {
        kind != .choice || (selectedCount >= 2 && !containsOptionalExercise)
    }

    /// Any group takes any exercise, slots included: a Choose one group can
    /// offer "Any Deadlift or Any Horizontal Pull".
    static func canJoin(_ group: Superset, exercise: WorkoutExercise) -> Bool {
        true
    }

    static func canEditExerciseOptional(groupKind: SupersetGroupKind?) -> Bool {
        groupKind != .choice
    }

    /// The edit sheets offer "Remove from Group" for a member of any kind of
    /// group, and for nothing else. `supersetId` is the member's group id,
    /// nil for a standalone exercise or one not saved yet.
    static func offersRemoveFromGroup(supersetId: String?) -> Bool {
        supersetId != nil
    }

    static let removeFromGroupFooter =
        "Keeps the exercise in the workout, on its own. Other changes on this screen are not saved."

    /// Group Settings removes a member only while the group keeps enough
    /// members for its kind: one for a superset, two for a Choose one group.
    static func canRemoveMember(kind: SupersetGroupKind, memberCount: Int) -> Bool {
        memberCount - 1 >= (kind == .choice ? 2 : 1)
    }

    /// A removal in Group Settings is saved at once, while a Kind change
    /// waits for Save, so the group must stay valid as either kind: a saved
    /// Choose one group switched to Superset still keeps two options.
    static func canRemoveMember(savedKind: SupersetGroupKind, editedKind: SupersetGroupKind, memberCount: Int) -> Bool {
        canRemoveMember(kind: savedKind, memberCount: memberCount) &&
            canRemoveMember(kind: editedKind, memberCount: memberCount)
    }

    /// The footer under Group Settings' exercise list.
    static func membersFooter(savedKind: SupersetGroupKind, editedKind: SupersetGroupKind, memberCount: Int) -> String {
        let reorder = editedKind == .choice
            ? "Drag to reorder how the options are listed."
            : "Drag to reorder how exercises rotate within the superset."
        guard canRemoveMember(savedKind: savedKind, editedKind: editedKind, memberCount: memberCount) else {
            return reorder
        }
        return reorder + " Swipe to remove one from the group; it stays in the workout on its own."
            + " A removal is saved at once, and Cancel does not undo it."
    }
}

@propertyWrapper
struct DefaultSupersetGroupKind: Codable {
    var wrappedValue: SupersetGroupKind = .superset

    init() {}
    init(wrappedValue: SupersetGroupKind) { self.wrappedValue = wrappedValue }

    init(from decoder: Decoder) throws {
        wrappedValue = try decoder.singleValueContainer().decode(SupersetGroupKind.self)
    }

    func encode(to encoder: Encoder) throws {
        var container = encoder.singleValueContainer()
        try container.encode(wrappedValue)
    }
}

/// An Int that decodes as 0 when its key is absent.
@propertyWrapper
struct DefaultZero: Codable, Hashable {
    var wrappedValue = 0

    init() {}
    init(wrappedValue: Int) { self.wrappedValue = wrappedValue }

    init(from decoder: Decoder) throws {
        wrappedValue = try decoder.singleValueContainer().decode(Int.self)
    }

    func encode(to encoder: Encoder) throws {
        var container = encoder.singleValueContainer()
        try container.encode(wrappedValue)
    }
}

extension KeyedDecodingContainer {
    func decode(_ type: DefaultZero.Type, forKey key: Key) throws -> DefaultZero {
        try decodeIfPresent(type, forKey: key) ?? DefaultZero()
    }
}

extension KeyedDecodingContainer {
    func decode(_ type: DefaultSupersetGroupKind.Type, forKey key: Key) throws -> DefaultSupersetGroupKind {
        try decodeIfPresent(type, forKey: key) ?? DefaultSupersetGroupKind()
    }
}

// MARK: - Per-set prescription

struct WorkoutExerciseSet: Identifiable, Codable {
    let id: String
    let workoutExerciseId: String
    let setIndex: Int
    let setType: String          // "warmup" | "working" | "amrap" | "max_unbroken"
    let repsLo: Int?
    let repsHi: Int?
    let durationSec: Int?
    let tempo: String?
    let targetRirLo: Int?
    let targetRirHi: Int?
    let targetWeight: Double?
    let targetWeightUnit: String?
    let weightHint: String?
    let restAfterSec: Int?
    let notes: String?
    /// A movement slot set's per-equipment target weights.
    var loads: [WorkoutExerciseSetLoad]? = nil

    enum CodingKeys: String, CodingKey {
        case id, tempo, notes, loads
        case workoutExerciseId = "workout_exercise_id"
        case setIndex          = "set_index"
        case setType           = "set_type"
        case repsLo            = "reps_lo"
        case repsHi            = "reps_hi"
        case durationSec       = "duration_sec"
        case targetRirLo       = "target_rir_lo"
        case targetRirHi       = "target_rir_hi"
        case targetWeight      = "target_weight"
        case targetWeightUnit  = "target_weight_unit"
        case weightHint        = "weight_hint"
        case restAfterSec      = "rest_after_sec"
    }

    var repsLabel: String {
        switch setType {
        case "amrap", "max_unbroken": return "AMRAP"
        default:
            if let lo = repsLo, let hi = repsHi, lo != hi { return "\(lo)–\(hi)" }
            if let lo = repsLo { return "\(lo)" }
            if let hi = repsHi { return "\(hi)" }
            return "—"
        }
    }

    /// Reps when present, otherwise duration (for timer/cardio ramps). Used by the
    /// shared SuggestedSetsView so a per-set timer ramp doesn't render "—".
    var prescriptionLabel: String {
        let reps = repsLabel
        if reps != "—" { return reps }
        if let d = durationSec { return "\(d)s" }
        return "—"
    }

    /// True when this set is timed (duration, no reps) — drives the column header.
    var isTimeBased: Bool { durationSec != nil && repsLo == nil && repsHi == nil }

    /// The numeric target load, e.g. "135 lb"; nil when only a free-text hint was given.
    var targetWeightLabel: String? {
        guard let w = targetWeight else { return nil }
        let value = w.truncatingRemainder(dividingBy: 1) == 0 ? String(Int(w)) : String(w)
        return "\(value) \(targetWeightUnit ?? "lb")"
    }

    var rirLabel: String {
        RepsInReserve.rangeLabel(lo: targetRirLo, hi: targetRirHi)
    }

    var setTypeLabel: String {
        switch setType {
        case "warmup":       return "Warm-up"
        case "working":      return "Working"
        case "amrap":        return "AMRAP"
        case "max_unbroken": return "Max"
        default:             return setType.capitalized
        }
    }
}

/// Write-side model for a single per-set prescription row.
struct WorkoutExerciseSetBody: Encodable {
    let set_index: Int
    let set_type: String
    let reps_lo: Int?
    let reps_hi: Int?
    let duration_sec: Int?
    let tempo: String?
    let target_rir_lo: Int?
    let target_rir_hi: Int?
    let target_weight: Double?
    let target_weight_unit: String?
    let weight_hint: String?
    let rest_after_sec: Int?
    let notes: String?
}

// MARK: - Exercise alternatives

struct WorkoutExerciseAlternative: Codable {
    let workoutExerciseId: String
    let movementId: String
    let movementName: String
    let sortOrder: Int
    let notes: String?
    /// The exercise this alternative is (#156), whose equipment, sides, form
    /// cues, video and pose a switch to it brings. Nil for one saved before
    /// links, whose exercise was deleted, or from an older server.
    var exerciseId: String? = nil
    var exercise: AlternativeExercise? = nil

    enum CodingKeys: String, CodingKey {
        case notes, exercise
        case workoutExerciseId = "workout_exercise_id"
        case movementId        = "movement_id"
        case movementName      = "movement_name"
        case sortOrder         = "sort_order"
        case exerciseId        = "exercise_id"
    }
}

extension WorkoutExerciseAlternative {
    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        workoutExerciseId = try c.decode(String.self, forKey: .workoutExerciseId)
        movementId = try c.decode(String.self, forKey: .movementId)
        movementName = try c.decode(String.self, forKey: .movementName)
        sortOrder = try c.decode(Int.self, forKey: .sortOrder)
        notes = try c.decodeIfPresent(String.self, forKey: .notes)
        exerciseId = try c.decodeIfPresent(String.self, forKey: .exerciseId)
        // Lenient: an exercise this build can't read leaves the alternative
        // as an unlinked one.
        exercise = try? c.decodeIfPresent(AlternativeExercise.self, forKey: .exercise)
    }
}

/// A linked alternative's exercise: a slot option's equipment, sides and
/// pose, with its movement's form cues and video.
struct AlternativeExercise: Codable, Hashable {
    let option: MovementSlotOption
    let movementNotes: String?
    let videoURL: String?
    let movementInstructions: [String]?

    enum CodingKeys: String, CodingKey {
        case movementNotes        = "movement_notes"
        case videoURL             = "video_url"
        case movementInstructions = "movement_instructions"
    }

    init(option: MovementSlotOption, movementNotes: String? = nil, videoURL: String? = nil,
         movementInstructions: [String]? = nil) {
        self.option = option
        self.movementNotes = movementNotes
        self.videoURL = videoURL
        self.movementInstructions = movementInstructions
    }

    init(from decoder: Decoder) throws {
        option = try MovementSlotOption(from: decoder)
        let c = try decoder.container(keyedBy: CodingKeys.self)
        movementNotes = try c.decodeIfPresent(String.self, forKey: .movementNotes)
        videoURL = try c.decodeIfPresent(String.self, forKey: .videoURL)
        movementInstructions = try? c.decodeIfPresent([String].self, forKey: .movementInstructions)
    }

    func encode(to encoder: Encoder) throws {
        try option.encode(to: encoder)
        var c = encoder.container(keyedBy: CodingKeys.self)
        try c.encodeIfPresent(movementNotes, forKey: .movementNotes)
        try c.encodeIfPresent(videoURL, forKey: .videoURL)
        try c.encodeIfPresent(movementInstructions, forKey: .movementInstructions)
    }
}

/// Write-side model for a single alternative movement. With `exercise_id`
/// the server takes the movement and name from that exercise.
struct WorkoutExerciseAlternativeBody: Encodable, Equatable {
    let movement_id: String
    let movement_name: String
    let sort_order: Int
    let notes: String?
    var exercise_id: String? = nil
}

// MARK: - Interval block

struct WorkoutExerciseInterval: Codable {
    let id: String
    let workoutExerciseId: String
    let workDurationSec: Int
    let restDurationSec: Int
    let rounds: Int
    let notes: String?

    enum CodingKeys: String, CodingKey {
        case id, notes, rounds
        case workoutExerciseId = "workout_exercise_id"
        case workDurationSec   = "work_duration_sec"
        case restDurationSec   = "rest_duration_sec"
    }

    var summaryLabel: String {
        "\(workDurationSec)s on / \(restDurationSec)s off × \(rounds)"
    }
}

/// Write-side model for an interval prescription.
struct WorkoutExerciseIntervalBody: Encodable {
    let work_duration_sec: Int
    let rest_duration_sec: Int
    let rounds: Int
    let notes: String?
}

// MARK: - Cardio of choice

struct WorkoutExerciseCardio: Codable {
    let id: String
    let workoutExerciseId: String
    let modality: String   // "any" | "run" | "row" | "bike" | etc.
    let notes: String?

    enum CodingKeys: String, CodingKey {
        case id, modality, notes
        case workoutExerciseId = "workout_exercise_id"
    }
}

/// Write-side model for a cardio prescription.
struct WorkoutExerciseCardioBody: Encodable {
    let modality: String
    let notes: String?
}

// MARK: - Workout

struct WorkoutSection: Identifiable, Codable, Hashable {
    let id: String
    let name: String
    let sortOrder: Int
    @DefaultFalse var isOptional: Bool = false
    /// How the section runs in a session: `guided`, `selfPaced`,
    /// or nil for the athlete's choice. Absent from older responses.
    var sessionMode: String? = nil

    enum CodingKeys: String, CodingKey {
        case id, name
        case sortOrder = "sort_order"
        case isOptional = "is_optional"
        case sessionMode = "session_mode"
    }

    static let guided = "appLeads"
    static let selfPaced = "youLead"

    /// The chip a section header shows for its session mode; none for the
    /// athlete's choice.
    static func sessionModeLabel(_ mode: String?) -> String? {
        switch mode {
        case guided: return "Guided"
        case selfPaced: return "Self-paced"
        default: return nil
        }
    }

    static func ordered(_ sections: [WorkoutSection]) -> [WorkoutSection] {
        sections.sorted {
            if $0.sortOrder != $1.sortOrder { return $0.sortOrder < $1.sortOrder }
            return $0.id < $1.id
        }
    }

    static func selectedID(in sections: [WorkoutSection], sectionId: String?, legacyName: String?) -> String? {
        let ordered = ordered(sections)
        if let sectionId, ordered.contains(where: { $0.id == sectionId }) { return sectionId }
        if let legacyName,
           let match = ordered.first(where: { $0.name.caseInsensitiveCompare(legacyName) == .orderedSame }) {
            return match.id
        }
        return ordered.first?.id
    }

    static func moving(_ sections: [WorkoutSection], from source: IndexSet, to destination: Int) -> [WorkoutSection] {
        var ordered = ordered(sections)
        let moved = source.map { ordered[$0] }
        for index in source.sorted(by: >) { ordered.remove(at: index) }
        let insertionIndex = destination - source.filter { $0 < destination }.count
        ordered.insert(contentsOf: moved, at: insertionIndex)
        return ordered.enumerated().map {
            WorkoutSection(id: $0.element.id, name: $0.element.name, sortOrder: $0.offset,
                           isOptional: $0.element.isOptional, sessionMode: $0.element.sessionMode)
        }
    }

    static let freeFormMain = WorkoutSection(id: "free-form-main", name: "Main", sortOrder: 0)
}

struct Workout: Identifiable, Codable, Hashable {
    let id: String
    let name: String
    let workoutType: String          // "personalized" | "professional"
    let defaultSessionMode: String   // "youLead" | "appLeads"
    let defaultRestDuration: Int
    let setupDuration: Int           // seconds of setup time before first exercise
    let editPermission: String       // "full" | "reorder" | "skipOnly"
    let notes: String?
    let sportId: String?
    let sportName: String?
    let exerciseCount: Int
    let rootId: String
    let version: Int
    let createdAt: String
    let updatedAt: String
    /// When the workout was archived (every version of it); nil when it is not.
    /// An archived workout leaves the library and pickers, its history stays.
    var archivedAt: String? = nil

    enum CodingKeys: String, CodingKey {
        case id, name, notes, version
        case archivedAt          = "archived_at"
        case workoutType         = "workout_type"
        case defaultSessionMode  = "default_session_mode"
        case defaultRestDuration = "default_rest_duration"
        case setupDuration       = "setup_duration"
        case editPermission      = "edit_permission"
        case sportId             = "sport_id"
        case sportName           = "sport_name"
        case exerciseCount       = "exercise_count"
        case rootId              = "root_id"
        case createdAt           = "created_at"
        case updatedAt           = "updated_at"
    }

    var sessionModeLabel: String {
        defaultSessionMode == "appLeads" ? "App Leads" : "You Lead"
    }

    var exerciseCountText: String { "\(exerciseCount) exercise\(exerciseCount == 1 ? "" : "s")" }

    /// A list row's secondary line: "You Lead · 5 exercises · Climbing".
    var listDetail: String {
        ListRowLayout.secondary([sessionModeLabel, exerciseCountText, sportName])
    }

    /// True when the user may reorder exercises during a You Lead session.
    var canReorderExercises: Bool {
        editPermission == "full" || editPermission == "reorder"
    }

    /// True when the user may add or remove exercises during a You Lead session.
    var canAddRemoveExercises: Bool {
        editPermission == "full"
    }
}

extension Workout {
    static var freeForm: Workout {
        Workout(
            id: "",
            name: "Free Form",
            workoutType: "personalized",
            defaultSessionMode: "youLead",
            defaultRestDuration: 60,
            setupDuration: 0,
            editPermission: "full",
            notes: nil,
            sportId: nil,
            sportName: nil,
            exerciseCount: 0,
            rootId: "",
            version: 0,
            createdAt: "",
            updatedAt: ""
        )
    }
}

struct WorkoutExercise: Identifiable, Codable {
    let id: String
    let workoutId: String
    let movementId: String?
    let movementName: String
    let exerciseName: String
    let exerciseType: String        // "set" | "timer" | "distance"
    let section: String             // "warmup" | "main" | "cooldown"
    let sectionId: String?
    var sortOrder: Int
    let suggestedSets: Int?
    let suggestedReps: Int?
    let resistanceType: String?
    let weightType: String?
    // var so the workout views can correct a wrong bilateral guess mid-session;
    // the change is persisted to the workout_exercise when the workout finishes.
    var laterality: Laterality
    let suggestedDuration: Int?
    let suggestedDistance: Double?
    let distanceUnit: String?
    // var so the workout views can edit rest duration mid-session;
    // the change is persisted to the workout_exercise when the workout finishes.
    var restDuration: Int?          // nil = use Workout.defaultRestDuration
    let interSideRestSec: Int?      // nil = fall back to restDuration for Left→Right transition
    let notes: String?
    var supersetId: String?
    @DefaultFalse var isOptional: Bool = false
    let movementNotes: String?
    let videoURL: String?
    let hasPhoto: Bool
    let movementInstructions: [String]?
    let exerciseCatalogId: String?
    let sets: [WorkoutExerciseSet]?         // nil when the endpoint doesn't populate sets
    var alternatives: [WorkoutExerciseAlternative]?  // nil when the endpoint doesn't populate alternatives
    let interval: WorkoutExerciseInterval?  // non-nil only for exercise_type == "interval"
    let cardio: WorkoutExerciseCardio?      // non-nil only for exercise_type == "cardio"
    /// "exercise"; "movement" for a slot shown as "Any <movement>" whose
    /// exercise the trainee picks at workout time; or "family" for a
    /// slot shown as "<Exercise> — any equipment" whose equipment the trainee
    /// picks; or "body_area" for a slot shown as "Any <groups>" whose
    /// movement and exercise the trainee picks. Nil from older servers.
    var slotKind: String? = nil
    var familyId: String? = nil
    /// A body-area slot's muscle groups, e.g. ["Hamstrings", "Hips / Glutes"].
    var muscleGroups: [String]? = nil
    var defaultExerciseId: String? = nil
    var excludedExerciseIds: [String]? = nil
    /// The exercises a slot offers the requesting user, and the one preselected.
    var options: [MovementSlotOption]? = nil
    var selectedExerciseId: String? = nil
    /// Session-only: the option picked for a slot. Set by `resolvingSlot`, never
    /// decoded; every set logged against the slot carries it.
    var chosenExerciseId: String? = nil
    /// The figure: a family slot's family, a catalog exercise's
    /// family, else the movement. Nil draws no figure.
    var pose: Pose? = nil

    enum CodingKeys: String, CodingKey {
        case id, section, notes, sets, alternatives, interval, cardio, options, pose
        case workoutId              = "workout_id"
        case movementId             = "movement_id"
        case movementName           = "movement_name"
        case exerciseName           = "exercise_name"
        case exerciseType           = "exercise_type"
        case sectionId              = "section_id"
        case sortOrder              = "sort_order"
        case suggestedSets          = "suggested_sets"
        case suggestedReps          = "suggested_reps"
        case resistanceType         = "resistance_type"
        case weightType             = "weight_type"
        case laterality
        case suggestedDuration      = "suggested_duration"
        case suggestedDistance      = "suggested_distance"
        case distanceUnit           = "distance_unit"
        case restDuration           = "rest_duration"
        case interSideRestSec       = "inter_side_rest_sec"
        case supersetId             = "superset_id"
        case isOptional             = "is_optional"
        case movementNotes          = "movement_notes"
        case videoURL               = "video_url"
        case hasPhoto               = "has_photo"
        case movementInstructions   = "movement_instructions"
        case exerciseCatalogId      = "catalog_exercise_id"
        case slotKind               = "slot_kind"
        case familyId               = "family_id"
        case muscleGroups           = "muscle_groups"
        case defaultExerciseId      = "default_exercise_id"
        case excludedExerciseIds    = "excluded_exercise_ids"
        case selectedExerciseId     = "selected_exercise_id"
    }

    var logsEachSide: Bool { laterality.logsEachSide }

    /// A set of this exercise is entered with a weight: anything but a band,
    /// and a bodyweight exercise only when its prescription loads it (a
    /// weighted lunge or pull-up), as its Suggested row shows (#55).
    var logsWeight: Bool {
        switch resistanceType {
        case "band":       return false
        case "bodyweight": return sets?.contains { $0.targetWeight != nil } ?? false
        default:           return true
        }
    }

    /// A timer or cardio exercise, logged as a duration.
    var isTimed: Bool { exerciseType == "timer" || exerciseType == "cardio" }

    /// The countdown length of a timed exercise. Nil when it has no target
    /// time, so its timer counts up instead.
    var timedTarget: Int? {
        guard isTimed, let duration = suggestedDuration, duration > 0 else { return nil }
        return duration
    }

    var isBilateral: Bool {
        get { laterality.isBilateral }
        set { laterality = laterality.settingIsBilateral(newValue) }
    }

    func sectionLabel(in sections: [WorkoutSection]) -> String {
        sections.first { $0.id == sectionId }?.name ?? section.capitalized
    }

    /// True in a warmup or cooldown section, matched by name ("Warm-up", "Cool Down").
    func isInWarmupOrCooldown(sections: [WorkoutSection]) -> Bool {
        let name = sectionLabel(in: sections).lowercased().filter(\.isLetter)
        return name == "warmup" || name == "cooldown"
    }

    /// True when the 0-based `setIndex`-th set is a working set: outside warmup and
    /// cooldown sections, and not a warm-up row of a per-set prescription.
    func isWorkingSet(at setIndex: Int, sections: [WorkoutSection]) -> Bool {
        guard !isInWarmupOrCooldown(sections: sections) else { return false }
        guard let rows = sets, rows.indices.contains(setIndex) else { return true }
        return rows[setIndex].setType != "warmup"
    }

    /// This exercise moved into (or out of) the superset `updated` reports.
    /// The update response carries only the row, without the sets, loads and
    /// slot options this copy holds, so only the membership is taken from it.
    func assigningSuperset(from updated: WorkoutExercise) -> WorkoutExercise {
        var copy = self
        copy.supersetId = updated.supersetId
        copy.sortOrder = updated.sortOrder
        return copy
    }

    /// The set type snapshotted onto the logged set, which the
    /// API's e1RM reads: "warmup" or "cooldown" by section, otherwise the
    /// prescription row's type, or "working" with no row for this set. Agrees
    /// with `isWorkingSet`.
    func loggedSetType(at setIndex: Int, sections: [WorkoutSection]) -> String {
        let section = sectionLabel(in: sections).lowercased().filter(\.isLetter)
        if section == "warmup" || section == "cooldown" { return section }
        guard let rows = sets, rows.indices.contains(setIndex) else { return "working" }
        return rows[setIndex].setType
    }

    var exerciseTypeLabel: String { Self.exerciseTypeLabel(exerciseType) }

    static func exerciseTypeLabel(_ exerciseType: String) -> String {
        switch exerciseType {
        case "set":      return "Sets & Reps"
        case "timer":    return "Timer"
        case "distance": return "Distance"
        case "interval": return "Interval"
        case "cardio":   return "Cardio"
        default:         return exerciseType.capitalized
        }
    }

    /// The title as shown, with the implement from the row's own resistance
    /// fields, e.g. "Row (Dumbbell)". Falls back to `movementName` when
    /// `exerciseName` is blank (older rows kept their title there).
    var displayName: String {
        if isFamilySlot {
            guard chosenExerciseId != nil else { return FamilySlotCopy.title(exerciseName) }
            let equipment = MovementSlotEquipment.type(resistanceType: resistanceType, weightType: weightType)
            let label = equipment.isEmpty ? (resistanceType.map { MovementSlotEquipment.label($0) } ?? "No Equipment")
                : MovementSlotEquipment.label(equipment)
            return FamilySlotCopy.pickedTitle(exerciseName, equipment: label)
        }
        if needsSlotPick { return MovementSlotCopy.title(movementName.isEmpty ? exerciseName : movementName) }
        return ExerciseNaming.displayName(exerciseName.isEmpty ? movementName : exerciseName,
                                   resistanceType: resistanceType, weightType: weightType)
    }

    /// A YouTube search for this exercise — the fallback shown when no curated
    /// `videoURL` is attached. Searches the exercise's own name with its
    /// implement, e.g. "Single-Arm Bench Press (Dumbbell)". Movement names are
    /// patterns ("Horizontal Push") since the catalog reset, so a picked slot
    /// searches its exercise, never its movement. Only a slot nothing has been
    /// picked for yet searches the movement (or, for a family slot, the family).
    var youtubeSearchURL: URL? {
        let query: String
        if needsSlotPick {
            query = isFamilySlot || movementName.isEmpty ? exerciseName : movementName
        } else {
            query = ExerciseNaming.displayName(exerciseName.isEmpty ? movementName : exerciseName,
                                               resistanceType: resistanceType, weightType: weightType)
        }
        var components = URLComponents(string: "https://www.youtube.com/results")
        components?.queryItems = [URLQueryItem(name: "search_query", value: query)]
        return components?.url
    }

    var summaryLine: String {
        // Superset contract: inside a superset, suggested_sets is nil and the set
        // count comes from Superset.rounds (shown in the superset header).
        // Omit the sets prefix for grouped exercises so the header is the
        // single source of truth.
        let inSuperset = supersetId != nil
        if let s = sets, !s.isEmpty {
            // Keep sets + reps visible even with a per-set ramp (the full per-set
            // RIR is shown in the ramp table). Reps come from the first working set.
            var parts: [String] = []
            if !inSuperset { parts.append("\(s.count) sets") }
            if let reps = s.first?.repsLabel, reps != "—" { parts.append("\(reps) reps") }
            return parts.isEmpty ? "\(s.count) sets" : parts.joined(separator: " · ")
        }
        switch exerciseType {
        case "set":
            var parts: [String] = []
            if !inSuperset, let s = suggestedSets { parts.append("\(s) sets") }
            if let r = suggestedReps { parts.append("\(r) reps") }
            if let rt = resistanceType { parts.append(rt) }
            return parts.joined(separator: " · ")
        case "timer":
            var parts: [String] = []
            if !inSuperset, let s = suggestedSets { parts.append("\(s) sets") }
            if let d = suggestedDuration { parts.append("\(d)s") }
            return parts.joined(separator: " · ")
        case "distance":
            var parts: [String] = []
            if !inSuperset, let s = suggestedSets { parts.append("\(s) sets") }
            if let dist = suggestedDistance, let unit = distanceUnit {
                parts.append("\(dist) \(unit)")
            }
            return parts.joined(separator: " · ")
        case "interval":
            return interval?.summaryLabel ?? "Interval"
        case "cardio":
            let mod = cardio?.modality ?? "any"
            return mod == "any" ? "Cardio of choice" : mod.capitalized
        default:
            return ""
        }
    }
}

extension WorkoutExercise {
    /// Decodes `laterality` with its `is_bilateral` fallback; the rest as
    /// synthesized decoding would.
    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        id = try c.decode(String.self, forKey: .id)
        workoutId = try c.decode(String.self, forKey: .workoutId)
        movementId = try c.decodeIfPresent(String.self, forKey: .movementId)
        movementName = try c.decode(String.self, forKey: .movementName)
        exerciseName = try c.decode(String.self, forKey: .exerciseName)
        exerciseType = try c.decode(String.self, forKey: .exerciseType)
        section = try c.decode(String.self, forKey: .section)
        sectionId = try c.decodeIfPresent(String.self, forKey: .sectionId)
        sortOrder = try c.decode(Int.self, forKey: .sortOrder)
        suggestedSets = try c.decodeIfPresent(Int.self, forKey: .suggestedSets)
        suggestedReps = try c.decodeIfPresent(Int.self, forKey: .suggestedReps)
        resistanceType = try c.decodeIfPresent(String.self, forKey: .resistanceType)
        weightType = try c.decodeIfPresent(String.self, forKey: .weightType)
        laterality = try Laterality.decode(from: decoder)
        suggestedDuration = try c.decodeIfPresent(Int.self, forKey: .suggestedDuration)
        suggestedDistance = try c.decodeIfPresent(Double.self, forKey: .suggestedDistance)
        distanceUnit = try c.decodeIfPresent(String.self, forKey: .distanceUnit)
        restDuration = try c.decodeIfPresent(Int.self, forKey: .restDuration)
        interSideRestSec = try c.decodeIfPresent(Int.self, forKey: .interSideRestSec)
        notes = try c.decodeIfPresent(String.self, forKey: .notes)
        supersetId = try c.decodeIfPresent(String.self, forKey: .supersetId)
        _isOptional = try c.decode(DefaultFalse.self, forKey: .isOptional)
        movementNotes = try c.decodeIfPresent(String.self, forKey: .movementNotes)
        videoURL = try c.decodeIfPresent(String.self, forKey: .videoURL)
        hasPhoto = try c.decode(Bool.self, forKey: .hasPhoto)
        movementInstructions = try c.decodeIfPresent([String].self, forKey: .movementInstructions)
        exerciseCatalogId = try c.decodeIfPresent(String.self, forKey: .exerciseCatalogId)
        sets = try c.decodeIfPresent([WorkoutExerciseSet].self, forKey: .sets)
        alternatives = try c.decodeIfPresent([WorkoutExerciseAlternative].self, forKey: .alternatives)
        interval = try c.decodeIfPresent(WorkoutExerciseInterval.self, forKey: .interval)
        cardio = try c.decodeIfPresent(WorkoutExerciseCardio.self, forKey: .cardio)
        slotKind = try c.decodeIfPresent(String.self, forKey: .slotKind)
        familyId = try c.decodeIfPresent(String.self, forKey: .familyId)
        muscleGroups = try c.decodeIfPresent([String].self, forKey: .muscleGroups)
        defaultExerciseId = try c.decodeIfPresent(String.self, forKey: .defaultExerciseId)
        excludedExerciseIds = try c.decodeIfPresent([String].self, forKey: .excludedExerciseIds)
        options = try c.decodeIfPresent([MovementSlotOption].self, forKey: .options)
        selectedExerciseId = try c.decodeIfPresent(String.self, forKey: .selectedExerciseId)
        // Lenient: a pose this build can't draw is no pose.
        pose = try? c.decodeIfPresent(Pose.self, forKey: .pose)
    }
}

struct Superset: Identifiable, Codable {
    let id: String
    let workoutId: String
    let name: String
    let section: String
    let sectionId: String?
    let sortOrder: Int
    let rounds: Int
    @DefaultSupersetGroupKind var groupKind: SupersetGroupKind = .superset
    let isOptional: Bool
    let restBetweenExercisesSec: Int
    let restAfterRoundSec: Int
    /// Seconds counted down once before the group's first exercise.
    /// Absent from a response built before it, so it decodes as 0.
    @DefaultZero var setupSec: Int = 0
    /// Both sides of each exercise in turn, or all left sides then all right.
    /// Absent from a response built before it: `perExercise`.
    @DefaultSideOrder var sideOrder: SupersetSideOrder = .perExercise

    enum CodingKeys: String, CodingKey {
        case id, name, section, rounds
        case workoutId               = "workout_id"
        case sectionId               = "section_id"
        case sortOrder               = "sort_order"
        case groupKind               = "group_kind"
        case isOptional              = "is_optional"
        case restBetweenExercisesSec = "rest_between_exercises_sec"
        case restAfterRoundSec       = "rest_after_round_sec"
        case setupSec                = "setup_sec"
        case sideOrder               = "side_order"
    }

    /// The API takes 0 to 600 seconds.
    static let maxSetupSec = 600
    static let setupFooter = "Counts down once before the first exercise. Leave at 0 for none."

    static func isValidSetupSec(_ seconds: Int?) -> Bool {
        guard let seconds else { return false }
        return (0...maxSetupSec).contains(seconds)
    }

    var displayName: String {
        name.isEmpty ? groupKind.defaultName : name
    }
}

// Represents one "step" in an App Leads session — either a single exercise or a
// superset group whose members are rotated through one set at a time.
enum WorkoutSlot {
    case single(WorkoutExercise)
    case superset(Superset, [WorkoutExercise])
    case choice(Superset, [WorkoutExercise])

    var isSingle: Bool {
        if case .single = self { return true }
        return false
    }

    /// All exercises contained in this slot (one for single, N for superset).
    var members: [WorkoutExercise] {
        switch self {
        case .single(let ex):          return [ex]
        case .superset(_, let members): return members
        case .choice(_, let options):   return options
        }
    }

    var id: String {
        switch self {
        case .single(let exercise): return exercise.id
        case .superset(let group, _), .choice(let group, _): return group.id
        }
    }

    var sectionId: String? {
        switch self {
        case .single(let exercise): return exercise.sectionId
        case .superset(let group, _), .choice(let group, _): return group.sectionId
        }
    }

    var isOptional: Bool {
        switch self {
        case .single(let exercise): return exercise.isOptional
        case .superset(let group, _), .choice(let group, _): return group.isOptional
        }
    }

    /// Units this slot contributes to the guided "Exercise X of Y" counter —
    /// one per side, so a unilateral exercise is two. A choice group counts as a
    /// single unit until an option is picked, because its laterality isn't known
    /// until then; use `guidedUnitCount(selectedChoiceIDs:)` once it is.
    var guidedUnitCount: Int { guidedUnitCount(selectedChoiceIDs: [:]) }

    /// `guidedUnitCount` resolved against the choices made so far, so a
    /// unilateral option picked from a choice group counts both of its sides.
    func guidedUnitCount(selectedChoiceIDs: [String: String]) -> Int {
        switch self {
        case .single(let exercise): return Self.units(exercise)
        case .superset(_, let members):
            return members.reduce(0) { $0 + Self.units($1) }
        case .choice(let group, _):
            guard let picked = selectedChoice(selectedChoiceIDs[group.id]) else { return 1 }
            return Self.units(picked)
        }
    }

    /// One unit per side; a movement slot not yet picked counts as one, like a
    /// Choose one group, because its laterality isn't known until then.
    static func units(_ exercise: WorkoutExercise) -> Int {
        exercise.needsSlotPick || !exercise.logsEachSide ? 1 : 2
    }

    func selectedChoice(_ exerciseID: String?) -> WorkoutExercise? {
        guard case .choice(_, let options) = self, let exerciseID else { return nil }
        return options.first { $0.id == exerciseID }
    }

    var supersetName: String? {
        if case .superset(let ss, _) = self { return ss.name }
        return nil
    }

    /// This slot with `exercise` in place of the member sharing its id: a slot
    /// once its exercise is picked, alone, in a superset or as a Choose one
    /// option. The id is the slot's, so its sets still log against it.
    func replacingMember(_ exercise: WorkoutExercise) -> WorkoutSlot {
        switch self {
        case .single(let ex):
            return ex.id == exercise.id ? .single(exercise) : self
        case .superset(let group, var members):
            guard let i = members.firstIndex(where: { $0.id == exercise.id }) else { return self }
            members[i] = exercise
            return .superset(group, members)
        case .choice(let group, var options):
            guard let i = options.firstIndex(where: { $0.id == exercise.id }) else { return self }
            options[i] = exercise
            return .choice(group, options)
        }
    }

    /// A Choose one group re-opened for another pick: each slot option back
    /// as `originals` has it, so changing the option discards a slot's pick.
    func reopeningChoice(originals: [WorkoutExercise]) -> WorkoutSlot {
        guard case .choice(let group, let options) = self else { return self }
        return .choice(group, options.map { option in
            guard option.isSlot else { return option }
            return originals.first { $0.id == option.id } ?? option
        })
    }

    static func build(exercises: [WorkoutExercise], supersets: [Superset], sections: [WorkoutSection]) -> [WorkoutSlot] {
        let supersetMap = Dictionary(uniqueKeysWithValues: supersets.map { ($0.id, $0) })
        let order = Dictionary(uniqueKeysWithValues:
            WorkoutSection.ordered(sections).enumerated().map { ($0.element.id, $0.offset) })
        let sorted = exercises.sorted {
            let lhsSection = $0.sectionId.flatMap { order[$0] } ?? Int.max
            let rhsSection = $1.sectionId.flatMap { order[$0] } ?? Int.max
            if lhsSection != rhsSection { return lhsSection < rhsSection }
            return $0.sortOrder < $1.sortOrder
        }
        var result: [WorkoutSlot] = []
        var visitedGroups = Set<String>()
        for exercise in sorted {
            guard let groupId = exercise.supersetId else {
                result.append(.single(exercise))
                continue
            }
            guard visitedGroups.insert(groupId).inserted else { continue }
            let members = sorted.filter { $0.supersetId == groupId }
            guard let group = supersetMap[groupId] else {
                result.append(contentsOf: members.map(WorkoutSlot.single))
                continue
            }
            result.append(group.groupKind == .choice ? .choice(group, members) : .superset(group, members))
        }
        return result
    }
}

struct GuidedWorkoutSkipState {
    enum Scope {
        case slot(String)
        case section(String)
    }

    var slots: [WorkoutSlot]
    let sections: [WorkoutSection]
    private(set) var skippedSlotIDs = Set<String>()
    private(set) var skippedSectionIDs = Set<String>()
    private(set) var lastSkipped: Scope?

    var activeSlots: [WorkoutSlot] {
        slots.filter { !skippedSlotIDs.contains($0.id) && !($0.sectionId.map(skippedSectionIDs.contains) ?? false) }
    }

    var totalUnits: Int { totalUnits(selectedChoiceIDs: [:]) }

    /// The "Y" in "Exercise X of Y", resolved against the choices made so far —
    /// picking a unilateral option out of a choice group adds its second side.
    func totalUnits(selectedChoiceIDs: [String: String]) -> Int {
        activeSlots.reduce(0) { $0 + $1.guidedUnitCount(selectedChoiceIDs: selectedChoiceIDs) }
    }

    func isActive(_ slot: WorkoutSlot) -> Bool {
        !skippedSlotIDs.contains(slot.id) && !(slot.sectionId.map(skippedSectionIDs.contains) ?? false)
    }

    mutating func skipSlot(at index: Int) -> Bool {
        guard slots.indices.contains(index), slots[index].isOptional else { return false }
        let id = slots[index].id
        skippedSlotIDs.insert(id)
        lastSkipped = .slot(id)
        return true
    }

    mutating func skipSection(containingSlotAt index: Int) -> Bool {
        guard slots.indices.contains(index), let sectionId = slots[index].sectionId,
              sections.first(where: { $0.id == sectionId })?.isOptional == true else { return false }
        skippedSectionIDs.insert(sectionId)
        lastSkipped = .section(sectionId)
        return true
    }

    mutating func unskipLast() {
        switch lastSkipped {
        case .slot(let id): skippedSlotIDs.remove(id)
        case .section(let id): skippedSectionIDs.remove(id)
        case nil: break
        }
        lastSkipped = nil
    }

    mutating func clearUndo() {
        lastSkipped = nil
    }

    /// Skips what a resumed session had skipped, with nothing to undo.
    mutating func restoreSkips(slotIDs: Set<String>, sectionIDs: Set<String>) {
        skippedSlotIDs = slotIDs
        skippedSectionIDs = sectionIDs
        lastSkipped = nil
    }

    /// Swaps in an updated slot (a movement slot once its exercise is picked)
    /// so the totals follow it.
    mutating func replaceSlot(at index: Int, with slot: WorkoutSlot) {
        guard slots.indices.contains(index) else { return }
        slots[index] = slot
    }
}

/// 1-based index of the side currently in progress — the "X" in "Exercise X of Y".
///
/// Free of view state so the counter can be tested directly. `isOnSecondSide` is
/// true once a unilateral exercise has moved past its left side (including the
/// switch-sides rest that leads into the right one).
func guidedExerciseStep(
    slots: [WorkoutSlot],
    isSlotActive: (Int) -> Bool,
    currentSlotIndex: Int,
    currentMemberIndex: Int,
    currentExercise: WorkoutExercise?,
    selectedChoiceIDs: [String: String],
    isOnSecondSide: Bool,
    currentSide: GroupSideOrder.Side = .both,
    totalUnits: Int
) -> Int {
    var step = 0
    for i in 0..<min(max(currentSlotIndex, 0), slots.count) where isSlotActive(i) {
        step += slots[i].guidedUnitCount(selectedChoiceIDs: selectedChoiceIDs)
    }
    guard slots.indices.contains(currentSlotIndex) else { return max(1, min(step, totalUnits)) }

    // Members already finished within the slot in progress. Only a superset
    // rotates through members — a choice slot performs the picked option alone,
    // so nothing precedes it.
    // A group running a side at a time does every member's left
    // before any right.
    if case .superset(let group, let members) = slots[currentSlotIndex] {
        if GroupSideOrder.runsPerSide(group, members: members) {
            step += GroupSideOrder.unitsBefore(
                GroupSideOrder.Step(memberIndex: currentMemberIndex, round: 1, side: currentSide), members: members)
        } else {
            for i in 0..<min(max(currentMemberIndex, 0), members.count) {
                step += WorkoutSlot.units(members[i])
            }
        }
    }

    // Within a unilateral exercise, the right side (or the switch-sides rest
    // that leads into it) is the second step. A left- or right-only exercise
    // has one side, so one step.
    let isUnilateral = currentExercise?.logsEachSide ?? false
    step += (isUnilateral && isOnSecondSide) ? 2 : 1
    return max(1, min(step, totalUnits))
}

/// What Back does in a guided session. Undoing a set never traps: an exercise
/// that was skipped without logging has an empty (or missing) log, and Back
/// moves onto it without undoing anything.
enum AppLeadsGoBack {
    enum Step: Equatable {
        /// Undo the current exercise's last set and stay on it.
        case undoCurrent
        /// Move to the previous superset member and undo its last set, if any.
        case previousMember
        /// Move to the previous slot's last member, keeping every set logged on
        /// it — the forward arrow can leave an exercise with all its sets done,
        /// and going back to look at it must not delete one.
        case previousSlot
        case nothing

        /// Whether the exercise Back lands on loses its last set. Within a
        /// superset the round is mid-way, so the previous member's set is the
        /// one to redo; a finished slot is only revisited.
        var undoesSet: Bool {
            switch self {
            case .undoCurrent, .previousMember: return true
            case .previousSlot, .nothing: return false
            }
        }
    }

    /// The round to show on a superset's last member when Back returns to it
    /// with its sets kept: the round its last logged set finished.
    static func roundOnReturn(lastMemberSetCount: Int, rounds: Int) -> Int {
        min(max(1, lastMemberSetCount), max(1, rounds))
    }

    static func step(currentSetCount: Int, isInSuperset: Bool, memberIndex: Int, slotIndex: Int) -> Step {
        if currentSetCount > 0 { return .undoCurrent }
        if isInSuperset && memberIndex > 0 { return .previousMember }
        if slotIndex > 0 { return .previousSlot }
        return .nothing
    }

    @discardableResult
    static func undoLastSet<T>(of exerciseID: String?, in logs: inout [String: [T]]) -> T? {
        guard let exerciseID else { return nil }
        return logs[exerciseID]?.popLast()
    }

    /// Undoes the exercise's last set and rolls the session's record bests back
    /// past it, so re-logging the set can earn its record again.
    @discardableResult
    static func undoLastSet(
        of exerciseID: String?, in logs: inout [String: [LoggedSet]], records: inout PersonalRecordTracker
    ) -> LoggedSet? {
        let undone = undoLastSet(of: exerciseID, in: &logs)
        if let undone { records.undo(setID: undone.id) }
        return undone
    }
}

enum AppLeadsSessionDuration {
    static func totalSeconds(
        setupDuration: Int,
        defaultRestDuration: Int,
        slots: [WorkoutSlot],
        isSlotActive: (Int) -> Bool = { _ in true },
        selectedChoiceIDs: [String: String] = [:]
    ) -> Int? {
        var total = max(0, setupDuration)

        for (index, slot) in slots.enumerated() where isSlotActive(index) {
            switch slot {
            case .single(let exercise):
                guard let count = exercise.suggestedSets, count > 0,
                      let work = workSeconds(
                        for: exercise,
                        interSideRestFallback: exercise.restDuration ?? defaultRestDuration
                      ) else { return nil }
                let rest = max(0, exercise.restDuration ?? defaultRestDuration)
                total += count * (work + rest)
            case .superset(let superset, let members):
                guard superset.rounds > 0, !members.isEmpty else { return nil }
                // A side at a time, the two sides of a member are no
                // longer back to back, so no rest between them; each round
                // has a second pass, and an after-round rest before it.
                let perSide = GroupSideOrder.runsPerSide(superset, members: members)
                var roundWork = 0
                for exercise in members {
                    guard let work = workSeconds(
                        for: exercise,
                        interSideRestFallback: superset.restBetweenExercisesSec,
                        restsBetweenSides: !perSide
                    ) else { return nil }
                    roundWork += work
                }
                let rests = GroupSideOrder.restCounts(superset, members: members)
                let betweenExercises = rests.betweenExercises * max(0, superset.restBetweenExercisesSec)
                let betweenRounds = rests.afterRound * max(0, superset.restAfterRoundSec)
                total += max(0, superset.setupSec) + superset.rounds * roundWork + betweenExercises + betweenRounds
            case .choice(let group, _):
                guard let exercise = slot.selectedChoice(selectedChoiceIDs[group.id]),
                      let count = exercise.suggestedSets, count > 0,
                      let work = workSeconds(
                        for: exercise,
                        interSideRestFallback: exercise.restDuration ?? defaultRestDuration
                      ) else { return nil }
                let rest = max(0, exercise.restDuration ?? defaultRestDuration)
                total += max(0, group.setupSec) + count * (work + rest)
            }
        }

        return total
    }

    private static func workSeconds(
        for exercise: WorkoutExercise,
        interSideRestFallback: Int? = nil,
        restsBetweenSides: Bool = true
    ) -> Int? {
        guard let duration = exercise.timedTarget else { return nil }
        guard exercise.logsEachSide else { return duration }
        guard restsBetweenSides else { return duration * 2 }

        let interSideRest = exercise.interSideRestSec
            ?? interSideRestFallback
            ?? exercise.restDuration
            ?? 0
        return duration * 2 + max(0, interSideRest)
    }
}

struct WorkoutDetail: Codable {
    let id: String
    let name: String
    let workoutType: String
    let defaultSessionMode: String
    let defaultRestDuration: Int
    let editPermission: String
    let notes: String?
    let sportId: String?
    let sportName: String?
    let setupDuration: Int
    let exerciseCount: Int
    let rootId: String
    let version: Int
    /// The author's user id; nil for catalog workouts whose author was removed.
    let createdBy: String?
    var sections: [WorkoutSection]
    var exercises: [WorkoutExercise]
    var supersets: [Superset]
    /// "user" | "ai" | "marketplace" | "coach", or
    /// "shared" for a copy of a workout someone sent.
    var origin: String? = nil
    /// Whether the adaptive engine may change this workout; off means suggestions only.
    @DefaultFalse var adaptiveEnabled: Bool = false
    /// The trainer's lineage this copy came from, for a marketplace or coach copy.
    var sourceRootId: String? = nil
    /// "user" | "engine": who wrote this version, and why.
    var versionAuthor: String? = nil
    var versionReason: String? = nil
    /// When the workout was archived; nil when it is not.
    var archivedAt: String? = nil

    enum CodingKeys: String, CodingKey {
        case id, name, notes, sections, exercises, supersets, version, origin
        case archivedAt          = "archived_at"
        case adaptiveEnabled     = "adaptive_enabled"
        case sourceRootId        = "source_root_id"
        case versionAuthor       = "version_author"
        case versionReason       = "version_reason"
        case workoutType         = "workout_type"
        case defaultSessionMode  = "default_session_mode"
        case defaultRestDuration = "default_rest_duration"
        case setupDuration       = "setup_duration"
        case editPermission      = "edit_permission"
        case sportId             = "sport_id"
        case sportName           = "sport_name"
        case exerciseCount       = "exercise_count"
        case rootId              = "root_id"
        case createdBy           = "created_by"
    }

    /// Whether `userID` authored this workout. The server only accepts
    /// structural edits from the author, and catalog workouts have none.
    func isOwned(by userID: UUID?) -> Bool {
        guard let createdBy, let userID else { return false }
        return createdBy.lowercased() == userID.uuidString.lowercased()
    }

    /// The adaptive engine's reason for this version, when the engine wrote it.
    var engineReason: String? {
        guard versionAuthor == "engine", let versionReason, !versionReason.isEmpty else { return nil }
        return versionReason
    }
}

/// The per-workout adaptive opt-in. The engine changes a
/// workout only when this is on; otherwise it offers suggestions.
enum AdaptiveOptIn {
    /// The user can toggle their own workouts, and opt in a trainer's workout
    /// they can see (which makes an adaptive copy). A trainer's own listing is
    /// never adaptive.
    static func canToggle(_ detail: WorkoutDetail, userID: UUID?) -> Bool {
        if detail.isOwned(by: userID) { return detail.workoutType != "professional" }
        return detail.workoutType == "professional"
    }

    /// Whether this workout came from a trainer — a marketplace purchase or a
    /// coach assignment, or the user's copy of one.
    static func isTrainerWorkout(_ detail: WorkoutDetail) -> Bool {
        detail.workoutType == "professional" || detail.origin == "marketplace" || detail.origin == "coach"
    }

    /// Opting in a trainer's workout needs explicit confirmation; opting out never does.
    static func requiresConfirmation(_ detail: WorkoutDetail, enabling: Bool) -> Bool {
        enabling && isTrainerWorkout(detail)
    }

    static func confirmationMessage(_ detail: WorkoutDetail) -> String {
        let trainer = detail.origin == "coach" ? "your coach's program" : "the trainer's program"
        let copy = detail.workoutType == "professional"
            ? "The app will make your own copy of this workout and adjust that copy as you train."
            : "The app will adjust your copy of this workout as you train."
        return "\(copy) Your copy will diverge from \(trainer), which is never changed."
    }
}
