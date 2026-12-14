import SwiftUI

/// A session opened from its share-card link (#2568), in a sheet over the
/// tabs: the post as the feed shows it when the user may see it, else the
/// summary the web page shows, else Post Unavailable.
struct LinkedPostView: View {
    @Environment(\.dismiss) private var dismiss
    @StateObject private var model: LinkedPostModel
    @AppStorage("weightUnit") private var weightUnit = "lb"

    /// Posts are open to every signed-in user (ADR 064).
    init(postID: UUID) {
        _model = StateObject(wrappedValue: LinkedPostModel(postID: postID, canOpenPosts: true))
    }

    var body: some View {
        NavigationStack {
            Group {
                if case .post(let post) = model.state {
                    PostDetailView(post: post)
                } else {
                    placeholder
                        .navigationTitle("Post")
                        .bugReportToolbarItem()
                        .navigationBarTitleDisplayMode(.inline)
                }
            }
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Close") { dismiss() }
                }
            }
        }
        .task { await model.load() }
    }

    @ViewBuilder private var placeholder: some View {
        switch model.state {
        case .loading, .post:
            ProgressView()
        case .summary(let summary):
            summaryList(summary)
        case .unavailable:
            ContentUnavailableView("Post Unavailable", systemImage: "rectangle.slash",
                                   description: Text("This post isn't available."))
        case .failed:
            ContentUnavailableView {
                Label("Couldn't Load the Post", systemImage: "wifi.exclamationmark")
            } actions: {
                Button("Try Again") { Task { await model.load() } }
                    .buttonStyle(.borderedProminent)
            }
        }
    }

    private func summaryList(_ summary: PublicPostSummary) -> some View {
        List {
            Section {
                LabeledContent("Workout", value: summary.workoutName)
                if let date = summary.dateText {
                    LabeledContent("Date", value: date)
                }
                if let duration = summary.durationText {
                    LabeledContent("Duration", value: duration)
                }
                if let volume = summary.volumeText(unit: weightUnit) {
                    LabeledContent("Volume", value: volume)
                }
            } header: {
                Text("\(summary.name) trained with Levitate")
                    .accessibilityIdentifier("publicPostHeader")
            }
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("publicPostSummary")
    }
}
