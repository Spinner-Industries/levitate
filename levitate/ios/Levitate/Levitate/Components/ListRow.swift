import SwiftUI

/// The app's one list row, for workouts, progressions, exercises, movements
/// and coaches in Train, the Library and the pickers: a leading picture, a
/// title with its badges at the trailing edge, and one line of secondary text.
///
/// The secondary line runs the full width under the badges, so it is cut off
/// as late as possible. At accessibility sizes the picture and badges take
/// lines of their own and nothing is cut off.
struct ListRow<Picture: View, Badges: View>: View {
    let title: String
    let secondary: String?
    let picture: Picture
    let badges: Badges

    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    init(_ title: String, secondary: String? = nil, @ViewBuilder picture: () -> Picture, @ViewBuilder badges: () -> Badges) {
        self.title = title
        self.secondary = secondary
        self.picture = picture()
        self.badges = badges()
    }

    var body: some View {
        let stacks = ListRowLayout.stacks(at: dynamicTypeSize)
        let layout = stacks
            ? AnyLayout(VStackLayout(alignment: .leading, spacing: Theme.Spacing.small))
            : AnyLayout(HStackLayout(spacing: Theme.Spacing.medium))
        layout {
            // The title says what the row is; a symbol's own name read first buries it.
            picture
                .frame(width: AvatarSize.listRow.points, height: AvatarSize.listRow.points)
                .dynamicTypeSize(.large)
                .accessibilityHidden(true)
            VStack(alignment: .leading, spacing: 2) {
                if stacks {
                    titleText
                    VStack(alignment: .leading, spacing: Theme.Spacing.xSmall) { badges }
                } else {
                    HStack(alignment: .firstTextBaseline, spacing: Theme.Spacing.small) {
                        titleText
                        HStack(spacing: Theme.Spacing.xSmall) { badges }
                            .fixedSize()
                    }
                }
                if let secondary, !secondary.isEmpty {
                    Text(secondary)
                        .font(.caption)
                        .foregroundStyle(.secondary)
                        .lineLimit(stacks ? nil : 1)
                }
            }
        }
        .padding(.vertical, 2)
    }

    private var titleText: some View {
        Text(title)
            .font(.body)
            .foregroundStyle(.primary)
            .multilineTextAlignment(.leading)
            .fixedSize(horizontal: false, vertical: true)
            .frame(maxWidth: .infinity, alignment: .leading)
    }
}

extension ListRow where Badges == EmptyView {
    init(_ title: String, secondary: String? = nil, @ViewBuilder picture: () -> Picture) {
        self.init(title, secondary: secondary, picture: picture) { EmptyView() }
    }
}

enum ListRowLayout {
    static func stacks(at size: DynamicTypeSize) -> Bool {
        size.isAccessibilitySize
    }

    /// The secondary line from its parts, leaving out the ones there are none of.
    static func secondary(_ parts: [String?]) -> String {
        parts.compactMap { $0 }.filter { !$0.isEmpty }.joined(separator: " · ")
    }
}

/// A row's leading picture when the item has none of its own: its concept's symbol.
struct ListRowPlaceholder: View {
    let icon: AppIcon

    var body: some View {
        Image(systemName: icon.systemImage)
            .font(.title3)
            .foregroundStyle(.secondary)
            .dynamicTypeSize(.large)
            .frame(width: AvatarSize.listRow.points, height: AvatarSize.listRow.points)
            .accessibilityHidden(true)
    }
}
