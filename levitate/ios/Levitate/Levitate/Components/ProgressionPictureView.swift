import SwiftUI

/// A progression's leading picture in a list row: its icon, else a placeholder.
struct ProgressionPictureView: View {
    let progression: Progression

    var body: some View {
        if let icon = progression.icon {
            MovementIconView(icon: icon, size: AvatarSize.listRow.points)
        } else {
            ListRowPlaceholder(icon: .progression)
        }
    }
}
