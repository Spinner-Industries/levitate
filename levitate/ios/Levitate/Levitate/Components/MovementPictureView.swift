import SwiftUI
import AuthKit

/// A movement's leading picture in a list row: its photo, else its icon or figure.
struct MovementPictureView: View {
    let movement: Movement

    private var photoURL: URL? {
        guard movement.hasPhoto else { return nil }
        return URL(string: AuthKit.config.apiBaseURL + "/movements/\(movement.id)/photo")
    }

    var body: some View {
        if let url = photoURL {
            AsyncImage(url: url) { phase in
                switch phase {
                case .success(let image): image.resizable().scaledToFill()
                default: icon
                }
            }
            .frame(width: AvatarSize.listRow.points, height: AvatarSize.listRow.points)
            .clipShape(RoundedRectangle(cornerRadius: Theme.Radius.small))
        } else {
            icon
        }
    }

    private var icon: some View {
        MovementIconView(icon: movement.icon, pose: movement.pose)
    }
}
