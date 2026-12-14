import SwiftUI
import AuthKit

struct CoachConversationView: View {
    @EnvironmentObject var userSession: UserSession

    let relationship: CoachClientRelationship
    let title: String
    var onRead: () -> Void = {}

    @State private var newestFirst: [CoachMessage] = []
    @State private var draft = ""
    @State private var unreadCount = 0
    @State private var isLoading = false
    @State private var isLoadingOlder = false
    @State private var isSending = false
    @State private var hasMore = false
    @State private var errorMessage: String?
    @State private var scrollTarget: String?

    private var messages: [CoachMessage] {
        CoachConversationDisplay.ascending(newestFirst)
    }

    var body: some View {
        ScrollViewReader { proxy in
            ScrollView {
                LazyVStack(spacing: 10) {
                    if hasMore {
                        Button {
                            Task { await loadOlder() }
                        } label: {
                            if isLoadingOlder { ProgressView() } else { Text("Load Earlier Messages") }
                        }
                        .disabled(isLoadingOlder)
                    }

                    if isLoading && messages.isEmpty {
                        ProgressView().padding(.top, 40)
                    } else if messages.isEmpty {
                        ContentUnavailableView(
                            "No Messages",
                            systemImage: "bubble.left.and.bubble.right",
                            description: Text("Start the conversation below.")
                        )
                        .padding(.top, 40)
                    } else {
                        ForEach(messages) { message in
                            messageRow(message)
                                .id(message.id)
                        }
                    }
                }
                .padding()
            }
            .refreshable { await refresh() }
            .onChange(of: scrollTarget) { target in
                if let target {
                    withAnimation { proxy.scrollTo(target, anchor: .bottom) }
                }
            }
        }
        .navigationTitle(title)
        .bugReportToolbarItem()
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            if unreadCount > 0 {
                ToolbarItem(placement: .topBarTrailing) {
                    Text("\(unreadCount) unread")
                        .font(.caption.weight(.semibold))
                        .foregroundStyle(Color.Theme.accent)
                }
            }
        }
        .safeAreaInset(edge: .bottom) { composer }
        .task { await refresh() }
        .alert("Messaging Error", isPresented: Binding(
            get: { errorMessage != nil },
            set: { if !$0 { errorMessage = nil } }
        )) {
            Button("OK", role: .cancel) {}
        } message: {
            Text(errorMessage ?? "")
        }
    }

    private var composer: some View {
        HStack(alignment: .bottom, spacing: 10) {
            TextField("Message", text: $draft, axis: .vertical)
                .lineLimit(1...5)
                .textFieldStyle(.roundedBorder)
            Button {
                send()
            } label: {
                if isSending {
                    ProgressView()
                } else {
                    Image(systemName: "arrow.up.circle.fill")
                        .font(.title2)
                }
            }
            .disabled(isSending || draft.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
        }
        .padding()
        .background(.bar)
    }

    private func messageRow(_ message: CoachMessage) -> some View {
        let isMine = UUID(uuidString: message.senderId) == userSession.profile?.id
        return HStack {
            if isMine { Spacer(minLength: 48) }
            VStack(alignment: isMine ? .trailing : .leading, spacing: 4) {
                Text(message.body)
                    .padding(.horizontal, 12)
                    .padding(.vertical, 8)
                    .background(isMine ? Color.Theme.accent : Color.secondary.opacity(0.15))
                    .foregroundStyle(isMine ? Color.Theme.onTint : Color.primary)
                    .clipShape(RoundedRectangle(cornerRadius: 14))
            }
            if !isMine { Spacer(minLength: 48) }
        }
    }

    private func refresh() async {
        isLoading = true
        defer { isLoading = false }
        do {
            let page = try await APIClient.shared.fetchCoachMessages(relationshipId: relationship.id)
            newestFirst = page.messages
            scrollTarget = page.messages.first?.id
            unreadCount = page.unreadCount
            hasMore = page.messages.count == page.limit
            if page.unreadCount > 0 {
                _ = try await APIClient.shared.markCoachMessagesRead(relationshipId: relationship.id)
                unreadCount = 0
                onRead()
            }
        } catch {
            errorMessage = "Messages could not be loaded. Please try again."
        }
    }

    private func loadOlder() async {
        isLoadingOlder = true
        defer { isLoadingOlder = false }
        do {
            let page = try await APIClient.shared.fetchCoachMessages(
                relationshipId: relationship.id,
                offset: newestFirst.count
            )
            let existing = Set(newestFirst.map(\.id))
            newestFirst.append(contentsOf: page.messages.filter { !existing.contains($0.id) })
            hasMore = page.messages.count == page.limit
        } catch {
            errorMessage = "Earlier messages could not be loaded."
        }
    }

    private func send() {
        let body = draft.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !body.isEmpty else { return }
        isSending = true
        Task {
            do {
                let message = try await APIClient.shared.sendCoachMessage(relationshipId: relationship.id, body: body)
                await MainActor.run {
                    newestFirst.insert(message, at: 0)
                    draft = ""
                    isSending = false
                    scrollTarget = message.id
                }
                await PushNotifications.shared.askAfterSocialAction()
            } catch {
                await MainActor.run {
                    errorMessage = "Your message could not be sent. Please try again."
                    isSending = false
                }
            }
        }
    }

}

struct CoachUnreadBadge: View {
    let count: Int

    var body: some View {
        Text("\(count)")
            .font(.caption2.weight(.bold))
            .foregroundStyle(Color.Theme.onTint)
            .padding(.horizontal, 7)
            .padding(.vertical, 3)
            .background(Color.Theme.danger)
            .clipShape(Capsule())
            .accessibilityLabel("\(count) unread message\(count == 1 ? "" : "s")")
    }
}
