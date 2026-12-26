import SwiftUI
import AuthKit

struct MarketplaceProgressionsView: View {
    @State private var progressions: [Progression] = []
    @State private var isLoading = false
    @State private var loadError: String?
    @State private var searchText = ""
    @State private var selectedCategory: String? = nil

    private let categories: [(key: String, label: String)] = [
        ("upper body",  "Upper Body"),
        ("lower body",  "Lower Body"),
        ("full body",   "Full Body"),
        ("cardio",      "Cardio"),
        ("flexibility", "Flexibility"),
        ("other",       "Other"),
    ]

    var filtered: [Progression] {
        guard !searchText.isEmpty else { return progressions }
        return progressions.filter {
            $0.name.localizedCaseInsensitiveContains(searchText)
        }
    }

    var body: some View {
        // Stacked, so the pinned bar outlives a change of what contentArea shows.
        VStack(spacing: 0) {
            contentArea
        }
        .safeAreaInset(edge: .top, spacing: 0) {
            VStack(spacing: 0) {
                categoryFilter
                Divider()
            }
            .background(.bar)
        }
        .searchable(text: $searchText, prompt: "Search progressions")
        .navigationDestination(for: Progression.self) { progression in
            MarketplaceProgressionDetailView(progression: progression)
        }
        .task { await load() }
        .refreshable { await load() }
    }

    // MARK: - Content

    @ViewBuilder
    private var contentArea: some View {
        if isLoading && progressions.isEmpty {
            ProgressView()
                .frame(maxWidth: .infinity, maxHeight: .infinity)
        } else if let msg = loadError {
            ContentUnavailableView(
                "Couldn't Load",
                systemImage: "exclamationmark.triangle",
                description: Text(msg)
            )
        } else if filtered.isEmpty {
            ContentUnavailableView(
                "No Progressions",
                systemImage: AppIcon.progression.systemImage,
                description: Text(searchText.isEmpty
                    ? (selectedCategory == nil
                        ? "No marketplace progressions yet."
                        : "No progressions for this category.")
                    : "No results for \"\(searchText)\".")
            )
        } else {
            List(filtered) { progression in
                NavigationLink(value: progression) {
                    ProgressionMarketRow(progression: progression)
                }
                .cardListRow()
            }
            .listStyle(.plain)
        }
    }

    // MARK: - Category filter bar

    private var categoryFilter: some View {
        ScrollView(.horizontal, showsIndicators: false) {
            HStack(spacing: 8) {
                Button("All") { selectCategory(nil) }
                    .buttonStyle(.bordered)
                    .buttonBorderShape(.capsule)
                    .tint(selectedCategory == nil ? .primary : .secondary)

                ForEach(categories, id: \.key) { cat in
                    Button(cat.label) { selectCategory(cat.key) }
                        .buttonStyle(.bordered)
                        .buttonBorderShape(.capsule)
                        .tint(selectedCategory == cat.key ? .primary : .secondary)
                }
            }
            .padding(.horizontal)
            .padding(.vertical, 8)
        }
    }

    private func selectCategory(_ cat: String?) {
        selectedCategory = cat
        Task { await load() }
    }

    // MARK: - Data

    private func load() async {
        isLoading = true
        loadError = nil
        defer { isLoading = false }
        do {
            progressions = try await APIClient.shared.fetchMarketplaceProgressions(category: selectedCategory)
        } catch {
            loadError = "Failed to load progressions."
        }
    }
}

// MARK: - Row

struct ProgressionMarketRow: View {
    let progression: Progression

    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            HStack(spacing: 8) {
                if let icon = progression.icon {
                    MovementIconView(icon: icon, size: 24)
                }
                Text(progression.name).font(.body)
                Spacer()
                MarketplaceFreeBadge()
            }
            HStack(spacing: 8) {
                Text(progression.categoryLabel)
                    .font(.caption)
                    .padding(.horizontal, 8)
                    .padding(.vertical, 2)
                    .background(Color.Theme.accent.opacity(0.1))
                    .foregroundStyle(Color.Theme.accent)
                    .clipShape(Capsule())
                Text(progression.difficulty)
                    .font(.caption)
                    .foregroundStyle(.secondary)
                Text("·").foregroundStyle(.tertiary)
                Text("\(progression.totalWeeks) weeks · \(progression.workoutsPerWeek)×/week")
                    .font(.caption)
                    .foregroundStyle(.secondary)
            }
        }
        .padding(.vertical, 2)
    }
}
