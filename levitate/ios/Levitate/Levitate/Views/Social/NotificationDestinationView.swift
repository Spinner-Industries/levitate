import AuthKit
import SwiftUI

/// The screen a tapped push opens in a sheet (#2571): the actor's profile, the
/// follow requests, or the coach conversation.
struct NotificationDestinationView: View {
    @Environment(\.dismiss) private var dismiss
    let route: NotificationRoute

    var body: some View {
        NavigationStack {
            destination
                .toolbar {
                    ToolbarItem(placement: .cancellationAction) {
                        Button("Close") { dismiss() }
                    }
                }
        }
    }

    @ViewBuilder private var destination: some View {
        switch route {
        case .profile(let id):
            UserProfileView(userID: id)
        case .followRequests:
            FollowRequestsView()
        case .coachConversation(let id):
            CoachConversationLinkView(relationshipID: id)
        case .userReports:
            UserReportReviewView()
        case .post, .shareInbox, .together:
            EmptyView()
        }
    }
}

/// A coach conversation found by its relationship, which is all a push names.
/// It opens only for the client: a coach's end of the thread is the paid
/// app's (ADR 069).
private struct CoachConversationLinkView: View {
    @EnvironmentObject var userSession: UserSession
    let relationshipID: String

    @State private var relationship: CoachClientRelationship?
    @State private var unavailable = false

    var body: some View {
        Group {
            if let relationship {
                CoachConversationView(relationship: relationship, title: title(relationship))
            } else if unavailable {
                ContentUnavailableView("Conversation Unavailable", systemImage: "bubble.left.and.bubble.right",
                                       description: Text("This conversation isn't available."))
                    .navigationTitle("Messages")
                    .bugReportToolbarItem()
            } else {
                ProgressView()
            }
        }
        .task {
            let all = try? await APIClient.shared.fetchCoachClientRelationships()
            let userID = userSession.profile?.id
            relationship = all?.first { $0.id == relationshipID && $0.isActive && $0.clientUUID == userID }
            unavailable = relationship == nil
        }
    }

    private func title(_ relationship: CoachClientRelationship) -> String {
        relationship.coachName.isEmpty ? relationship.coachEmail : relationship.coachName
    }
}
