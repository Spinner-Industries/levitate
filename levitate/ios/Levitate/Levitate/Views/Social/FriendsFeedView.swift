import SwiftUI

/// Progress → Friends (#2556): the 'This Week' board card (#2574), then
/// workouts the people the user follows have shared, and their own, newest
/// first. Pull to refresh; the next page loads when the end of the list
/// comes into view.
struct FriendsFeedView: View {
    @ObservedObject var model: FriendsFeedModel
    @ObservedObject var board: WeeklyBoardModel
    @EnvironmentObject private var userSession: UserSession
    @AppStorage("weightUnit") private var weightUnit = "lb"
    @State private var openPost: ActivityPost?
    /// Someone a post names as trained with, opened from it (#2678).
    @State private var openProfile: UUID?
    @State private var showFindPeople = false

    var body: some View {
        LoadStateView(model.state, failedTitle: "Couldn't Load the Feed", retry: { await model.refresh() }) { posts in
            List {
                WeeklyBoardSection(model: board)
                Section {
                    ForEach(posts) { post in
                        PostCell(post: post, weightUnit: weightUnit,
                                 onFistBump: { Task { await model.toggleFistBump(post) } },
                                 onComments: { openPost = post },
                                 onOpenProfile: { openProfile = $0 })
                            .contentShape(Rectangle())
                            .onTapGesture { openPost = post }
                            .accessibilityAction(named: "Open post") { openPost = post }
                    }
                    if model.hasMore {
                        ProgressView()
                            .frame(maxWidth: .infinity)
                            .listRowSeparator(.hidden)
                            .onAppear { Task { await model.loadMore() } }
                            .accessibilityIdentifier("feedLoadingMore")
                    }
                }
            }
            .listStyle(.plain)
            .accessibilityIdentifier("friendsFeed")
        } empty: {
            List {
                WeeklyBoardSection(model: board)
                Section {
                    emptyFeed
                        .listRowSeparator(.hidden)
                }
            }
            .listStyle(.plain)
        }
        .refreshable {
            await model.refresh()
            await board.refresh()
        }
        .navigationDestination(item: $openPost) { post in
            PostDetailView(post: post, onChange: model.update, onBlocked: model.removePosts(by:))
        }
        .navigationDestination(item: $openProfile) { UserProfileView(userID: $0) }
        .navigationDestination(isPresented: $showFindPeople) { FindPeopleView() }
        .task {
            if model.state.isLoading { await model.refresh() }
        }
        .task(id: userSession.profile?.boardOptIn) { await board.refresh() }
        .errorAlert("Couldn't Update the Fist Bump", error: $model.actionError)
        .errorAlert("Couldn't Join the Board", error: $board.actionError)
        .promptsForSocialHandle()
    }

    /// Built by hand rather than as a ContentUnavailableView: inside a List
    /// row that view cut its title to one line, and a NavigationLink there
    /// renders as a plain chevron row whatever its button style (#2740).
    private var emptyFeed: some View {
        VStack(spacing: 12) {
            Image(systemName: "person.2")
                .font(.largeTitle)
                .foregroundStyle(.secondary)
                .accessibilityHidden(true)
            Text("Follow people to see their workouts")
                .font(.title3.bold())
                .fixedSize(horizontal: false, vertical: true)
            Text("When people you follow share a workout, it shows up here.")
                .font(.subheadline)
                .foregroundStyle(.secondary)
                .fixedSize(horizontal: false, vertical: true)
            Button("Find people") { showFindPeople = true }
                .buttonStyle(.borderedProminent)
                .padding(.top, 4)
                .accessibilityIdentifier("feedFindPeople")
        }
        .multilineTextAlignment(.center)
        .frame(maxWidth: .infinity)
        .padding(.vertical, 32)
    }
}

/// One shared workout: who and when, the session at a glance, the records it
/// set, the muscles it worked, the caption, and the fist bump and comment
/// counts. The comment count is a button: the feed opens the post with it,
/// the post's detail its comments sheet.
struct PostCell: View {
    let post: ActivityPost
    let weightUnit: String
    let onFistBump: () -> Void
    let onComments: () -> Void
    /// Opens someone the post names as trained with; nil shows them unlinked.
    var onOpenProfile: ((UUID) -> Void)? = nil

    @AppStorage(MuscleMapView.Gender.storageKey) private var bodyGender: MuscleMapView.Gender = .male

    private var postKey: String { post.id.uuidString.lowercased() }

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            header
            if !post.partners.isEmpty {
                trainedWith
            }
            summary
            if !post.summary.records.isEmpty {
                recordChips
            }
            muscleMap
            if let caption = post.caption, !caption.isEmpty {
                Text(caption)
                    .accessibilityIdentifier("postCaption-\(postKey)")
            }
            actions
        }
        .padding(.vertical, 6)
    }

    private var header: some View {
        HStack(spacing: 10) {
            ProfileAvatarView(userID: post.author.id, version: post.author.avatarUpdatedAt, size: 40)
            VStack(alignment: .leading, spacing: 1) {
                Text(post.author.name)
                    .font(.subheadline.bold())
                if post.author.displayName != nil, let handle = post.author.handle {
                    Text("@\(handle)")
                        .font(.caption)
                        .foregroundStyle(.secondary)
                }
            }
            Spacer(minLength: 8)
            Text(PostFormat.timeText(post.createdAt))
                .font(.caption)
                .foregroundStyle(.secondary)
        }
        .accessibilityElement(children: .combine)
        .accessibilityIdentifier("postAuthor-\(postKey)")
    }

    /// "with @sam and @bea" (ADR 063, #2678): each handle opens the profile.
    private var trainedWith: some View {
        HStack(spacing: 4) {
            Image(systemName: "person.2.fill")
                .font(.caption)
                .foregroundStyle(.secondary)
                .accessibilityHidden(true)
            Text("with")
                .font(.subheadline)
                .foregroundStyle(.secondary)
            ForEach(Array(post.partners.enumerated()), id: \.element.id) { index, partner in
                let separator = index == post.partners.count - 1 ? "" : (index == post.partners.count - 2 ? " and" : ",")
                Button {
                    onOpenProfile?(partner.id)
                } label: {
                    Text(TrainedWith.handle(partner) + separator)
                        .font(.subheadline.weight(.semibold))
                        .foregroundStyle(onOpenProfile == nil ? Color.primary : Color.Theme.accent)
                }
                .buttonStyle(.borderless)
                .disabled(onOpenProfile == nil)
                .accessibilityLabel(TrainedWith.handle(partner))
                .accessibilityHint("Opens their profile")
                .accessibilityIdentifier("postTrainedWith-\(postKey)-\(partner.id.uuidString.lowercased())")
            }
        }
        .lineLimit(1)
        .minimumScaleFactor(0.8)
        .accessibilityElement(children: .contain)
        .accessibilityLabel(TrainedWith.line(post.partners.map(TrainedWith.handle)) ?? "")
        .accessibilityIdentifier("postTrainedWith-\(postKey)")
    }

    private var summary: some View {
        VStack(alignment: .leading, spacing: 4) {
            Text(post.summary.workoutName)
                .font(.headline)
            HStack(spacing: 16) {
                Label(PostFormat.durationText(post.summary.durationSeconds), systemImage: "clock")
                Label(PostFormat.volumeText(post.summary, weightUnit: weightUnit), systemImage: "scalemass")
            }
            .font(.subheadline.monospacedDigit())
            .foregroundStyle(.secondary)
        }
        .accessibilityElement(children: .combine)
        .accessibilityIdentifier("postSummary-\(postKey)")
    }

    private var recordChips: some View {
        ScrollView(.horizontal, showsIndicators: false) {
            HStack(spacing: 6) {
                ForEach(Array(post.summary.records.enumerated()), id: \.offset) { _, record in
                    let value = PostFormat.recordValue(record, weightUnit: weightUnit)
                    Label("\(record.movementName) · \(value)", systemImage: "trophy.fill")
                        .font(.caption.bold())
                        .padding(.horizontal, 8)
                        .padding(.vertical, 4)
                        .background(Capsule().fill(Color.Theme.record.opacity(0.15)))
                        .accessibilityLabel("\(PostFormat.recordTitle(record.kind)), \(record.movementName), \(value)")
                }
            }
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("postRecords-\(postKey)")
    }

    @ViewBuilder
    private var muscleMap: some View {
        let map = MuscleMapView(primary: post.summary.muscleRegions, secondary: [], gender: bodyGender)
        if !map.isHidden {
            map
                .frame(height: 72)
                .frame(maxWidth: .infinity, alignment: .leading)
                .accessibilityElement()
                .accessibilityLabel("Muscles worked")
                .accessibilityValue(post.summary.muscleGroups.joined(separator: ", "))
                .accessibilityIdentifier("postMuscles-\(postKey)")
        }
    }

    private var actions: some View {
        HStack(spacing: 16) {
            Button(action: onFistBump) {
                HStack(spacing: 4) {
                    Text("👊")
                    Text("\(post.reactionCount)")
                        .monospacedDigit()
                }
                .padding(.horizontal, 10)
                .padding(.vertical, 5)
                .background(Capsule().fill(post.hasFistBumped ? Color.Theme.accent.opacity(0.2) : Color(.systemGray6)))
            }
            .buttonStyle(.borderless)
            .sensoryFeedback(.selection, trigger: post.hasFistBumped)
            .accessibilityLabel(post.hasFistBumped ? "Remove fist bump" : "Fist bump")
            .accessibilityValue("\(post.reactionCount)")
            .accessibilityAddTraits(post.hasFistBumped ? .isSelected : [])
            .accessibilityIdentifier("fistBump-\(postKey)")

            Button(action: onComments) {
                Label("\(post.commentCount)", systemImage: "bubble.right")
                    .font(.subheadline.monospacedDigit())
                    .foregroundStyle(.secondary)
            }
            .buttonStyle(.borderless)
            .accessibilityLabel(post.commentCount == 1 ? "1 comment" : "\(post.commentCount) comments")
            .accessibilityIdentifier("commentCount-\(postKey)")
            Spacer()
        }
    }
}
