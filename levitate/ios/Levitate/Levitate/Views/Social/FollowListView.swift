import SwiftUI

/// Someone's Followers or Following (#2550), a page at a time.
struct FollowListView: View {
    @StateObject private var model: FollowListModel

    init(userID: UUID, kind: FollowListKind) {
        _model = StateObject(wrappedValue: FollowListModel(userID: userID, kind: kind))
    }

    var body: some View {
        Group {
            switch model.state {
            case .loading:
                ProgressView()
            case .isPrivate:
                ContentUnavailableView("Private", systemImage: "lock",
                                       description: Text("Only people this account has accepted can see who they follow and who follows them."))
            case .failed:
                ContentUnavailableView {
                    Label("Couldn't Load", systemImage: "wifi.exclamationmark")
                } actions: {
                    Button("Try Again") { Task { await model.loadFirstPage() } }
                }
            case .loaded:
                List(model.users) { user in
                    NavigationLink {
                        UserProfileView(userID: user.id)
                    } label: {
                        PersonRow(profile: user)
                    }
                    .accessibilityIdentifier("person-\(user.handle ?? user.id.uuidString)")
                    .onAppear {
                        if user.id == model.users.last?.id {
                            Task { await model.loadMore() }
                        }
                    }
                }
                .overlay {
                    if model.users.isEmpty {
                        ContentUnavailableView("Nobody Yet", systemImage: "person.2")
                    }
                }
            }
        }
        .navigationTitle(model.kind.title)
        .bugReportToolbarItem()
        .navigationBarTitleDisplayMode(.inline)
        .task { await model.loadFirstPage() }
    }
}
