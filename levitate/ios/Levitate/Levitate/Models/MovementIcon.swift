import Foundation
import UIKit

/// A movement's or progression's icon (#2265). The stored value stays a
/// string: `equipment:<asset>` for one of the equipment SVGs,
/// `pattern:<template>` for a movement-pattern figure (ADR 055), and anything
/// else is an SF Symbol name, so names saved before the picker keep rendering
/// as they did.
enum MovementIcon: Hashable {
    case equipment(String)
    case pattern(String)
    case symbol(String)

    static let defaultSymbol = "figure.strengthtraining.traditional"

    /// The equipment template SVGs in the asset catalog.
    static let equipmentNames = [
        "barbell", "dumbbell", "dumbbell-left", "dumbbell-right", "ez_bar",
        "kettlebell", "landmine", "trap_bar", "cable",
    ]

    static let curatedSymbols = [
        "figure.strengthtraining.traditional", "figure.strengthtraining.functional",
        "figure.cross.training", "figure.core.training", "figure.highintensity.intervaltraining",
        "figure.run", "figure.walk", "figure.cycling", "figure.rower", "figure.yoga",
        "figure.flexibility", "figure.cooldown", "dumbbell", "heart.circle", "timer",
    ]

    /// Each pattern template's pose; frame B is the icon.
    static let patternPoses: [String: Pose] =
        (try? JSONDecoder().decode([String: Pose].self, from: Data(patternPosesJSON.utf8))) ?? [:]

    static var patternNames: [String] { patternPoses.keys.sorted() }

    /// Every icon the picker offers, by group, as stored values.
    static var pickerGroups: [(title: String, values: [String])] {
        [
            ("Equipment", equipmentNames.map { MovementIcon.equipment($0).stored }),
            ("Patterns", patternNames.map { MovementIcon.pattern($0).stored }),
            ("Symbols", curatedSymbols),
        ]
    }

    init(_ stored: String) {
        let value = stored.trimmingCharacters(in: .whitespaces)
        if let name = value.dropPrefix("equipment:"), Self.equipmentNames.contains(name) {
            self = .equipment(name)
        } else if let key = value.dropPrefix("pattern:"), Self.patternPoses[key] != nil {
            self = .pattern(key)
        } else {
            self = .symbol(value)
        }
    }

    var stored: String {
        switch self {
        case .equipment(let name): return "equipment:\(name)"
        case .pattern(let key):    return "pattern:\(key)"
        case .symbol(let name):    return name
        }
    }

    /// The SF Symbol drawn for a `.symbol`: the name when the system has it,
    /// else the default, as the catalog rows always did.
    static func resolvedSymbol(_ name: String) -> String {
        guard !name.isEmpty, UIImage(systemName: name) != nil else { return defaultSymbol }
        return name
    }

    /// Whether this icon replaces a movement's own figure in a list row: a
    /// picked equipment or pattern icon does; a symbol, which every movement
    /// had before the picker, does not.
    var overridesPose: Bool {
        if case .symbol = self { return false }
        return true
    }

    var accessibilityLabel: String {
        switch self {
        case .equipment(let name): return Self.words(name)
        case .pattern(let key):    return "\(Self.words(key)) pattern"
        case .symbol(let name):    return Self.words(name.replacingOccurrences(of: ".", with: " "))
        }
    }

    private static func words(_ key: String) -> String {
        key.replacingOccurrences(of: "_", with: " ")
            .replacingOccurrences(of: "-", with: " ")
            .capitalized
    }
}

private extension String {
    func dropPrefix(_ prefix: String) -> String? {
        hasPrefix(prefix) ? String(dropFirst(prefix.count)) : nil
    }
}
