import SwiftUI
import AuthKit

/// Records & Badges (ADR 052): every badge tier earned, with progress toward
/// each family's next one, and each exercise's personal records. Values are
/// formatted at render time, so switching the weight unit re-formats them.
struct RecordsAndBadgesView: View {
    @AppStorage("weightUnit") private var weightUnit = "lb"
    @StateObject private var model = RecordsAndBadgesModel()
    @State private var query = ""

    var body: some View {
        Group {
            if model.isLoading && model.badges == nil {
                ProgressView()
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
            } else if let message = model.errorMessage {
                ContentUnavailableView {
                    Label("Couldn't Load", systemImage: "exclamationmark.triangle")
                } description: {
                    Text(message)
                } actions: {
                    Button("Retry") { Task { await model.load() } }
                }
            } else if model.isEmpty {
                ContentUnavailableView(
                    "No Records Yet",
                    systemImage: AppIcon.records.systemImage,
                    description: Text("Log a workout and your personal records and badges will appear here.")
                )
            } else {
                content
            }
        }
        .navigationTitle("Records & Badges")
        .bugReportToolbarItem()
        .navigationBarTitleDisplayMode(.inline)
        .task { await model.load() }
        .refreshable { await model.load() }
    }

    private var content: some View {
        let groups = model.badgeGroups
        let families = groups.filter { $0.family != .movementSessions }
        let movements = groups.filter { $0.family == .movementSessions }
        let earnedMovements = movements.filter { !$0.earned.isEmpty }
        let inProgress = movements.filter { $0.earned.isEmpty }
        let rows = RecordsAndBadgesModel.rows(model.records, weightUnit: weightUnit)
            .filter { query.isEmpty || $0.name.localizedCaseInsensitiveContains(query) }

        return List {
            if query.isEmpty {
                Section("Badges") {
                    ForEach(families) { group in
                        BadgeGroupRow(group: group, weightUnit: weightUnit)
                    }
                }
                if !movements.isEmpty {
                    Section {
                        ForEach(earnedMovements) { group in
                            BadgeGroupRow(group: group, weightUnit: weightUnit)
                        }
                        if !inProgress.isEmpty {
                            DisclosureGroup("In progress (\(inProgress.count))") {
                                ForEach(inProgress) { group in
                                    CompactProgressRow(group: group, weightUnit: weightUnit)
                                }
                            }
                        }
                    } header: {
                        Text("Movement Badges")
                    } footer: {
                        Text("Earned for sessions of one movement: 10, 25, 50 and 100.")
                    }
                }
            }
            if !rows.isEmpty || !query.isEmpty {
                Section {
                    ForEach(rows) { row in
                        RecordRowView(row: row)
                    }
                } header: {
                    Text("Records")
                } footer: {
                    Text("Your best ever per exercise, newest first. Est. 1RM counts only working sets logged with reps in reserve.")
                }
            }
        }
        .listStyle(.insetGrouped)
        .searchable(text: $query, prompt: "Search exercises")
        .overlay {
            if !query.isEmpty && rows.isEmpty {
                ContentUnavailableView.search(text: query)
            }
        }
    }
}

// MARK: - Badges

private struct BadgeGroupRow: View {
    let group: BadgeGroup
    let weightUnit: String

    @ScaledMetric(relativeTo: .body) private var tileWidth: CGFloat = 112

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            Label(group.title, systemImage: group.systemImage)
                .font(.headline)
                .accessibilityAddTraits(.isHeader)
            if !group.earned.isEmpty {
                LazyVGrid(columns: [GridItem(.adaptive(minimum: tileWidth), spacing: 12)], spacing: 12) {
                    ForEach(group.earned) { badge in
                        BadgeTile(badge: badge, weightUnit: weightUnit, showsDate: true, fillsWidth: true)
                    }
                }
            }
            if let next = RecordsAndBadgesModel.nextBadge(group), let fraction = group.fraction {
                VStack(alignment: .leading, spacing: 4) {
                    HStack {
                        Image(systemName: "lock.fill")
                            .foregroundStyle(.secondary)
                        Text("Next: \(next.tierText(weightUnit: weightUnit))")
                        Spacer()
                        Text(RecordsAndBadgesModel.progressText(group, weightUnit: weightUnit) ?? "")
                            .monospacedDigit()
                            .foregroundStyle(.secondary)
                    }
                    .font(.subheadline)
                    ProgressView(value: fraction)
                        .tint(Color.Theme.record)
                }
                .accessibilityElement(children: .ignore)
                .accessibilityLabel("Next \(group.title) badge")
                .accessibilityValue("\(next.tierText(weightUnit: weightUnit)), \(RecordsAndBadgesModel.progressText(group, weightUnit: weightUnit) ?? "")")
            } else if group.progress != nil, group.nextTier == nil {
                Label("Every tier earned", systemImage: "checkmark.seal.fill")
                    .font(.subheadline)
                    .foregroundStyle(.secondary)
            }
        }
        .padding(.vertical, 4)
    }
}

/// A movement with no tier yet: its name, how far it is, and a thin bar.
private struct CompactProgressRow: View {
    let group: BadgeGroup
    let weightUnit: String

    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            LabeledContent(group.title, value: RecordsAndBadgesModel.progressText(group, weightUnit: weightUnit) ?? "")
                .font(.subheadline)
            if let fraction = group.fraction {
                ProgressView(value: fraction)
                    .tint(Color.Theme.record)
            }
        }
        .accessibilityElement(children: .ignore)
        .accessibilityLabel("\(group.title) sessions badge")
        .accessibilityValue(RecordsAndBadgesModel.progressText(group, weightUnit: weightUnit) ?? "")
    }
}

// MARK: - Records

private struct RecordRowView: View {
    let row: RecordRow

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            Text(row.name)
                .font(.headline)
                .accessibilityAddTraits(.isHeader)
            ForEach(row.lines, id: \.label) { line in
                ViewThatFits(in: .horizontal) {
                    HStack(alignment: .firstTextBaseline) {
                        lineLabel(line)
                        Spacer()
                        lineValue(line)
                    }
                    VStack(alignment: .leading, spacing: 2) {
                        lineLabel(line)
                        lineValue(line)
                    }
                }
                .accessibilityElement(children: .ignore)
                .accessibilityLabel(spoken(line))
            }
        }
        .padding(.vertical, 4)
    }

    private func lineLabel(_ line: RecordLine) -> some View {
        Text(line.label)
            .font(.subheadline)
            .foregroundStyle(.secondary)
    }

    private func lineValue(_ line: RecordLine) -> some View {
        HStack(spacing: 6) {
            Text(line.value)
                .font(.subheadline.bold().monospacedDigit())
            if let date = line.achievedAt {
                Text(RecordsAndBadgesModel.dateText(date))
                    .font(.caption)
                    .foregroundStyle(.secondary)
            }
        }
    }

    private func spoken(_ line: RecordLine) -> String {
        guard let date = line.achievedAt else { return "\(line.label), \(line.value)" }
        return "\(line.label), \(line.value), set \(date.formatted(date: .long, time: .omitted))"
    }
}
