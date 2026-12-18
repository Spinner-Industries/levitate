import SwiftUI
import AuthenticationServices
import AuthKit

/// Profile → Integrations: every service the user can connect, with their
/// connection to it. Connect asks the API for the provider's authorization
/// page, opens it in an in-app web authentication session, and says how it
/// went when it returns; Disconnect asks first. While a first import runs the
/// list is read again every few seconds, so its count goes up.
struct IntegrationsView: View {
    @Environment(\.webAuthenticationSession) private var webAuthenticationSession
    @State private var state: LoadState<[Integration]> = .loading
    @State private var toDisconnect: Integration?
    @State private var actionError: Error?
    @State private var connectResult: IntegrationConnectResult?
    @State private var includePrivate = false

    /// How often the list is read again while a first import runs.
    private static let importPoll: Duration = .seconds(5)

    var body: some View {
        LoadStateView(state, failedTitle: "Couldn't Load Integrations", retry: load) { providers in
            List {
                if let connectResult {
                    Section {
                        Label(connectResult.message,
                              systemImage: connectResult.ok ? "checkmark.circle.fill" : "exclamationmark.triangle.fill")
                            .foregroundStyle(connectResult.ok ? Color.Theme.success : Color.Theme.warning)
                            .accessibilityIdentifier("integrationConnectResult")
                    }
                }
                Section {
                    ForEach(providers) { provider in
                        IntegrationRow(provider: provider, card: IntegrationCard(provider), includePrivate: $includePrivate) {
                            Task { await connect(provider) }
                        } onDisconnect: {
                            toDisconnect = provider
                        }
                    }
                } footer: {
                    Text("Connected services share your training with Levitate. Disconnecting stops that and removes Levitate's access; activities already imported stay.")
                }
                Section {
                    MountainProjectRow()
                } footer: {
                    Text("Mountain Project has no connection to make: its ticks come in as a file.")
                }
            }
            .listStyle(.insetGrouped)
            .task(id: providers.contains(where: \.importing)) {
                guard providers.contains(where: \.importing) else { return }
                try? await Task.sleep(for: Self.importPoll)
                guard !Task.isCancelled else { return }
                await load()
            }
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
            Text("Levitate stops reading from it and forgets its sign-in. Activities already imported stay.")
        }
        .errorAlert("Couldn't Connect or Disconnect", error: $actionError)
    }

    private func load() async {
        state.begin()
        do {
            state.finish(.success(try await APIClient.shared.fetchIntegrations()))
        } catch {
            state.finish(.failure(error))
        }
    }

    /// Asks the API for the provider's authorization page and runs it. Only
    /// the API knows whether it connected, so the list is read again, then the
    /// result it came back with is said. Cancelled, it says nothing.
    private func connect(_ provider: Integration) async {
        connectResult = nil
        let url: URL
        do {
            url = try await APIClient.shared.integrationConnectURL(provider: provider.provider, includePrivate: includePrivate)
        } catch {
            actionError = error
            return
        }
        let callback = try? await webAuthenticationSession.authenticate(
            using: url, callbackURLScheme: IntegrationConnect.callbackScheme, preferredBrowserSession: .ephemeral
        )
        await load()
        if let callback, let providers = state.value {
            connectResult = IntegrationConnectResult(callback: callback, providers: providers)
        }
    }

    private func disconnect(_ provider: Integration) async {
        toDisconnect = nil
        connectResult = nil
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
    @Binding var includePrivate: Bool
    let onConnect: () -> Void
    let onDisconnect: () -> Void

    private var isStrava: Bool { provider.provider == "strava" }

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
            if let importing = card.importing {
                Label(importing, systemImage: "arrow.down.circle")
                    .font(.footnote)
                    .accessibilityIdentifier("integrationImporting-\(provider.provider)")
            }
            if provider.connected {
                Text(provider.lastSyncDate.map { "Last synced \($0.formatted(date: .abbreviated, time: .shortened))" } ?? "Never synced")
                    .font(.caption)
                    .foregroundStyle(.secondary)
            }
            if card.connect == .enabled && isStrava {
                Toggle("Include activities I keep private on Strava", isOn: $includePrivate)
                    .font(.footnote)
                    .accessibilityIdentifier("integrationIncludePrivate-\(provider.provider)")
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
                case .enabled where isStrava:
                    // Strava's own button artwork, unmodified, as its brand
                    // guidelines require.
                    Button(action: onConnect) {
                        Image("StravaConnectButton")
                            .resizable()
                            .scaledToFit()
                            .frame(height: 48)
                    }
                    .buttonStyle(.plain)
                    .accessibilityLabel("Connect with Strava")
                    .accessibilityIdentifier("integrationConnect-\(provider.provider)")
                case .enabled:
                    Button(provider.connected ? "Reconnect" : "Connect", action: onConnect)
                        .buttonStyle(.borderedProminent)
                        .accessibilityIdentifier("integrationConnect-\(provider.provider)")
                }
                if card.canDisconnect {
                    Button("Disconnect", role: .destructive, action: onDisconnect)
                        .buttonStyle(.bordered)
                        .accessibilityIdentifier("integrationDisconnect-\(provider.provider)")
                }
            }
            if isStrava {
                Image("PoweredByStrava")
                    .resizable()
                    .scaledToFit()
                    .frame(height: 15)
                    .accessibilityLabel("Powered by Strava")
            }
        }
        .padding(.vertical, 4)
    }
}
