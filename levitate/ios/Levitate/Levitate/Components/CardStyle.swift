import SwiftUI

/// The app's one card treatment: Home's prompt cards,
/// Workout Mode's exercise cards, the Library's rows and badge tiles all draw
/// their background through `cardStyle(_:)`, so they match side by side in
/// light and dark.
///
/// The hairline keeps a surface card visible where it sits on a background of
/// the same colour (Home in light mode, a grouped list row).
enum CardStyle: Equatable {
    /// The surface with a hairline.
    case standard
    /// The surface with a stroke in the tint: the active rest pane, a superset.
    case emphasised(Color = Color.Theme.accent)
    /// A wash of the tint: a callout inside a card.
    case tinted(Color)

    static let defaultRadius = Theme.Radius.medium

    var fill: Color {
        switch self {
        case .standard, .emphasised: Color.Theme.surface
        case .tinted(let tint): tint.opacity(0.1)
        }
    }

    var stroke: Color {
        switch self {
        case .standard: Color(.separator)
        case .emphasised(let tint): tint.opacity(0.5)
        case .tinted: .clear
        }
    }

    var strokeWidth: CGFloat {
        switch self {
        case .standard: 0.5
        case .emphasised: 1
        case .tinted: 0
        }
    }
}

private struct CardModifier: ViewModifier {
    let style: CardStyle
    let radius: CGFloat

    func body(content: Content) -> some View {
        let shape = RoundedRectangle(cornerRadius: radius)
        content
            .background(style.fill, in: shape)
            .overlay(shape.strokeBorder(style.stroke, lineWidth: style.strokeWidth))
            .clipShape(shape)
    }
}

extension View {
    /// Draws the view as a card. The caller pads its content first.
    func cardStyle(_ style: CardStyle = .standard, radius: CGFloat = CardStyle.defaultRadius) -> some View {
        modifier(CardModifier(style: style, radius: radius))
    }

    /// Draws a `List` row as a card, inset from its neighbours, with the row
    /// separator hidden. The card is the row's background, so a navigation
    /// row's chevron sits inside it.
    func cardListRow(_ style: CardStyle = .standard) -> some View {
        listRowBackground(
            Color.clear
                .cardStyle(style)
                .padding(.horizontal, Theme.Spacing.large)
                .padding(.vertical, Theme.Spacing.xSmall)
        )
        .listRowSeparator(.hidden)
        .listRowInsets(EdgeInsets(top: Theme.Spacing.medium, leading: Theme.Spacing.large * 2,
                                  bottom: Theme.Spacing.medium, trailing: Theme.Spacing.large * 2))
    }
}

/// A section's title with its symbol (Home's Today and This Week are the
/// reference), for Home, Progress and Train. Inside a `List` section header
/// it drops the system's small caps for the same look.
struct SectionHeader: View {
    let title: String
    let systemImage: String

    init(_ title: String, systemImage: String) {
        self.title = title
        self.systemImage = systemImage
    }

    var body: some View {
        Label(title, systemImage: systemImage)
            .font(Theme.TypeScale.sectionHeader)
            .foregroundStyle(.primary)
            .textCase(nil)
            .accessibilityAddTraits(.isHeader)
    }
}
