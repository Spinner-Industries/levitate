import SwiftUI
import AuthKit

struct MarketplaceCoachesView: View {
    @State private var coaches: [CoachProfile] = []
    @State private var isLoading = false
    @State private var loadError: String?

    var body: some View {
        // Always a list, with the other states over it: the large title goes
        // with the scroll view when a change of state or sub-tab removes it.
        List(loadError == nil ? coaches : []) { coach in
            NavigationLink(value: coach) {
                CoachMarketplaceRow(coach: coach)
            }
            .cardListRow()
        }
        .listStyle(.plain)
        .overlay {
            if isLoading && coaches.isEmpty {
                ProgressView()
            } else if let loadError {
                ContentUnavailableView(
                    "Couldn't Load",
                    systemImage: "exclamationmark.triangle",
                    description: Text(loadError)
                )
            } else if coaches.isEmpty {
                ContentUnavailableView(
                    "No Coaches",
                    systemImage: "person.2",
                    description: Text("No coaches are available yet.")
                )
            }
        }
        .navigationDestination(for: CoachProfile.self) { coach in
            MarketplaceCoachDetailView(coach: coach)
        }
        .task { await load() }
        .refreshable { await load() }
    }

    private func load() async {
        isLoading = true
        loadError = nil
        defer { isLoading = false }
        do {
            coaches = try await APIClient.shared.fetchMarketplaceCoaches()
        } catch {
            loadError = "Failed to load coaches."
        }
    }
}

private struct CoachMarketplaceRow: View {
    let coach: CoachProfile

    var body: some View {
        ListRow(coach.name, secondary: coach.specialties.joined(separator: " · ")) {
            CoachProfilePhoto(coach: coach, size: .listRow)
        }
    }
}

struct CoachProfilePhoto: View {
    let coach: CoachProfile
    let size: AvatarSize

    var body: some View {
        Group {
            if let photoURL = coach.photoURL {
                AsyncImage(url: photoURL) { phase in
                    if case .success(let image) = phase {
                        image
                            .resizable()
                            .scaledToFill()
                    } else {
                        placeholder
                    }
                }
            } else {
                placeholder
            }
        }
        .frame(width: size.points, height: size.points)
        .clipShape(Circle())
    }

    private var placeholder: some View {
        Circle()
            .fill(Color.secondary.opacity(0.15))
            .overlay {
                Image(systemName: "person.fill")
                    .font(.system(size: size.points * 0.4))
                    .foregroundStyle(.secondary)
            }
    }
}
