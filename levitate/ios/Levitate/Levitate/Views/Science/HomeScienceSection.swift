import SwiftUI

/// Home's Science section: the newest few published studies and a way into
/// the library. Shows nothing until there is something to show.
struct HomeScienceSection: View {
    static let limit = 3

    let studies: [Study]

    var body: some View {
        if !studies.isEmpty {
            VStack(alignment: .leading, spacing: 10) {
                Label("Science", systemImage: AppIcon.science.systemImage)
                    .font(.headline)
                ForEach(studies) { study in
                    NavigationLink {
                        StudyDetailView(study: study)
                    } label: {
                        HStack(alignment: .top, spacing: 10) {
                            StudyRow(study: study, showsPopulation: false)
                                .frame(maxWidth: .infinity, alignment: .leading)
                            Image(systemName: "chevron.right")
                                .font(.caption)
                                .foregroundStyle(.tertiary)
                                .accessibilityHidden(true)
                        }
                        .contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)
                    Divider()
                }
                NavigationLink {
                    ScienceLibraryView()
                } label: {
                    HStack {
                        Text("See all")
                        Spacer()
                        Image(systemName: "chevron.right")
                            .font(.caption)
                            .foregroundStyle(.tertiary)
                            .accessibilityHidden(true)
                    }
                    .contentShape(Rectangle())
                }
                .accessibilityIdentifier("science-see-all")
            }
        }
    }

    /// The studies to show, or none on any failure: the section is optional.
    static func load(from source: StudySource = StudySources.current) async -> [Study] {
        guard let page = try? await source.listStudies(query: "", tag: "", cursor: nil, limit: limit) else { return [] }
        return Array(page.studies.prefix(limit))
    }
}
