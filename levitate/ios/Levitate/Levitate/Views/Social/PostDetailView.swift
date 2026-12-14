import SwiftUI

/// A post opened from the feed (#2557): the full card, then its comments.
/// The comment count (or Add a Comment) opens the comments sheet. The menu
/// reports the post or blocks its author; a comment's own menu deletes it (the
/// commenter's, or any on the user's own post), reports it, or blocks its
/// author.
struct PostDetailView: View {
    @EnvironmentObject var userSession: UserSession
    @Environment(\.dismiss) private var dismiss
    @StateObject private var model: PostDetailModel
    @AppStorage("weightUnit") private var weightUnit = "lb"
    @State private var showComments = false
    @State private var reportTarget: PostReportTarget?
    @State private var blockTarget: PostAuthor?
    @State private var openProfile: UUID?
    private let onBlocked: (UUID) -> Void

    init(post: ActivityPost, onChange: @escaping (ActivityPost) -> Void = { _ in },
         onBlocked: @escaping (UUID) -> Void = { _ in }) {
        _model = StateObject(wrappedValue: PostDetailModel(post: post, onChange: onChange))
        self.onBlocked = onBlocked
    }

    private var myID: UUID? { userSession.profile?.id }
    private var isOwnPost: Bool { model.post.author.id == myID }

    var body: some View {
        Group {
            if model.isUnavailable {
                ContentUnavailableView("Post Unavailable", systemImage: "rectangle.slash",
                                       description: Text("This post isn't available."))
            } else {
                List {
                    Section {
                        PostCell(post: model.post, weightUnit: weightUnit,
                                 onFistBump: { Task { await model.toggleFistBump() } },
                                 onComments: { showComments = true },
                                 onOpenProfile: { openProfile = $0 })
                    }
                    Section {
                        CommentRows(model: model, myID: myID, reportTarget: $reportTarget, blockTarget: $blockTarget)
                        Button {
                            showComments = true
                        } label: {
                            Label("Add a Comment", systemImage: "square.and.pencil")
                        }
                        .accessibilityIdentifier("addCommentButton")
                    } header: {
                        Text("Comments")
                    }
                }
            }
        }
        .navigationTitle("Post")
        .navigationDestination(item: $openProfile) { UserProfileView(userID: $0) }
        .bugReportToolbarItem()
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            if !isOwnPost && !model.isUnavailable {
                ToolbarItem(placement: .topBarTrailing) {
                    Menu {
                        Button {
                            reportTarget = .post(model.post)
                        } label: {
                            Label("Report Post", systemImage: "exclamationmark.bubble")
                        }
                        Button(role: .destructive) {
                            blockTarget = model.post.author
                        } label: {
                            Label("Block \(model.post.author.name)", systemImage: "hand.raised")
                        }
                    } label: {
                        Label("More", systemImage: "ellipsis.circle")
                    }
                    .accessibilityIdentifier("postActionsMenu")
                }
            }
        }
        .sheet(isPresented: $showComments) {
            CommentsSheet(model: model, myID: myID, onBlocked: blocked)
        }
        .modifier(PostModeration(model: model, reportTarget: $reportTarget, blockTarget: $blockTarget, onBlocked: blocked))
        .task { await model.load() }
        .refreshable { await model.load() }
    }

    /// The feed drops the blocked user's posts; blocking the author closes the post.
    private func blocked(_ userID: UUID) {
        onBlocked(userID)
        if userID == model.post.author.id {
            showComments = false
            dismiss()
        }
    }
}

/// The comments sheet: the list, and a composer that sends, keeps a
/// turned-down comment with the API's reason, and counts down near the limit.
struct CommentsSheet: View {
    @ObservedObject var model: PostDetailModel
    let myID: UUID?
    let onBlocked: (UUID) -> Void

    @Environment(\.dismiss) private var dismiss
    @State private var reportTarget: PostReportTarget?
    @State private var blockTarget: PostAuthor?
    @State private var detent: PresentationDetent = .medium
    @FocusState private var composing: Bool

    var body: some View {
        NavigationStack {
            // A sent comment lands at the bottom, which at the medium detent
            // with the keyboard up is off screen; scroll to it so it's seen.
            ScrollViewReader { proxy in
                List {
                    CommentRows(model: model, myID: myID, reportTarget: $reportTarget, blockTarget: $blockTarget)
                }
                .listStyle(.plain)
                .onChange(of: model.comments.value?.last?.id) { _, newest in
                    guard let newest else { return }
                    // On the next turn: in this one the list may not hold
                    // the new row yet, and scrolling to an unknown id does nothing.
                    DispatchQueue.main.async {
                        withAnimation { proxy.scrollTo(newest, anchor: .bottom) }
                    }
                }
            }
            .safeAreaInset(edge: .bottom, spacing: 0) { composer }
            .navigationTitle("Comments")
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .confirmationAction) {
                    Button("Done") { dismiss() }
                }
            }
            .modifier(PostModeration(model: model, reportTarget: $reportTarget, blockTarget: $blockTarget, onBlocked: onBlocked))
        }
        .presentationDetents([.medium, .large], selection: $detent)
        // With the keyboard up the medium detent leaves no room for the list.
        .onChange(of: composing) { _, focused in
            if focused { detent = .large }
        }
    }

    private var composer: some View {
        VStack(alignment: .leading, spacing: 6) {
            if let sendError = model.sendError {
                Text(sendError)
                    .font(.footnote)
                    .foregroundStyle(Color.Theme.danger)
                    .accessibilityIdentifier("commentError")
            }
            HStack(alignment: .bottom, spacing: 8) {
                TextField("Add a comment", text: $model.draft, axis: .vertical)
                    .lineLimit(1...4)
                    .textFieldStyle(.roundedBorder)
                    .focused($composing)
                    .accessibilityIdentifier("commentField")
                if let left = model.charactersLeft {
                    Text("\(left)")
                        .font(.caption.monospacedDigit())
                        .foregroundStyle(left < 0 ? Color.Theme.danger : Color.secondary)
                        .accessibilityLabel("\(left) characters left")
                }
                Button {
                    Task { await model.send() }
                } label: {
                    Image(systemName: "arrow.up.circle.fill")
                        .font(.title2)
                }
                .disabled(!model.canSend)
                .accessibilityLabel("Send")
                .accessibilityIdentifier("sendComment")
            }
        }
        .padding()
        .background(.bar)
    }
}

/// What a report from a post is about: the post itself (#3404), or one comment.
enum PostReportTarget: Identifiable {
    case post(ActivityPost)
    case comment(PostComment)

    var id: String {
        switch self {
        case .post(let post): return "post-\(post.id)"
        case .comment(let comment): return "comment-\(comment.id)"
        }
    }

    /// Fills "Why are you reporting …?".
    var subject: String {
        switch self {
        case .post(let post): return "\(post.author.name)'s post"
        case .comment(let comment): return "\(comment.author.name)'s comment"
        }
    }
}

/// A post's comments as list rows, each with its actions: Delete when the
/// user may delete it, and Report and Block on other people's comments.
private struct CommentRows: View {
    @ObservedObject var model: PostDetailModel
    let myID: UUID?
    @Binding var reportTarget: PostReportTarget?
    @Binding var blockTarget: PostAuthor?

    var body: some View {
        switch model.comments {
        case .loading:
            ProgressView()
                .frame(maxWidth: .infinity)
        case .empty:
            Text("No comments yet.")
                .foregroundStyle(.secondary)
                .accessibilityIdentifier("noComments")
        case .failed(let error):
            VStack(alignment: .leading, spacing: 6) {
                Text(LoadFailure.message(for: error))
                    .foregroundStyle(.secondary)
                Button("Retry") { Task { await model.load() } }
                    .buttonStyle(.borderless)
                    .accessibilityIdentifier("commentsRetry")
            }
        case .loaded(let comments):
            ForEach(comments) { comment in
                row(comment)
            }
        }
    }

    private func row(_ comment: PostComment) -> some View {
        let isMine = comment.author.id == myID
        return HStack(alignment: .top, spacing: 10) {
            ProfileAvatarView(userID: comment.author.id, version: comment.author.avatarUpdatedAt, size: 28)
            VStack(alignment: .leading, spacing: 2) {
                HStack(spacing: 6) {
                    Text(comment.author.name)
                        .font(.subheadline.bold())
                    Text(PostFormat.timeText(comment.createdAt))
                        .font(.caption)
                        .foregroundStyle(.secondary)
                }
                Text(comment.body)
            }
        }
        .accessibilityElement(children: .combine)
        .accessibilityIdentifier("comment-\(comment.id.uuidString.lowercased())")
        .swipeActions {
            if comment.canDelete {
                Button(role: .destructive) {
                    Task { await model.delete(comment) }
                } label: {
                    Label("Delete", systemImage: "trash")
                }
            }
        }
        .contextMenu {
            if comment.canDelete {
                Button(role: .destructive) {
                    Task { await model.delete(comment) }
                } label: {
                    Label("Delete", systemImage: "trash")
                }
            }
            if !isMine {
                Button {
                    reportTarget = .comment(comment)
                } label: {
                    Label("Report Comment", systemImage: "exclamationmark.bubble")
                }
                Button(role: .destructive) {
                    blockTarget = comment.author
                } label: {
                    Label("Block \(comment.author.name)", systemImage: "hand.raised")
                }
            }
        }
        .accessibilityActions {
            if comment.canDelete {
                Button("Delete") { Task { await model.delete(comment) } }
            }
            if !isMine {
                Button("Report Comment") { reportTarget = .comment(comment) }
                Button("Block \(comment.author.name)") { blockTarget = comment.author }
            }
        }
    }
}

/// The report sheet, the block confirmation and the failure alert, shared by
/// the post and its comments sheet.
private struct PostModeration: ViewModifier {
    @ObservedObject var model: PostDetailModel
    @Binding var reportTarget: PostReportTarget?
    @Binding var blockTarget: PostAuthor?
    let onBlocked: (UUID) -> Void

    func body(content: Content) -> some View {
        content
            .sheet(item: $reportTarget) { target in
                ReportUserSheet(userName: target.subject) { reason in
                    switch target {
                    case .post: try await model.reportPost(reason: reason)
                    case .comment(let comment): try await model.reportComment(comment, reason: reason)
                    }
                }
            }
            .confirmationDialog(
                "Block \(blockTarget?.name ?? "")?",
                isPresented: Binding(get: { blockTarget != nil }, set: { if !$0 { blockTarget = nil } }),
                titleVisibility: .visible,
                presenting: blockTarget
            ) { author in
                Button("Block", role: .destructive) {
                    Task {
                        if await model.block(author.id) { onBlocked(author.id) }
                    }
                }
            } message: { _ in
                Text("You won't see each other's posts or comments, and any follows between you are removed.")
            }
            .errorAlert("Couldn't Update", error: $model.actionError)
    }
}
