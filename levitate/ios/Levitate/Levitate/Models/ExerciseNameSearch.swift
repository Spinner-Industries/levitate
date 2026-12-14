import Foundation

/// Name search for exercises and exercise families (ADR 068): a search finds
/// a row by its display name, its movement's name and any of its aliases. An
/// alias also matches with its punctuation ignored, so "rdl" finds "R.D.L.".
enum ExerciseNameSearch {
    static func matches(_ search: String, name: String, movementName: String?, aliases: [String]) -> Bool {
        let trimmed = search.trimmingCharacters(in: .whitespaces)
        return trimmed.isEmpty || matchesName(trimmed, name: name, movementName: movementName)
            || alias(matching: trimmed, in: aliases) != nil
    }

    /// The alias a row was found through, when its name and movement don't
    /// match: shown as "Also called …" under the name.
    static func matchedAlias(_ search: String, name: String, movementName: String?, aliases: [String]) -> String? {
        let trimmed = search.trimmingCharacters(in: .whitespaces)
        guard !trimmed.isEmpty, !matchesName(trimmed, name: name, movementName: movementName) else { return nil }
        return alias(matching: trimmed, in: aliases)
    }

    private static func matchesName(_ search: String, name: String, movementName: String?) -> Bool {
        name.localizedCaseInsensitiveContains(search) || (movementName ?? "").localizedCaseInsensitiveContains(search)
    }

    private static func alias(matching search: String, in aliases: [String]) -> String? {
        let searchKey = key(search)
        return aliases.first { alias in
            alias.localizedCaseInsensitiveContains(search) || (!searchKey.isEmpty && key(alias).contains(searchKey))
        }
    }

    /// The API's alias key: lowercase letters and digits only.
    private static func key(_ text: String) -> String {
        let scalars = text.lowercased().unicodeScalars.filter { ("a"..."z").contains($0) || ("0"..."9").contains($0) }
        return String(String.UnicodeScalarView(scalars))
    }
}

extension Exercise {
    func matchesSearch(_ search: String) -> Bool {
        ExerciseNameSearch.matches(search, name: displayName, movementName: movementName, aliases: aliases)
    }

    func matchedAlias(_ search: String) -> String? {
        ExerciseNameSearch.matchedAlias(search, name: displayName, movementName: movementName, aliases: aliases)
    }
}

extension ExerciseFamily {
    func matchesSearch(_ search: String) -> Bool {
        ExerciseNameSearch.matches(search, name: name, movementName: movementName, aliases: aliases)
    }

    func matchedAlias(_ search: String) -> String? {
        ExerciseNameSearch.matchedAlias(search, name: name, movementName: movementName, aliases: aliases)
    }
}

enum ExerciseAliasCopy {
    static let alsoCalledLabel = "Also called"

    static func alsoCalled(_ alias: String) -> String { "Also called \(alias)" }

    static func alsoCalledList(_ aliases: [String]) -> String { aliases.joined(separator: ", ") }
}
