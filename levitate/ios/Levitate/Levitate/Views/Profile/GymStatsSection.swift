import SwiftUI

/// A gym's totals on its screen, loaded on their own so that a failure leaves
/// the notes and inventory working. `.empty` is stats with every figure
/// insufficient. Totals only: nothing here may name a person.
struct GymStatsSection: View {
    let stats: LoadState<GymStats>
    let retry: () async -> Void
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    static let footer = "Totals from the last 8 full weeks, never the current one. No names, and a figure only shows when at least 5 members are behind it. To leave your activity out, turn off Include My Activity in Gym Stats in Public Profile."

    var body: some View {
        Section {
            switch stats {
            case .loading:
                ProgressView("Loading gym stats")
                    .accessibilityIdentifier("gymStatsLoading")
            case .empty:
                Text(GymStatsRow.insufficient)
                    .foregroundStyle(.secondary)
                    .accessibilityIdentifier("gymStatsInsufficient")
            case .loaded(let stats):
                ForEach(GymStatsRow.rows(for: stats)) { GymStatsRowView(row: $0) }
            case .failed:
                failure
            }
        } header: {
            Text("Gym Stats")
        } footer: {
            Text(Self.footer)
        }
    }

    private var failure: some View {
        let layout = dynamicTypeSize.isAccessibilitySize
            ? AnyLayout(VStackLayout(alignment: .leading, spacing: 8))
            : AnyLayout(HStackLayout())
        return layout {
            Text("Couldn't load gym stats")
                .frame(maxWidth: .infinity, alignment: .leading)
            Button("Retry") { Task { await retry() } }
                .buttonStyle(.borderless)
                .accessibilityIdentifier("gymStatsRetry")
        }
    }
}

struct GymStatsRowView: View {
    let row: GymStatsRow
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    private var stacks: Bool {
        if case .list = row.value { return true }
        return dynamicTypeSize.isAccessibilitySize
    }

    var body: some View {
        let layout = stacks
            ? AnyLayout(VStackLayout(alignment: .leading, spacing: 4))
            : AnyLayout(HStackLayout(alignment: .firstTextBaseline, spacing: 12))
        layout {
            Text(row.title)
                .fontWeight(.semibold)
                .fixedSize(horizontal: false, vertical: true)
            if !stacks { Spacer(minLength: 0) }
            VStack(alignment: .leading, spacing: 4) {
                ForEach(Array(row.lines.enumerated()), id: \.offset) { line in
                    Text(line.element)
                        .fixedSize(horizontal: false, vertical: true)
                }
            }
            .foregroundStyle(row.value == .insufficient ? .secondary : .primary)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(row.accessibilityLabel)
        .accessibilityIdentifier("gymStats-\(row.id)")
    }
}
