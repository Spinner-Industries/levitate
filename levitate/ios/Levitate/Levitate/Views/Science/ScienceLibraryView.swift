import SwiftUI

/// Every published study: searchable, filterable by topic, newest first.
struct ScienceLibraryView: View {
    @StateObject private var model = ScienceLibraryModel()
    @State private var searchText = ""

    var body: some View {
        List {
            Section {
                ScienceDisclaimer()
                if !model.tags.isEmpty {
                    tagFilter
                        .listRowInsets(EdgeInsets())
                }
                EvidenceGuide()
            }
            content
        }
        .listStyle(.insetGrouped)
        .navigationTitle("Science")
        .bugReportToolbarItem()
        .navigationBarTitleDisplayMode(.inline)
        .searchable(text: $searchText, prompt: "Search studies")
        .task { await model.loadTags() }
        // The server ranks matches, so search there; wait for typing to pause.
        .task(id: searchText) {
            if !searchText.isEmpty {
                try? await Task.sleep(for: .milliseconds(300))
                if Task.isCancelled { return }
            }
            await model.reload(query: searchText)
        }
        .onChange(of: model.tag) {
            Task { await model.reload(query: searchText) }
        }
        .refreshable { await model.reload(query: searchText) }
    }

    @ViewBuilder
    private var content: some View {
        switch model.phase {
        case .loading:
            ProgressView()
                .frame(maxWidth: .infinity)
                .listRowBackground(Color.clear)
        case .empty:
            ContentUnavailableView(
                "No Studies Yet",
                systemImage: AppIcon.science.systemImage,
                description: Text("Reviewed research summaries will appear here.")
            )
            .listRowBackground(Color.clear)
        case .noMatches:
            ContentUnavailableView.search(text: searchText)
                .listRowBackground(Color.clear)
        case .failed(let message):
            ContentUnavailableView {
                Label("Couldn't Load", systemImage: "exclamationmark.triangle")
            } description: {
                Text(message)
            } actions: {
                Button("Try Again") { Task { await model.reload(query: searchText) } }
                    .buttonStyle(.bordered)
            }
            .listRowBackground(Color.clear)
        case .loaded:
            Section {
                ForEach(model.studies) { study in
                    NavigationLink {
                        StudyDetailView(study: study)
                    } label: {
                        StudyRow(study: study)
                    }
                    .onAppear {
                        if study.id == model.studies.last?.id { Task { await model.loadMore() } }
                    }
                }
                if model.isLoadingMore {
                    ProgressView()
                        .frame(maxWidth: .infinity)
                }
            }
        }
    }

    private var tagFilter: some View {
        ScrollView(.horizontal, showsIndicators: false) {
            HStack(spacing: 8) {
                FilterChip(title: "All topics", isSelected: model.tag.isEmpty) { model.tag = "" }
                ForEach(model.tags, id: \.self) { tag in
                    FilterChip(title: Study.tagLabel(tag), isSelected: model.tag == tag) { model.tag = tag }
                }
            }
            .padding(.horizontal)
            .padding(.vertical, 8)
        }
        .accessibilityElement(children: .contain)
        .accessibilityLabel("Filter by topic")
    }
}
