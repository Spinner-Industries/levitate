import SwiftUI
import AuthKit

struct MarketplaceProgressionsView: View {
    @State private var progressions: [Progression] = []
    @State private var isLoading = false
    @State private var loadError: String?
    @State private var searchText = ""
    @State private var selectedCategory: String? = nil

    private let fetchProgressions: (_ category: String?) async throws -> [Progression]

    init(fetchProgressions: @escaping (_ category: String?) async throws -> [Progression] = {
        try await APIClient.shared.fetchMarketplaceProgressions(category: $0)
    }) {
        self.fetchProgressions = fetchProgressions
    }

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
                InlineSearchBar(text: $searchText, prompt: "Search progressions")
                    .padding(.horizontal, 8)
                categoryFilter
                Divider()
            }
            .pinnedBarBackground()
        }
        .navigationDestination(for: Progression.self) { progression in
            MarketplaceProgressionDetailView(progression: progression)
        }
        .task { await load() }
        .refreshable { await load() }
    }

    // MARK: - Content

    private var contentArea: some View {
        // Always a list, with the other states over it: the large title goes
        // with the scroll view when a change of state or sub-tab removes it.
        List(loadError == nil ? filtered : []) { progression in
            NavigationLink(value: progression) {
                ProgressionMarketRow(progression: progression)
            }
            .cardListRow()
        }
        .listStyle(.plain)
        .overlay {
            if isLoading && progressions.isEmpty {
                ProgressView()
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
            }
        }
    }

    // MARK: - Category filter bar

    private var categoryFilter: some View {
        ScrollView(.horizontal, showsIndicators: false) {
            HStack(spacing: 8) {
                FilterChip(title: "All", isSelected: selectedCategory == nil) { selectCategory(nil) }
                ForEach(categories, id: \.key) { cat in
                    FilterChip(title: cat.label, isSelected: selectedCategory == cat.key) { selectCategory(cat.key) }
                }
            }
            .padding(.horizontal)
        }
        .padding(.vertical, 8)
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
            progressions = try await fetchProgressions(selectedCategory)
        } catch {
            loadError = "Failed to load progressions."
        }
    }
}

// MARK: - Row

struct ProgressionMarketRow: View {
    let progression: Progression

    var body: some View {
        ListRow(progression.name, secondary: progression.listDetail(
            pace: "\(progression.totalWeeks) weeks · \(progression.workoutsPerWeek)×/week")) {
            ProgressionPictureView(progression: progression)
        } badges: {
            MarketplaceFreeBadge()
        }
    }
}
