import SwiftUI

/// The app's spacing, corner radii and type scale. Colours are in
/// `Color.Theme`.
enum Theme {
    enum Spacing {
        static let xSmall: CGFloat = 4
        static let small: CGFloat = 8
        static let medium: CGFloat = 12
        static let large: CGFloat = 16
        static let xLarge: CGFloat = 24
    }

    enum Radius {
        static let small: CGFloat = 8
        static let medium: CGFloat = 12
        static let large: CGFloat = 16
    }

    /// The text style for each role. All are system styles, so they follow
    /// Dynamic Type; never set a point size for these.
    enum TypeScale {
        /// A tab root's title: large, collapsing as the tab scrolls. The
        /// navigation bar draws it. Pushed screens and sheets stay `.inline`.
        static let screenTitle = NavigationBarItem.TitleDisplayMode.large
        /// A section's title.
        static let sectionHeader = Font.headline
        /// A number to act on — last session's sets, a target — in the
        /// primary text colour.
        static let number = Font.body
        /// Text around those: labels, column headers, notes. Usually secondary.
        static let supporting = Font.subheadline
    }
}

/// The app's colours. The only place a colour is named:
/// `ThemeColorLiteralTests` fails on a colour literal anywhere else.
///
/// Every semantic token is a colour set in `Assets.xcassets` with a light and
/// a dark value. The accent is the app icon's cyan-blue glow, darkened in
/// light mode to read on white; it is also the asset catalog's global accent,
/// so system controls follow it.
extension Color {
    enum Theme {
        enum Token: String, CaseIterable {
            case accent = "AccentColor"
            case rest = "ThemeRest"
            case record = "ThemeRecord"
            case success = "ThemeSuccess"
            case todo = "ThemeTodo"
            case warning = "ThemeWarning"
            case danger = "ThemeDanger"
            case coach = "ThemeCoach"
            case surface = "ThemeSurface"
            case onTint = "ThemeOnTint"

            var color: Color { Color(rawValue) }
        }

        /// Tint for primary actions, selection and the app's own highlights.
        static let accent = Token.accent.color
        /// The rest timer and anything about recovering between sets.
        static let rest = Token.rest.color
        /// Personal records, badges and their progress.
        static let record = Token.record.color
        /// Done, approved, completed.
        static let success = Token.success.color
        /// Still to do, whatever the date — the yellow beside `success`'s green.
        static let todo = Token.todo.color
        /// Needs attention but nothing failed: pending, flagged, warm-up.
        static let warning = Token.warning.color
        /// Errors and destructive actions.
        static let danger = Token.danger.color
        /// Work a coach assigned.
        static let coach = Token.coach.color
        /// Card and tile backgrounds.
        static let surface = Token.surface.color
        /// Text and symbols on a filled token background (a selected pill, a
        /// count badge).
        static let onTint = Token.onTint.color

        /// Hues for categories that carry no meaning of their own — goal
        /// types, body regions, subscription tiers — so each stays
        /// distinguishable. Not for state: use the tokens above.
        enum Palette {
            static let blue = Color.blue
            static let indigo = Color.indigo
            static let purple = Color.purple
            static let teal = Color.teal
            static let mint = Color.mint
            static let green = Color.green
            static let yellow = Color.yellow
            static let orange = Color.orange
            static let red = Color.red
            static let brown = Color.brown

            /// Text and symbols in a hue, on a capsule of the same hue at 15%
            /// opacity (a goal category or tier badge). The system hue is
            /// too light to read there in light mode — orange is about
            /// 1.95:1 — so each is darkened in light mode and
            /// lightened in dark mode to clear WCAG's 4.5:1.
            static let orangeText = Color("PaletteOrangeText")
            static let blueText = Color("PaletteBlueText")
            static let purpleText = Color("PalettePurpleText")
        }

        /// Other companies' colours, used only where their branding rules
        /// require them.
        enum Brand {
            /// Google's sign-in button: fill, outline and label, light and
            /// dark, per its branding guidelines.
            static let googleButtonFill = Color("GoogleButtonFill")
            static let googleButtonStroke = Color("GoogleButtonStroke")
            static let googleButtonText = Color("GoogleButtonText")
        }
    }
}
