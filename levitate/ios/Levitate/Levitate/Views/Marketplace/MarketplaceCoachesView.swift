import SwiftUI
import AuthKit

struct MarketplaceCoachesView: View {
    @State private var coaches: [CoachProfile] = []
    @State private var isLoading = false
    @State private var loadError: String?

    var body: some View {
        Group {
            if isLoading && coaches.isEmpty {
                ProgressView()
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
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
            } else {
                List(coaches) { coach in
                    NavigationLink(value: coach) {
                        CoachMarketplaceRow(coach: coach)
                    }
                    .cardListRow()
                }
                .listStyle(.plain)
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
        HStack(spacing: 12) {
            CoachProfilePhoto(coach: coach, size: 56)
            VStack(alignment: .leading, spacing: 5) {
                Text(coach.name)
                    .font(.headline)
                if !coach.specialties.isEmpty {
                    Text(coach.specialties.joined(separator: " · "))
                        .font(.caption)
                        .foregroundStyle(.secondary)
                        .lineLimit(2)
                }
            }
        }
        .padding(.vertical, 4)
    }
}

struct CoachProfilePhoto: View {
    let coach: CoachProfile
    let size: CGFloat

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
        .frame(width: size, height: size)
        .clipShape(Circle())
    }

    private var placeholder: some View {
        Circle()
            .fill(Color.secondary.opacity(0.15))
            .overlay {
                Image(systemName: "person.fill")
                    .font(.system(size: size * 0.4))
                    .foregroundStyle(.secondary)
            }
    }
}
