import SwiftUI
import AuthKit

/// One study: the takeaway first, then what was done and what to keep in mind.
struct StudyDetailView: View {
    @State private var study: Study
    @State private var isUnavailable = false
    @State private var safariLink: SafariLink?
    private let source: StudySource

    init(study: Study, source: StudySource = StudySources.current) {
        _study = State(initialValue: study)
        self.source = source
    }

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 20) {
                if isUnavailable {
                    Label("This study is no longer available.", systemImage: "exclamationmark.circle")
                        .font(.subheadline)
                        .foregroundStyle(.secondary)
                }
                header
                glance
                section("What they did and found") {
                    VStack(alignment: .leading, spacing: 10) {
                        ForEach(Array(study.detailParagraphs.enumerated()), id: \.offset) { _, paragraph in
                            Text(paragraph)
                        }
                    }
                }
                if !study.limitations.isEmpty {
                    section("Limitations") {
                        Text(study.limitations)
                    }
                }
                if !study.tags.isEmpty {
                    section("Topics") {
                        Text(study.tags.map(Study.tagLabel).joined(separator: " · "))
                            .foregroundStyle(.secondary)
                    }
                }
                links
                EvidenceGuide()
                ScienceDisclaimer()
            }
            .padding()
        }
        .navigationTitle("Study")
        .bugReportToolbarItem()
        .navigationBarTitleDisplayMode(.inline)
        .sheet(item: $safariLink) { link in
            SafariView(url: link.url)
                .ignoresSafeArea()
        }
        .task { await refresh() }
    }

    private var header: some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack(spacing: 6) {
                StudyTypeBadge(study: study)
                Text(study.source)
                    .font(.caption)
                    .foregroundStyle(.secondary)
            }
            Text(study.takeaway)
                .font(.title3.bold())
                .accessibilityAddTraits(.isHeader)
            Text(study.title)
                .font(.subheadline)
                .foregroundStyle(.secondary)
            if !study.authors.isEmpty {
                Text(study.displayAuthors)
                    .font(.caption)
                    .foregroundStyle(.secondary)
            }
        }
    }

    private var glance: some View {
        VStack(alignment: .leading, spacing: 10) {
            Text("At a glance")
                .font(.headline)
                .accessibilityAddTraits(.isHeader)
            ForEach(study.glance, id: \.self) { fact in
                VStack(alignment: .leading, spacing: 2) {
                    Text(fact.label)
                        .font(.caption)
                        .foregroundStyle(.secondary)
                    Text(fact.value)
                        .font(.subheadline)
                }
                .accessibilityElement(children: .combine)
            }
        }
        .padding()
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Color(.secondarySystemBackground))
        .clipShape(RoundedRectangle(cornerRadius: 12))
    }

    private func section<Content: View>(_ title: String, @ViewBuilder content: () -> Content) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            Text(title)
                .font(.headline)
                .accessibilityAddTraits(.isHeader)
            content()
                .font(.body)
        }
    }

    @ViewBuilder
    private var links: some View {
        VStack(spacing: 10) {
            if let url = study.paperURL {
                Button {
                    safariLink = SafariLink(url: url)
                } label: {
                    Label("Read the paper", systemImage: "doc.text")
                        .frame(maxWidth: .infinity)
                }
                .buttonStyle(.borderedProminent)
            }
            if let url = study.freeVersionURL {
                Button {
                    safariLink = SafariLink(url: url)
                } label: {
                    Label("Read free version", systemImage: "lock.open")
                        .frame(maxWidth: .infinity)
                }
                .buttonStyle(.bordered)
            }
        }
        .controlSize(.large)
    }

    /// Picks up edits made since the list loaded; a study unpublished since
    /// then is a 404.
    private func refresh() async {
        do {
            study = try await source.fetchStudy(id: study.id)
        } catch APIError.httpError(404, _) {
            isUnavailable = true
        } catch {}
    }
}
