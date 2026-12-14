import SwiftUI

/// Profile → Blocked (#3406): the people the user has blocked, each with an
/// Unblock button behind a confirmation.
struct BlockedUsersView: View {
    @StateObject private var model = BlockedUsersModel()
    @State private var confirming: BlockedUser?
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    var body: some View {
        List {
            ForEach(model.blocked) { entry in
                if PersonRow.stacks(at: dynamicTypeSize) {
                    VStack(alignment: .leading, spacing: 12) {
                        PersonRow(profile: entry.user)
                        unblockButton(for: entry)
                    }
                } else {
                    HStack(spacing: 8) {
                        PersonRow(profile: entry.user)
                        Spacer(minLength: 4)
                        unblockButton(for: entry)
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
            if model.isLoaded && model.blocked.isEmpty {
                ContentUnavailableView("No One Blocked", systemImage: "hand.raised",
                                       description: Text("People you block from their profile show up here."))
            }
        }
        .navigationTitle("Blocked")
        .bugReportToolbarItem()
        .navigationBarTitleDisplayMode(.inline)
        .confirmationDialog("Unblock \(confirming?.user.title ?? "")?",
                            isPresented: Binding(get: { confirming != nil }, set: { if !$0 { confirming = nil } }),
                            titleVisibility: .visible,
                            presenting: confirming) { entry in
            Button("Unblock") {
                Task { await model.unblock(entry) }
            }
        } message: { _ in
            Text("You'll see each other's profiles again. Follows the block removed aren't restored.")
        }
        .task { await model.load() }
        .refreshable { await model.load() }
    }

    private func unblockButton(for entry: BlockedUser) -> some View {
        Button("Unblock") {
            confirming = entry
        }
        .buttonStyle(.bordered)
        .accessibilityIdentifier("unblock-\(entry.user.handle ?? entry.id.uuidString)")
    }
}
