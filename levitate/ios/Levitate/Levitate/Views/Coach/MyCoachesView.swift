import SwiftUI
import AuthKit

/// What My Coaches lists: the user's coaches and the invites still open to
/// them. Being a coach is the paid app's (ADR 069), so rows where the user is
/// the coach are left out.
struct MyCoaches {
    var coaches: [CoachClientRelationship]
    var invites: [CoachClientRelationship]

    init(relationships: [CoachClientRelationship], userId: UUID?) {
        coaches = relationships.filter { $0.clientUUID == userId && $0.isActive }
        invites = relationships.filter {
            $0.clientUUID == userId && $0.isPending && !$0.isClientInitiated
        }
    }

    static func fetch(userId: UUID?) async throws -> MyCoaches {
        MyCoaches(relationships: try await APIClient.shared.fetchCoachClientRelationships(), userId: userId)
    }
}

/// The client's side of coaching: the user's coaches, with the conversation,
/// Leave, Block and Report, and the invites they can accept or decline.
struct MyCoachesView: View {
    @EnvironmentObject var userSession: UserSession

    @State private var coachList = LoadState<MyCoaches>()
    @State private var coachToLeave: CoachClientRelationship?
    @State private var coachToBlock: CoachClientRelationship?
    @State private var coachToReport: CoachClientRelationship?
    @State private var inviteToRespond: CoachClientRelationship?
    @State private var unreadByRelationship: [String: Int] = [:]
    @State private var actionError: String?
    private let fetchCoaches: (_ userId: UUID?) async throws -> MyCoaches

    init(fetchCoaches: @escaping (_ userId: UUID?) async throws -> MyCoaches = MyCoaches.fetch) {
        self.fetchCoaches = fetchCoaches
    }

    private var coaches: [CoachClientRelationship] { coachList.value?.coaches ?? [] }
    private var invites: [CoachClientRelationship] { coachList.value?.invites ?? [] }

    var body: some View {
        LoadStateView(coachList, failedTitle: "Couldn't Load Coaches", retry: load) { _ in
            List {
                myCoachesSection
                invitesSection
            }
            .listStyle(.insetGrouped)
        } empty: {
            EmptyView()
        }
        .navigationTitle("My Coaches")
        .bugReportToolbarItem()
        .navigationBarTitleDisplayMode(.inline)
        .sheet(item: $coachToReport) { coach in
            ReportUserSheet(userName: coachDisplayName(coach)) { reason in
                try await APIClient.shared.reportUser(
                    reportedUserId: coach.coachUserId,
                    relationshipId: coach.id,
                    reason: reason
                )
            }
        }
        .confirmationDialog(
            "Leave Coach",
            isPresented: Binding(get: { coachToLeave != nil }, set: { if !$0 { coachToLeave = nil } }),
            titleVisibility: .visible
        ) {
            if let coach = coachToLeave {
                Button("Leave \(coachDisplayName(coach))", role: .destructive) { leave(coach) }
                Button("Cancel", role: .cancel) { coachToLeave = nil }
            }
        } message: {
            if let coach = coachToLeave {
                Text("Stop being coached by \(coachDisplayName(coach))? They'll no longer be able to assign you workouts.")
            }
        }
        .confirmationDialog(
            "Block Coach",
            isPresented: Binding(get: { coachToBlock != nil }, set: { if !$0 { coachToBlock = nil } }),
            titleVisibility: .visible
        ) {
            if let coach = coachToBlock {
                Button("Block \(coachDisplayName(coach))", role: .destructive) { block(coach) }
                Button("Cancel", role: .cancel) { coachToBlock = nil }
            }
        } message: {
            if let coach = coachToBlock {
                Text("This ends your coaching relationship with \(coachDisplayName(coach)) and prevents future invitations between you.")
            }
        }
        .confirmationDialog(
            "Respond to Invite",
            isPresented: Binding(get: { inviteToRespond != nil }, set: { if !$0 { inviteToRespond = nil } }),
            titleVisibility: .visible
        ) {
            if let invite = inviteToRespond {
                Button("Accept") { respond(invite, status: "active") }
                Button("Decline", role: .destructive) { respond(invite, status: "declined") }
                Button("Cancel", role: .cancel) { inviteToRespond = nil }
            }
        } message: {
            if let invite = inviteToRespond {
                Text("Accept coaching from \(coachDisplayName(invite))?")
            }
        }
        .alert("Action Failed", isPresented: Binding(
            get: { actionError != nil },
            set: { if !$0 { actionError = nil } }
        )) {
            Button("OK", role: .cancel) {}
        } message: {
            Text(actionError ?? "")
        }
        .task { await load() }
        .refreshable { await load() }
    }

    // MARK: - Sections

    private var myCoachesSection: some View {
        Section("My Coaches") {
            if coaches.isEmpty {
                Text("No coaches yet. Find one in Library under Coaches.")
                    .font(.subheadline)
                    .foregroundStyle(.secondary)
            } else {
                ForEach(coaches) { coach in
                    NavigationLink {
                        CoachConversationView(
                            relationship: coach,
                            title: coachDisplayName(coach),
                            onRead: { unreadByRelationship[coach.id] = 0 }
                        )
                    } label: {
                        coachRow(coach)
                    }
                        .swipeActions(edge: .trailing) {
                            Button("Leave", role: .destructive) { coachToLeave = coach }
                            Button("Block", role: .destructive) { coachToBlock = coach }
                            Button("Report") { coachToReport = coach }
                                .tint(Color.Theme.warning)
                        }
                }
            }
        }
    }

    private var invitesSection: some View {
        Section("Invites") {
            if invites.isEmpty {
                Text("No pending invites.")
                    .font(.subheadline)
                    .foregroundStyle(.secondary)
            } else {
                ForEach(invites) { invite in
                    Button { inviteToRespond = invite } label: {
                        inviteRow(invite)
                    }
                    .buttonStyle(.plain)
                }
            }
        }
    }

    // MARK: - Rows

    private func coachRow(_ coach: CoachClientRelationship) -> some View {
        HStack(spacing: 12) {
            Image(systemName: "person.circle.fill")
                .font(.title2)
                .foregroundStyle(Color.Theme.coach)
            VStack(alignment: .leading, spacing: 2) {
                Text(coachDisplayName(coach))
                    .font(.body)
                if !coach.coachEmail.isEmpty {
                    Text(coach.coachEmail)
                        .font(.caption)
                        .foregroundStyle(.secondary)
                }
                Text("Coaching since \(formattedDate(coach.acceptedAt ?? coach.invitedAt))")
                    .font(.caption2)
                    .foregroundStyle(.tertiary)
            }
            Spacer()
            if let unread = unreadByRelationship[coach.id], unread > 0 {
                CoachUnreadBadge(count: unread)
            }
        }
        .padding(.vertical, 2)
    }

    private func inviteRow(_ invite: CoachClientRelationship) -> some View {
        HStack(spacing: 12) {
            Image(systemName: "person.circle.fill")
                .font(.title2)
                .foregroundStyle(.secondary)
            VStack(alignment: .leading, spacing: 2) {
                Text(coachDisplayName(invite))
                    .font(.body)
                Text("Invited \(formattedDate(invite.invitedAt))")
                    .font(.caption)
                    .foregroundStyle(.secondary)
            }
            Spacer()
            Text("Pending")
                .font(.caption)
                .padding(.horizontal, 8)
                .padding(.vertical, 3)
                .background(Color.Theme.warning.opacity(0.15))
                .foregroundStyle(Color.Theme.warning)
                .clipShape(Capsule())
        }
        .padding(.vertical, 2)
    }

    // MARK: - Helpers

    private func coachDisplayName(_ rel: CoachClientRelationship) -> String {
        rel.coachName.isEmpty ? rel.coachEmail : rel.coachName
    }

    private func formattedDate(_ iso: String) -> String {
        let f = ISO8601DateFormatter()
        f.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
        if let date = f.date(from: iso) {
            return DateFormatter.localizedString(from: date, dateStyle: .medium, timeStyle: .none)
        }
        f.formatOptions = [.withInternetDateTime]
        if let date = f.date(from: iso) {
            return DateFormatter.localizedString(from: date, dateStyle: .medium, timeStyle: .none)
        }
        return iso
    }

    // MARK: - Actions

    private func load() async {
        coachList.begin()
        do {
            coachList.finish(.success(try await fetchCoaches(userSession.profile?.id)), isEmpty: { _ in false })
        } catch {
            coachList.finish(.failure(error), isEmpty: { _ in false })
        }
        guard let loaded = coachList.value else { return }
        userSession.pendingCoachInviteCount = loaded.invites.count

        // Unread badges are a hint on rows that loaded, so one that can't be
        // fetched just isn't shown.
        unreadByRelationship = [:]
        for coach in loaded.coaches {
            if let page = try? await APIClient.shared.fetchCoachMessages(relationshipId: coach.id, limit: 1) {
                unreadByRelationship[coach.id] = page.unreadCount
            }
        }
    }

    private func leave(_ coach: CoachClientRelationship) {
        Task {
            do {
                _ = try await APIClient.shared.updateCoachClientRelationship(id: coach.id, status: "removed")
                await MainActor.run {
                    coachList.update { $0.coaches.removeAll { $0.id == coach.id } }
                    coachToLeave = nil
                }
            } catch {
                await MainActor.run {
                    coachToLeave = nil
                    actionError = "The coaching relationship could not be ended. Please try again."
                }
            }
        }
    }

    private func block(_ coach: CoachClientRelationship) {
        Task {
            do {
                try await APIClient.shared.blockUser(blockedUserId: coach.coachUserId)
                await MainActor.run {
                    coachList.update { $0.coaches.removeAll { $0.id == coach.id } }
                    coachToBlock = nil
                }
            } catch {
                await MainActor.run {
                    coachToBlock = nil
                    actionError = "The coach could not be blocked. Please try again."
                }
            }
        }
    }

    private func respond(_ invite: CoachClientRelationship, status: String) {
        Task {
            do {
                let updated = try await APIClient.shared.updateCoachClientRelationship(id: invite.id, status: status)
                await MainActor.run {
                    coachList.update { list in
                        list.invites.removeAll { $0.id == invite.id }
                        if status == "active" { list.coaches.append(updated) }
                    }
                    userSession.pendingCoachInviteCount = invites.count
                    inviteToRespond = nil
                }
            } catch {
                await MainActor.run {
                    inviteToRespond = nil
                    actionError = CoachRelationshipError.responseMessage(for: error)
                }
            }
        }
    }
}
