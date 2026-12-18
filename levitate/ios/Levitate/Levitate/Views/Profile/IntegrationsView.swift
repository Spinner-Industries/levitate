import SwiftUI
import AuthenticationServices
import AuthKit

/// Profile → Integrations: every service the user can connect, with their
/// connection to it. Connect opens the provider's connect page in an in-app
/// web authentication session and reloads the list when it returns;
/// Disconnect asks first.
struct IntegrationsView: View {
    @Environment(\.webAuthenticationSession) private var webAuthenticationSession
    @State private var state: LoadState<[Integration]> = .loading
    @State private var toDisconnect: Integration?
    @State private var actionError: Error?

    var body: some View {
        LoadStateView(state, failedTitle: "Couldn't Load Integrations", retry: load) { providers in
            List {
                Section {
                    ForEach(providers) { provider in
                        IntegrationRow(provider: provider, card: IntegrationCard(
                            provider, connectFlow: IntegrationConnectFlow.flow(for: provider.provider)
                        )) { flow in
                            Task { await connect(flow) }
                        } onDisconnect: {
                            toDisconnect = provider
                        }
                    }
                } footer: {
                    Text("Connected services share your training with Levitate. Disconnecting stops that and removes Levitate's access.")
                }
                Section {
                    MountainProjectRow()
                } footer: {
                    Text("Mountain Project has no connection to make: its ticks come in as a file.")
                }
            }
            .listStyle(.insetGrouped)
        } empty: {
            ContentUnavailableView("No Integrations", systemImage: AppIcon.integrations.systemImage,
                                   description: Text("There is nothing to connect yet."))
        }
        .navigationTitle("Integrations")
        .navigationBarTitleDisplayMode(.inline)
        .bugReportToolbarItem()
        .task { await load() }
        .refreshable { await load() }
        .confirmationDialog(
            toDisconnect.map { "Disconnect \($0.name)?" } ?? "",
            isPresented: Binding(get: { toDisconnect != nil }, set: { if !$0 { toDisconnect = nil } }),
            titleVisibility: .visible
        ) {
            Button("Disconnect", role: .destructive) {
                if let provider = toDisconnect { Task { await disconnect(provider) } }
            }
        } message: {
            Text("Levitate stops reading from it and forgets its sign-in.")
        }
        .errorAlert("Couldn't Disconnect", error: $actionError)
    }

    private func load() async {
        state.begin()
        do {
            state.finish(.success(try await APIClient.shared.fetchIntegrations()))
        } catch {
            state.finish(.failure(error))
        }
    }

    /// Runs the provider's connect page; finished or cancelled, the list is
    /// read again, as only the API knows whether it connected.
    private func connect(_ flow: IntegrationConnectFlow) async {
        _ = try? await webAuthenticationSession.authenticate(
            using: flow.url, callbackURLScheme: flow.callbackScheme, preferredBrowserSession: .ephemeral
        )
        await load()
    }

    private func disconnect(_ provider: Integration) async {
        toDisconnect = nil
        do {
            try await APIClient.shared.disconnectIntegration(provider: provider.provider)
            await load()
        } catch {
            actionError = error
        }
    }
}

/// Mountain Project's row: its tick export is imported on the website, so
/// the row says where, and opens it.
private struct MountainProjectRow: View {
    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack {
                Text("Mountain Project")
                    .font(.body.weight(.semibold))
                Spacer()
                Text("Import on the website")
                    .font(.caption.weight(.medium))
                    .foregroundStyle(.secondary)
            }
            .accessibilityElement(children: .combine)
            Text(MountainProjectImport.explanation)
                .font(.footnote)
                .foregroundStyle(.secondary)
                .accessibilityIdentifier("integrationExplanation-mountain_project")
            Link(destination: MountainProjectImport.websiteURL) {
                Label("Open the Website", systemImage: "safari")
            }
            .buttonStyle(.bordered)
            .accessibilityIdentifier("integrationWebsite-mountain_project")
        }
        .padding(.vertical, 4)
    }
}

private struct IntegrationRow: View {
    let provider: Integration
    let card: IntegrationCard
    let onConnect: (IntegrationConnectFlow) -> Void
    let onDisconnect: () -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack {
                Text(provider.name)
                    .font(.body.weight(.semibold))
                Spacer()
                Text(card.state)
                    .font(.caption.weight(.medium))
                    .foregroundStyle(provider.connected ? (card.reason == nil ? Color.Theme.success : Color.Theme.warning) : .secondary)
                    .accessibilityIdentifier("integrationState-\(provider.provider)")
            }
            .accessibilityElement(children: .combine)
            if let reason = card.reason {
                Text(reason)
                    .font(.footnote)
                    .foregroundStyle(Color.Theme.warning)
            }
            if provider.connected {
                Text(provider.lastSyncDate.map { "Last synced \($0.formatted(date: .abbreviated, time: .shortened))" } ?? "Never synced")
                    .font(.caption)
                    .foregroundStyle(.secondary)
            }
            HStack(spacing: 12) {
                switch card.connect {
                case .hidden:
                    EmptyView()
                case .disabled:
                    Button(provider.connected ? "Reconnect" : "Connect") {}
                        .buttonStyle(.bordered)
                        .disabled(true)
                        .accessibilityIdentifier("integrationConnect-\(provider.provider)")
                case .enabled(let flow):
                    Button(provider.connected ? "Reconnect" : "Connect") { onConnect(flow) }
                        .buttonStyle(.borderedProminent)
                        .accessibilityIdentifier("integrationConnect-\(provider.provider)")
                }
                if card.canDisconnect {
                    Button("Disconnect", role: .destructive, action: onDisconnect)
                        .buttonStyle(.bordered)
                        .accessibilityIdentifier("integrationDisconnect-\(provider.provider)")
                }
            }
        }
        .padding(.vertical, 4)
    }
}
