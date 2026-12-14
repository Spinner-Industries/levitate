import SwiftUI

/// Profile → Follow Requests (#2550): incoming requests to accept or decline.
struct FollowRequestsView: View {
    @EnvironmentObject var userSession: UserSession
    @StateObject private var model = FollowRequestsModel()
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    /// Accessibility sizes leave the handle and both buttons a few letters
    /// wide each, breaking every word mid-word, so the row stacks: the person,
    /// then Accept and Decline beneath them (#2945).
    static func stacks(at size: DynamicTypeSize) -> Bool {
        size.isAccessibilitySize
    }

    var body: some View {
        List {
            ForEach(model.requests) { request in
                if Self.stacks(at: dynamicTypeSize) {
                    VStack(alignment: .leading, spacing: 12) {
                        PersonRow(profile: request.user)
                        ViewThatFits(in: .horizontal) {
                            HStack(spacing: 12) { buttons(for: request) }
                            VStack(alignment: .leading, spacing: 8) { buttons(for: request) }
                        }
                    }
                } else {
                    HStack(spacing: 8) {
                        PersonRow(profile: request.user)
                        Spacer(minLength: 4)
                        buttons(for: request)
                    }
                }
            }
            if let errorMessage = model.errorMessage {
                Text(errorMessage)
                    .font(.caption)
                    .foregroundStyle(Color.Theme.danger)
            }
        }
        .overlay {
            if model.isLoaded && model.requests.isEmpty {
                ContentUnavailableView("No Requests", systemImage: "person.badge.clock",
                                       description: Text("When someone asks to follow you, they show up here."))
            }
        }
        .navigationTitle("Follow Requests")
        .bugReportToolbarItem()
        .navigationBarTitleDisplayMode(.inline)
        .task { await model.load() }
        .refreshable { await model.load() }
        .onChange(of: model.requests) { _, requests in
            if model.isLoaded { userSession.pendingFollowRequestCount = requests.count }
        }
    }

    @ViewBuilder
    private func buttons(for request: FollowRequest) -> some View {
        Button("Accept") {
            Task { await model.accept(request) }
        }
        .buttonStyle(.borderedProminent)
        .accessibilityIdentifier("accept-\(request.user.handle ?? request.id.uuidString)")
        Button("Decline") {
            Task { await model.decline(request) }
        }
        .buttonStyle(.bordered)
        .accessibilityIdentifier("decline-\(request.user.handle ?? request.id.uuidString)")
    }
}
