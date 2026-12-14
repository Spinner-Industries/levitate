import SwiftUI

struct ImpersonateUserPickerView: View {
    let debugSecret: String

    @EnvironmentObject var userSession: UserSession
    @Environment(\.dismiss) private var dismiss

    @State private var searchText = ""
    @State private var users: [DebugUser] = []
    @State private var total = 0
    @State private var isLoading = false
    @State private var isLoadingMore = false
    @State private var error: String?
    @State private var loadMoreError: String?
    @State private var impersonatingID: String?
    @State private var loadMoreTask: Task<Void, Never>?

    private let limit = 50

    var body: some View {
        Group {
            if isLoading && users.isEmpty {
                ProgressView().frame(maxWidth: .infinity, maxHeight: .infinity)
            } else if let error, users.isEmpty {
                ContentUnavailableView(
                    "Couldn't Load",
                    systemImage: "exclamationmark.triangle",
                    description: Text(error)
                )
            } else if users.isEmpty {
                ContentUnavailableView(
                    "No Users",
                    systemImage: "person.slash",
                    description: Text("No users matched your search.")
                )
            } else {
                List {
                    ForEach(users, id: \.id) { user in
                        userRow(user)
                    }
                    if users.count < total {
                        HStack {
                            Spacer()
                            if isLoadingMore {
                                ProgressView()
                            } else {
                                Button("Load More") {
                                    loadMoreError = nil
                                    loadMoreTask = Task { await loadMore() }
                                }
                            }
                            Spacer()
                        }
                        .listRowBackground(Color.clear)
                    }
                    if let loadMoreError {
                        Text(loadMoreError)
                            .font(.caption)
                            .foregroundStyle(Color.Theme.danger)
                            .frame(maxWidth: .infinity, alignment: .center)
                            .listRowBackground(Color.clear)
                    }
                }
                .listStyle(.insetGrouped)
            }
        }
        .navigationTitle("All Users")
        .bugReportToolbarItem()
        .navigationBarTitleDisplayMode(.inline)
        .searchable(text: $searchText, prompt: "Search by name or email")
        .task(id: searchText) { await load() }
    }

    @ViewBuilder
    private func userRow(_ user: DebugUser) -> some View {
        let isCurrent = userSession.profile?.id == UUID(uuidString: user.id)
        let isImpersonating = impersonatingID == user.id

        Button {
            guard !isCurrent, !isImpersonating else { return }
            impersonatingID = user.id
            Task {
                do {
                    try await userSession.impersonate(userID: user.id, debugSecret: debugSecret)
                    dismiss()
                } catch {
                    impersonatingID = nil
                }
            }
        } label: {
            HStack(spacing: 12) {
                VStack(alignment: .leading, spacing: 3) {
                    Text(user.email)
                        .font(.body)
                        .foregroundStyle(.primary)
                    if !user.name.isEmpty {
                        Text(user.name)
                            .font(.caption)
                            .foregroundStyle(.secondary)
                    }
                    let summary = entitlementSummary(user)
                    if !summary.isEmpty {
                        Text("\(user.role) · \(summary)")
                            .font(.caption)
                            .foregroundStyle(.secondary)
                    } else {
                        Text(user.role)
                            .font(.caption)
                            .foregroundStyle(.secondary)
                    }
                }
                Spacer()
                if isImpersonating {
                    ProgressView()
                } else if isCurrent {
                    Image(systemName: "checkmark").foregroundStyle(.secondary)
                }
            }
            .padding(.vertical, 2)
        }
        .disabled(isCurrent || impersonatingID != nil)
    }

    private func entitlementSummary(_ user: DebugUser) -> String {
        user.entitlements
            .map { "\($0.axis):\($0.tier)" }
            .joined(separator: ", ")
    }

    private func load() async {
        loadMoreTask?.cancel()
        loadMoreTask = nil
        isLoading = true
        error = nil
        loadMoreError = nil
        defer { isLoading = false }
        do {
            let response = try await userSession.fetchDebugUsers(query: searchText, limit: limit, offset: 0, debugSecret: debugSecret)
            users = response.users
            total = response.total
        } catch {
            self.error = error.localizedDescription
        }
    }

    private func loadMore() async {
        guard !isLoadingMore else { return }
        isLoadingMore = true
        defer { isLoadingMore = false }
        do {
            let response = try await userSession.fetchDebugUsers(query: searchText, limit: limit, offset: users.count, debugSecret: debugSecret)
            guard !Task.isCancelled else { return }
            users.append(contentsOf: response.users)
            total = response.total
        } catch {
            loadMoreError = error.localizedDescription
        }
    }
}
