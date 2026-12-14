import AuthKit
import Combine
import Foundation

/// One family's badges, or one movement's: the tiers earned and the next one
/// still locked, with progress toward it.
struct BadgeGroup: Identifiable, Equatable {
    let id: String
    let title: String
    let systemImage: String
    let family: BadgeFamily?
    let earned: [EarnedBadge]
    let progress: BadgeProgress?

    /// Nil once every tier is earned, or before the server reports progress.
    var nextTier: Int? { progress?.nextTier }

    /// How far from the start toward the next tier, 0–1.
    var fraction: Double? {
        guard let next = progress?.nextTier, next > 0 else { return nil }
        return min(max((progress?.current ?? 0) / Double(next), 0), 1)
    }
}

/// One record on an exercise's row, its value already in the display unit.
struct RecordLine: Equatable {
    let label: String
    let value: String
    let achievedAt: Date?
}

/// An exercise's records, newest first among exercises.
struct RecordRow: Identifiable, Equatable {
    var id: String { historyKey }
    let historyKey: String
    let name: String
    let lines: [RecordLine]
    let latest: Date?
}

@MainActor
final class RecordsAndBadgesModel: ObservableObject {
    @Published private(set) var badges: BadgesSummary?
    @Published private(set) var records: [ExerciseRecords] = []
    @Published private(set) var isLoading = false
    @Published private(set) var errorMessage: String?

    private let loadBadges: () async throws -> BadgesSummary
    private let loadRecords: () async throws -> [ExerciseRecords]

    init(
        loadBadges: @escaping () async throws -> BadgesSummary = { try await APIClient.shared.fetchBadges() },
        loadRecords: @escaping () async throws -> [ExerciseRecords] = { try await APIClient.shared.fetchRecords(workoutId: nil) }
    ) {
        self.loadBadges = loadBadges
        self.loadRecords = loadRecords
    }

    var badgeGroups: [BadgeGroup] {
        badges.map { Self.groups(earned: $0.earned, progress: $0.progress) } ?? []
    }

    /// Nothing logged yet: no record, no badge, and no progress anywhere.
    var isEmpty: Bool {
        guard let badges else { return records.isEmpty }
        return records.isEmpty && badges.earned.isEmpty && badges.progress.allSatisfy { $0.current == 0 }
    }

    func load() async {
        isLoading = true
        errorMessage = nil
        defer { isLoading = false }
        do {
            async let summary = loadBadges()
            async let exerciseRecords = loadRecords()
            let loadedBadges = try await summary
            let loadedRecords = try await exerciseRecords
            badges = loadedBadges
            records = loadedRecords
        } catch {
            errorMessage = "Failed to load records and badges."
        }
    }

    /// Groups badges by family in catalogue order, then one group per movement
    /// by name. A movement shows once it has a session or an earned tier.
    static func groups(earned: [EarnedBadge], progress: [BadgeProgress]) -> [BadgeGroup] {
        var groups: [BadgeGroup] = []
        for family in BadgeFamily.allCases where family != .movementSessions {
            groups.append(BadgeGroup(
                id: family.rawValue,
                title: family.title,
                systemImage: family.systemImage,
                family: family,
                earned: earned.filter { $0.badgeKey == family.rawValue }.sorted { $0.tier < $1.tier },
                progress: progress.first { $0.badgeKey == family.rawValue }
            ))
        }

        let movement = BadgeFamily.movementSessions
        let movementEarned = earned.filter { $0.badgeKey == movement.rawValue }
        let movementProgress = progress.filter { $0.badgeKey == movement.rawValue }
        var subjects: [String] = []
        for subject in movementProgress.compactMap(\.subject) + movementEarned.map(\.subject) where !subjects.contains(subject) {
            subjects.append(subject)
        }
        let movementGroups = subjects.map { subject -> BadgeGroup in
            let tiers = movementEarned.filter { $0.subject == subject }.sorted { $0.tier < $1.tier }
            let progress = movementProgress.first { $0.subject == subject }
            let name = [progress?.subjectName, tiers.last?.subjectName]
                .compactMap { $0 }.first { !$0.isEmpty } ?? movement.title
            return BadgeGroup(id: "\(movement.rawValue):\(subject)", title: name, systemImage: movement.systemImage,
                              family: movement, earned: tiers, progress: progress)
        }
        return groups + movementGroups.sorted { $0.title.localizedCaseInsensitiveCompare($1.title) == .orderedAscending }
    }

    /// A date on this screen: "Oct 1", with the year only when it isn't this
    /// year's.
    static func dateText(_ date: Date, now: Date = .now, calendar: Calendar = .current) -> String {
        calendar.isDate(date, equalTo: now, toGranularity: .year)
            ? date.formatted(.dateTime.month(.abbreviated).day())
            : date.formatted(.dateTime.month(.abbreviated).day().year())
    }

    /// "3 of 10", "1 of 2 weeks", "≈3.3k of ≈22k lb", "4 of 10 sessions".
    static func progressText(_ group: BadgeGroup, weightUnit: String) -> String? {
        guard let progress = group.progress, let next = progress.nextTier else { return nil }
        switch group.family {
        case .streakWeeks: return "\(Int(progress.current)) of \(next) weeks"
        case .tonnageKg:
            let current = EarnedBadge.kilogramsText(progress.current, weightUnit: weightUnit)
                .components(separatedBy: " ").first ?? ""
            return "\(current) of \(EarnedBadge.kilogramsText(Double(next), weightUnit: weightUnit))"
        case .movementSessions: return "\(Int(progress.current)) of \(next) sessions"
        default: return "\(Int(progress.current)) of \(next)"
        }
    }

    /// The tile for a group's locked next tier.
    static func nextBadge(_ group: BadgeGroup) -> EarnedBadge? {
        guard let progress = group.progress, let next = progress.nextTier else { return nil }
        return EarnedBadge(badgeKey: progress.badgeKey, subject: progress.subject ?? "",
                           subjectName: progress.subjectName ?? "", tier: next)
    }

    /// Each exercise's records in `weightUnit`, newest record first.
    static func rows(_ records: [ExerciseRecords], weightUnit: String) -> [RecordRow] {
        records.map { record in
            var lines: [RecordLine] = []
            func add(_ label: String, _ value: PersonalRecordValue?, _ text: (Double) -> String) {
                guard let value else { return }
                lines.append(RecordLine(label: label, value: text(value.value),
                                        achievedAt: value.achievedAt.flatMap(ServerDate.parse)))
            }
            add("Max weight", record.weight) { weightText($0, weightUnit: weightUnit) }
            add("Est. 1RM", record.e1rm) { weightText($0, weightUnit: weightUnit) }
            add("Best session volume", record.volume) { volumeText($0, weightUnit: weightUnit) }
            add("Longest time", record.duration) { durationText($0) }
            add("Longest distance", record.distance) { distanceText($0, weightUnit: weightUnit) }
            return RecordRow(historyKey: record.historyKey, name: record.movementName, lines: lines,
                             latest: lines.compactMap(\.achievedAt).max())
        }
        .filter { !$0.lines.isEmpty }
        .sorted { ($0.latest ?? .distantPast) > ($1.latest ?? .distantPast) }
    }

    /// A kg weight in the display unit: "100 kg", "220.5 lb".
    static func weightText(_ kilograms: Double, weightUnit: String) -> String {
        let unit = weightUnit.lowercased() == "kg" ? "kg" : "lb"
        return "\(Bodyweight.formatted(PrescribedTarget.convert(kilograms, from: "kg", to: unit))) \(unit)"
    }

    /// A kg volume in the display unit, whole and grouped: "3,307 lb".
    static func volumeText(_ kilograms: Double, weightUnit: String) -> String {
        let unit = weightUnit.lowercased() == "kg" ? "kg" : "lb"
        let value = unit == "kg" ? kilograms : kilograms / 0.45359237
        return "\(value.formatted(.number.precision(.fractionLength(0)))) \(unit)"
    }

    /// Seconds as "1:15" or "1:02:03".
    static func durationText(_ seconds: Double) -> String {
        let total = Int(seconds.rounded())
        let h = total / 3600, m = (total % 3600) / 60, s = total % 60
        return h > 0 ? String(format: "%d:%02d:%02d", h, m, s) : String(format: "%d:%02d", m, s)
    }

    /// Metres in the system the weight unit implies: km or m for kg users,
    /// mi or yd for lb users.
    static func distanceText(_ metres: Double, weightUnit: String) -> String {
        if weightUnit.lowercased() == "kg" {
            return metres >= 1000 ? "\(Bodyweight.formatted(metres / 1000)) km" : "\(Int(metres.rounded())) m"
        }
        let miles = metres / 1609.344
        return miles >= 1 ? "\(Bodyweight.formatted(miles)) mi" : "\(Int((metres / 0.9144).rounded())) yd"
    }
}
