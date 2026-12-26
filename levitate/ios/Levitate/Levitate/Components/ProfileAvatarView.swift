import SwiftUI
import UIKit

/// The app's avatar sizes, one per use. List rows' pictures share the row size.
enum AvatarSize: CaseIterable {
    case listRow, header

    var points: CGFloat {
        switch self {
        case .listRow: 40
        case .header:  72
        }
    }
}

/// A user's avatar in a circle, or a person placeholder when there is none.
/// `version` is the profile's `avatar_updated_at`: a new value reloads the image.
struct ProfileAvatarView: View {
    let userID: UUID
    let version: String?
    var size: AvatarSize = .listRow
    /// A photo picked but not yet saved, shown in place of the stored one.
    var pending: Data? = nil

    @State private var loaded: UIImage?

    private var image: UIImage? {
        if let pending { return UIImage(data: pending) }
        return version == nil ? nil : loaded
    }

    var body: some View {
        Group {
            if let image {
                Image(uiImage: image)
                    .resizable()
                    .scaledToFill()
                    .accessibilityLabel("Profile photo")
                    .accessibilityIdentifier("profileAvatar")
            } else {
                Image(systemName: "person.crop.circle.fill")
                    .resizable()
                    .foregroundStyle(.secondary)
                    .accessibilityLabel("No profile photo")
                    .accessibilityIdentifier("profileAvatarPlaceholder")
            }
        }
        .frame(width: size.points, height: size.points)
        .clipShape(Circle())
        .task(id: version) {
            guard version != nil,
                  let data = try? await PublicProfileSources.current.avatar(userID: userID) else {
                loaded = nil
                return
            }
            loaded = UIImage(data: data)
        }
    }
}
