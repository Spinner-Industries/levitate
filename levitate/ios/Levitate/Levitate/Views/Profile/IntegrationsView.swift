import SwiftUI
import AuthenticationServices
import AuthKit

/// Profile → Integrations: every service the user can connect, with their
/// connection to it. Connect asks the API for the provider's consent page,
/// opens it in an in-app web authentication session, finishes the connect
/// with what the session comes back with, and reloads the list; Disconnect
/// asks first (for Google Calendar, whether to delete its Levitate calendar
/// too).
struct IntegrationsView: View {
    @Environment(\.webAuthenticationSession) private var webAuthenticationSession
    @State private var state: LoadState<[Integration]> = .loading
    @State private var toDisconnect: Integration?
    @State private var actionError: Error?
    @State private var actionTitle = "Couldn't Disconnect"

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
            titleVisibility: .visible,
            presenting: toDisconnect
        ) { provider in
            if IntegrationCopy.asksToDeleteCalendar(provider.provider) {
                Button("Disconnect and Delete Calendar", role: .destructive) {
                    Task { await disconnect(provider, deleteCalendar: true) }
                }
                Button("Disconnect, Keep Calendar") {
                    Task { await disconnect(provider, deleteCalendar: false) }
                }
            } else {
                Button("Disconnect", role: .destructive) {
                    Task { await disconnect(provider, deleteCalendar: false) }
                }
            }
            Button("Cancel", role: .cancel) {}
        } message: { provider in
            Text(IntegrationCopy.asksToDeleteCalendar(provider.provider)
                 ? "Levitate stops writing to it and forgets its sign-in. You can also delete the Levitate calendar and its events from your Google Calendar."
                 : "Levitate stops reading from it and forgets its sign-in.")
        }
        .errorAlert(actionTitle, error: $actionError)
    }

    private func load() async {
        state.begin()
        do {
            state.finish(.success(try await APIClient.shared.fetchIntegrations()))
        } catch {
            state.finish(.failure(error))
        }
    }

    /// Runs the provider's consent page and finishes the connect with its
    /// answer; finished, refused or cancelled, the list is read again, as
    /// only the API knows whether it connected.
    private func connect(_ flow: IntegrationConnectFlow) async {
        do {
            let consent = try await APIClient.shared.integrationConsentURL(flow)
            // Ephemeral: the sheet keeps no web session, so Levitate's page
            // hands the provider's answer back to the app.
            let returned = try await webAuthenticationSession.authenticate(
                using: consent, callbackURLScheme: flow.callbackScheme, preferredBrowserSession: .ephemeral
            )
            if let path = flow.callbackRequestPath(for: returned) {
                _ = try await APIClient.shared.finishIntegrationConnect(path)
            }
        } catch let error as ASWebAuthenticationSessionError where error.code == .canceledLogin {
            // Closed by the user: nothing to say.
        } catch {
            actionTitle = "Couldn't Connect"
            actionError = error
        }
        await load()
    }

    private func disconnect(_ provider: Integration, deleteCalendar: Bool) async {
        toDisconnect = nil
        do {
            try await APIClient.shared.disconnectIntegration(provider: provider.provider, deleteCalendar: deleteCalendar)
            await load()
        } catch {
            actionTitle = "Couldn't Disconnect"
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
            ForEach(IntegrationCopy.notes(for: provider), id: \.self) { note in
                Text(note)
                    .font(.footnote)
                    .foregroundStyle(.secondary)
                    .fixedSize(horizontal: false, vertical: true)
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
                case .enabled(let flow) where provider.provider == "google_calendar":
                    GoogleButton(accessibilityLabel: provider.connected ? "Reconnect Google Calendar" : "Connect Google Calendar") { onConnect(flow) }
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

/// Google's sign-in button, per its branding guidelines: the G logo and
/// "Continue with Google", on white with a #747775 outline (on #131314 with a
/// #8E918F outline in dark mode).
private struct GoogleButton: View {
    let accessibilityLabel: String
    let action: () -> Void
    @Environment(\.colorScheme) private var colorScheme

    var body: some View {
        Button(action: action) {
            HStack(spacing: 10) {
                Image("GoogleG")
                    .resizable()
                    .frame(width: 20, height: 20)
                    .accessibilityHidden(true)
                Text("Continue with Google")
                    .font(.system(size: 15, weight: .medium))
                    .foregroundStyle(colorScheme == .dark ? Color(red: 0.89, green: 0.89, blue: 0.89) : Color(red: 0.12, green: 0.12, blue: 0.12))
            }
            .padding(.horizontal, 12)
            .frame(minHeight: 44)
            .background(colorScheme == .dark ? Color(red: 0.075, green: 0.075, blue: 0.078) : .white, in: RoundedRectangle(cornerRadius: 4))
            .overlay(
                RoundedRectangle(cornerRadius: 4)
                    .stroke(colorScheme == .dark ? Color(red: 0.557, green: 0.569, blue: 0.561) : Color(red: 0.455, green: 0.467, blue: 0.459), lineWidth: 1)
            )
        }
        .buttonStyle(.plain)
        .accessibilityLabel(accessibilityLabel)
    }
}
