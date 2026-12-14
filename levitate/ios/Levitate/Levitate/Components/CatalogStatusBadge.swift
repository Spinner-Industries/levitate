import SwiftUI

/// Small pill badge showing a movement's catalog status.
struct CatalogStatusBadge: View {
    let status: String

    private var label: String {
        switch status {
        case "private":  return "Private"
        case "pending":  return "Pending Review"
        case "approved": return "Published"
        case "rejected": return "Rejected"
        default:         return status.capitalized
        }
    }

    private var color: Color {
        switch status {
        case "private":  return .secondary
        case "pending":  return Color.Theme.warning
        case "approved": return Color.Theme.success
        case "rejected": return Color.Theme.danger
        default:         return .secondary
        }
    }

    var body: some View {
        Text(label)
            .font(.caption2.weight(.medium))
            .padding(.horizontal, 7)
            .padding(.vertical, 3)
            .background(color.opacity(0.15))
            .foregroundStyle(color)
            .clipShape(Capsule())
    }
}
