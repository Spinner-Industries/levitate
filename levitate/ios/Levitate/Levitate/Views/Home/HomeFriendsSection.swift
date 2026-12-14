import SwiftUI

/// Home's Friends card (#2556): the three newest posts in the feed. Tapping it
/// opens Progress → Friends. Hidden when there is nothing to show, as the
/// card is optional.
struct HomeFriendsSection: View {
    static let limit = 3

    let posts: [ActivityPost]
    @Environment(AppNavigation.self) private var navigation: AppNavigation?

    var body: some View {
        if !posts.isEmpty {
            Button {
                navigation?.showFriendsFeed()
            } label: {
                VStack(alignment: .leading, spacing: 10) {
                    HStack {
                        Label("Friends", systemImage: "person.2")
                            .font(.headline)
                        Spacer()
                        Image(systemName: "chevron.right")
                            .font(.caption)
                            .foregroundStyle(.tertiary)
                            .accessibilityHidden(true)
                    }
                    ForEach(posts) { post in
                        HStack(spacing: 10) {
                            ProfileAvatarView(userID: post.author.id, version: post.author.avatarUpdatedAt, size: 32)
                            VStack(alignment: .leading, spacing: 1) {
                                Text(post.author.name)
                                    .font(.subheadline.bold())
                                Text(post.summary.workoutName)
                                    .font(.subheadline)
                                    .foregroundStyle(.secondary)
                            }
                            .lineLimit(1)
                            Spacer(minLength: 8)
                            Text(PostFormat.timeText(post.createdAt))
                                .font(.caption)
                                .foregroundStyle(.secondary)
                        }
                    }
                }
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .accessibilityElement(children: .combine)
            .accessibilityHint("Opens the Friends feed.")
            .accessibilityIdentifier("homeFriendsCard")
        }
    }

    /// The posts to show, or none on any failure: the card is optional.
    static func load(from source: FeedSource = FeedSources.current) async -> [ActivityPost] {
        guard let page = try? await source.feed(cursor: nil, limit: limit) else { return [] }
        return Array(page.posts.prefix(limit))
    }
}
