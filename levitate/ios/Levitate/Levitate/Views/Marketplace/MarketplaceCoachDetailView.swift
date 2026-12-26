import SwiftUI
import AuthKit

struct MarketplaceCoachDetailView: View {
    let coach: CoachProfile

    @EnvironmentObject var userSession: UserSession

    @State private var detail: CoachProfile?
    @State private var isLoading = false
    @State private var loadError: String?
    @State private var relationship: CoachClientRelationship?
    @State private var isConnecting = false
    @State private var connectError: String?

    var body: some View {
        Group {
            if isLoading && detail == nil {
                ProgressView()
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
            } else if let detail {
                List {
                    Section {
                        HStack {
                            Spacer()
                            CoachProfilePhoto(coach: detail, size: .header)
                            Spacer()
                        }
                        .listRowBackground(Color.clear)
                    }

                    if !detail.specialties.isEmpty {
                        Section("Specialties") {
                            Text(detail.specialties.joined(separator: " · "))
                        }
                    }

                    if !detail.bio.isEmpty {
                        Section("About") {
                            Text(detail.bio)
                        }
                    }
                }
                .listStyle(.insetGrouped)
            } else {
                ContentUnavailableView(
                    "Couldn't Load Coach",
                    systemImage: "exclamationmark.triangle",
                    description: Text(loadError ?? "Please try again.")
                )
            }
        }
        .navigationTitle(detail?.name ?? coach.name)
        .bugReportToolbarItem()
        .navigationBarTitleDisplayMode(.inline)
        .safeAreaInset(edge: .bottom) {
            Button { connect() } label: {
                if isConnecting {
                    ProgressView()
                        .frame(maxWidth: .infinity)
                } else {
                    Label(connectionLabel, systemImage: connectionIcon)
                    .frame(maxWidth: .infinity)
                }
            }
            .buttonStyle(.borderedProminent)
            .disabled(isConnecting || connectionState != .available)
            .padding()
            .background(.bar)
        }
        .alert("Could Not Connect", isPresented: Binding(
            get: { connectError != nil },
            set: { if !$0 { connectError = nil } }
        )) {
            Button("OK", role: .cancel) {}
        } message: {
            Text(connectError ?? "")
        }
        .task { await load() }
    }

    private var connectionState: CoachConnectionState {
        CoachConnectionState.relationshipStatus(relationship?.status)
    }

    private var connectionLabel: String {
        switch connectionState {
        case .available: return "Connect"
        case .pending: return "Request Pending"
        case .active: return "Connected"
        }
    }

    private var connectionIcon: String {
        switch connectionState {
        case .available: return "person.badge.plus"
        case .pending: return "clock"
        case .active: return "checkmark.circle.fill"
        }
    }

    private func load() async {
        isLoading = true
        loadError = nil
        defer { isLoading = false }
        do {
            async let detailFetch = APIClient.shared.fetchMarketplaceCoach(id: coach.id)
            async let relationshipsFetch = APIClient.shared.fetchCoachClientRelationships()
            detail = try await detailFetch
            relationship = CoachClientRelationship.viewerConnection(
                toCoach: coach.id,
                in: (try? await relationshipsFetch) ?? [],
                userId: userSession.profile?.id
            )
        } catch {
            loadError = "Failed to load this coach."
        }
    }

    private func connect() {
        isConnecting = true
        Task {
            do {
                let created = try await APIClient.shared.requestCoachConnection(coachId: coach.id)
                await MainActor.run {
                    relationship = created
                    isConnecting = false
                }
            } catch {
                await MainActor.run {
                    connectError = "Your request could not be sent. Please try again."
                    isConnecting = false
                }
            }
        }
    }
}
