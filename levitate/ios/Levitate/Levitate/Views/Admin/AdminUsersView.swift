import SwiftUI

/// Profile → Admin → Users: search users by name or email and open one to
/// edit their entitlements (ADR 060).
struct AdminUsersView: View {
    @State private var users: [AdminUser] = []
    @State private var total = 0
    @State private var query = ""
    @State private var isLoading = true
    @State private var errorMessage: String?
    private let source: AdminUserSource

    init(source: AdminUserSource = AdminUserSources.current) {
        self.source = source
    }

    var body: some View {
        Group {
            if isLoading && users.isEmpty {
                ProgressView()
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
            } else if users.isEmpty {
                ContentUnavailableView(
                    query.isEmpty ? "No Users" : "No Matches",
                    systemImage: "person.2",
                    description: Text(query.isEmpty ? "There are no users yet." : "No user's name or email matches “\(query)”.")
                )
            } else {
                List {
                    Section {
                        ForEach(users) { user in
                            NavigationLink {
                                AdminUserDetailView(userID: user.id, source: source) { updated in
                                    if let index = users.firstIndex(where: { $0.id == updated.id }) {
                                        users[index] = updated
                                    }
                                }
                            } label: {
                                row(user)
                            }
                            .accessibilityIdentifier("admin-user-\(user.id)")
                        }
                    } footer: {
                        if total > users.count {
                            Text("Showing \(users.count) of \(total). Search to narrow it down.")
                        }
                    }
                }
            }
        }
        .navigationTitle("Users")
        .navigationBarTitleDisplayMode(.inline)
        .bugReportToolbarItem()
        .searchable(text: $query, prompt: "Search name or email")
        .task(id: query) {
            // Wait out typing before searching; a newer query cancels this one.
            if !query.isEmpty {
                try? await Task.sleep(for: .milliseconds(300))
                guard !Task.isCancelled else { return }
            }
            await load()
        }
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

    private func row(_ user: AdminUser) -> some View {
        VStack(alignment: .leading, spacing: 4) {
            HStack {
                Text(user.name.isEmpty ? "No name" : user.name)
                    .font(.headline)
                if user.role == .admin {
                    Text("admin")
                        .font(.caption.bold())
                        .foregroundStyle(Color.Theme.Palette.orangeText)
                }
                if user.suspendedAt != nil {
                    Text("suspended")
                        .font(.caption.bold())
                        .foregroundStyle(Color.Theme.danger)
                }
            }
            Text(user.email.isEmpty ? "No email" : user.email)
                .font(.subheadline)
                .foregroundStyle(.secondary)
            Text(user.tierSummary)
                .font(.caption)
                .foregroundStyle(.secondary)
        }
        .padding(.vertical, 2)
    }

    private func load() async {
        isLoading = true
        defer { isLoading = false }
        do {
            let page = try await source.listUsers(query: query.trimmingCharacters(in: .whitespacesAndNewlines))
            users = page.users
            total = page.total
        } catch {
            // A newer keystroke cancels the in-flight request, which URLSession
            // reports as URLError(.cancelled) rather than CancellationError.
            guard !LoadFailure.isCancellation(error) else { return }
            errorMessage = "Users could not be loaded."
        }
    }
}
