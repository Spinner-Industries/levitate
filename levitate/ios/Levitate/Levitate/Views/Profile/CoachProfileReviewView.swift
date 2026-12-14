import SwiftUI
import AuthKit

struct CoachProfileReviewView: View {
    @State private var profiles: [CoachProfile] = []
    @State private var isLoading = false
    @State private var workingIDs: Set<String> = []
    @State private var errorMessage: String?

    private var pending: [CoachProfile] {
        profiles.filter { $0.approvedAt == nil }
    }

    private var approved: [CoachProfile] {
        profiles.filter { $0.approvedAt != nil }
    }

    var body: some View {
        Group {
            if isLoading && profiles.isEmpty {
                ProgressView()
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
            } else if profiles.isEmpty {
                ContentUnavailableView(
                    "No Coach Listings",
                    systemImage: "person.crop.rectangle.stack",
                    description: Text("There are no submitted coach profiles to review.")
                )
            } else {
                List {
                    if !pending.isEmpty {
                        Section("Pending") {
                            ForEach(pending) { profile in
                                profileRow(profile, approved: false)
                            }
                        }
                    }
                    if !approved.isEmpty {
                        Section("Approved") {
                            ForEach(approved) { profile in
                                profileRow(profile, approved: true)
                            }
                        }
                    }
                }
            }
        }
        .navigationTitle("Coach Listings")
        .bugReportToolbarItem()
        .navigationBarTitleDisplayMode(.inline)
        .task { await load() }
        .refreshable { await load() }
        .alert("Action Failed", isPresented: Binding(
            get: { errorMessage != nil },
            set: { if !$0 { errorMessage = nil } }
        )) {
            Button("OK", role: .cancel) {}
        } message: {
            Text(errorMessage ?? "")
        }
    }

    private func profileRow(_ profile: CoachProfile, approved: Bool) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            Text(profile.name)
                .font(.headline)
            if !profile.specialties.isEmpty {
                Text(profile.specialties.joined(separator: " · "))
                    .font(.subheadline)
                    .foregroundStyle(.secondary)
            }
            if !profile.bio.isEmpty {
                Text(profile.bio)
                    .font(.subheadline)
                    .lineLimit(3)
            }
            Button(approved ? "Unapprove" : "Approve", role: approved ? .destructive : nil) {
                Task { await setApproval(profile, approved: !approved) }
            }
            .buttonStyle(.bordered)
            .disabled(workingIDs.contains(profile.id))
        }
        .padding(.vertical, 4)
    }

    private func load() async {
        isLoading = true
        defer { isLoading = false }
        do {
            profiles = try await APIClient.shared.fetchAdminCoachProfiles()
        } catch {
            errorMessage = "Coach listings could not be loaded."
        }
    }

    private func setApproval(_ profile: CoachProfile, approved: Bool) async {
        workingIDs.insert(profile.id)
        defer { workingIDs.remove(profile.id) }
        do {
            let updated = try await APIClient.shared.updateAdminCoachProfile(profile, approved: approved)
            if let index = profiles.firstIndex(where: { $0.id == updated.id }) {
                profiles[index] = updated
            }
        } catch {
            errorMessage = "The coach listing could not be updated."
        }
    }
}
