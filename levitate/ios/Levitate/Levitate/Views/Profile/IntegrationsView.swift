import SwiftUI
import AuthenticationServices
import TipKit
import AuthKit

/// Settings → Integrations: every service the user can connect, with their
/// connection to it. Connect asks the API for the provider's authorization
/// page, opens it in an in-app web authentication session, and says how it
/// went when it returns (Google Calendar's connect is finished by the app,
/// with what the session comes back with); Disconnect asks first, for Google
/// Calendar whether to delete its Levitate calendar too, for Apple Health
/// and a provider that imports (Strava, Wahoo) whether to delete the
/// activities it brought. Apple Health connects on the device: it asks
/// HealthKit for access and syncs (AppleHealthSync), and its row offers Sync
/// now. While a first import runs the list is read again every few seconds,
/// so its count goes up.
struct IntegrationsView: View {
    @Environment(\.webAuthenticationSession) private var webAuthenticationSession
    @State private var state: LoadState<[Integration]> = .loading
    @State private var toDisconnect: Integration?
    @State private var actionError: Error?
    @State private var connectResult: IntegrationConnectResult?
    @State private var includePrivate = false
    @State private var syncError: Error?
    /// This visit may show its tip, decided as the screen appears; the tip
    /// itself waits for the list.
    @State private var tipVisit = false
    @State private var connectTip: (provider: String, tip: IntegrationsConnectTip)?
    private let appleHealth = AppleHealthSync.shared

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
                        IntegrationRow(provider: provider, card: IntegrationCard(provider, appleHealth: appleHealth.status),
                                       includePrivate: $includePrivate, syncing: appleHealth.isSyncing,
                                       tip: connectTip?.provider == provider.provider ? connectTip?.tip : nil) {
                            IntegrationsConnectTip.used()
                            connectTip = nil
                            Task { await connect(provider) }
                        } onDisconnect: {
                            toDisconnect = provider
                        } onSyncNow: {
                            Task { await syncAppleHealth() }
                        }
                    }
                } footer: {
                    Text("Connected services share your training with Levitate. Disconnecting stops that and removes Levitate's access; you choose whether activities already imported stay.")
                }
                Section {
                    MountainProjectRow()
                } footer: {
                    Text("Mountain Project has no connection to make: its ticks come in as a file.")
                }
            }
            .listStyle(.insetGrouped)
            .task(id: providers.contains(where: { IntegrationCard($0).importing != nil })) {
                guard providers.contains(where: { IntegrationCard($0).importing != nil }) else { return }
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
        .onAppear {
            tipVisit = !isPresenting && ScreenTips.mayShow(tourOnScreen: false)
            offerTip()
        }
        .onDisappear {
            tipVisit = false
            connectTip = nil
        }
        .onChange(of: isPresenting) { _, presenting in
            if presenting {
                tipVisit = false
                connectTip = nil
            }
        }
        .confirmationDialog(
            toDisconnect.map { "Disconnect \($0.name)?" } ?? "",
            isPresented: Binding(get: { toDisconnect != nil }, set: { if !$0 { toDisconnect = nil } }),
            titleVisibility: .visible,
            presenting: toDisconnect
        ) { provider in
            if IntegrationCopy.asksToDeleteActivities(provider.provider) {
                Button("Disconnect and Delete Activities", role: .destructive) {
                    Task { await disconnect(provider, deleteActivities: true) }
                }
                Button("Disconnect, Keep Activities") {
                    Task { await disconnect(provider, deleteActivities: false) }
                }
            } else if IntegrationCopy.asksToDeleteCalendar(provider.provider) {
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
            if provider.provider == AppleHealthIntegration.provider {
                Text("Levitate stops reading your workouts from Apple Health. You can also delete the activities it imported; ones you keep stay in your history.")
            } else if IntegrationCopy.asksToDeleteActivities(provider.provider) {
                Text("Levitate stops reading from it and forgets its sign-in. Keep the activities already imported from \(provider.name), or delete them too.")
            } else {
                Text(IntegrationCopy.asksToDeleteCalendar(provider.provider)
                     ? "Levitate stops writing to it and forgets its sign-in. You can also delete the Levitate calendar and its events from your Google Calendar; one you keep stays as it is, and connecting again later makes a new one."
                     : "Levitate stops reading from it and forgets its sign-in. Activities already imported stay.")
            }
        }
        .errorAlert("Couldn't Connect or Disconnect", error: $actionError)
        .errorAlert("Couldn't Sync Apple Health", error: $syncError)
    }

    private func load() async {
        state.begin()
        do {
            state.finish(.success(try await APIClient.shared.fetchIntegrations()))
        } catch {
            state.finish(.failure(error))
        }
        offerTip()
    }

    /// Once the list has loaded, the visit's tip goes on the Connect it names
    /// first; with nothing to connect there is none, and a later visit may
    /// have one. Shown, it stays on its row for the visit.
    private func offerTip() {
        guard tipVisit, connectTip == nil, let providers = state.value,
              let offer = ScreenTips.integrationsOffer(providers, appleHealth: appleHealth.status) else { return }
        connectTip = (offer.anchorProvider, IntegrationsConnectTip(message: offer.message))
        tipVisit = false
    }

    private var isPresenting: Bool {
        toDisconnect != nil || actionError != nil || syncError != nil
    }

    /// Asks the API for the provider's authorization page and runs it. Only
    /// the API knows whether it connected, so the list is read again, then the
    /// result it came back with is said. Cancelled, it says nothing.
    private func connect(_ provider: Integration) async {
        connectResult = nil
        if provider.provider == AppleHealthIntegration.provider {
            await connectAppleHealth()
            return
        }
        if let flow = IntegrationConnectFlow.flow(for: provider.provider) {
            await connect(provider, with: flow)
            return
        }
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

    /// Google Calendar's connect: runs the consent page and finishes the
    /// connect with its answer, which Levitate's web page hands back to the
    /// app (the sheet keeps no web session). Cancelled, it says nothing.
    private func connect(_ provider: Integration, with flow: IntegrationConnectFlow) async {
        do {
            let consent = try await APIClient.shared.integrationConsentURL(flow)
            let returned = try await webAuthenticationSession.authenticate(
                using: consent, callbackURLScheme: flow.callbackScheme, preferredBrowserSession: .ephemeral
            )
            if let path = flow.callbackRequestPath(for: returned) {
                let connected = try await APIClient.shared.finishIntegrationConnect(path)
                connectResult = IntegrationConnectResult(
                    ok: true,
                    message: connected.accountName.map { "Connected \(connected.name) as \($0)." } ?? "Connected \(connected.name)."
                )
            }
        } catch let error as ASWebAuthenticationSessionError where error.code == .canceledLogin {
            // Closed by the user: nothing to say.
        } catch {
            actionError = error
        }
        await load()
    }

    /// Asks HealthKit for access and imports; the API's row then says when.
    private func connectAppleHealth() async {
        do {
            try await appleHealth.connect()
        } catch {
            actionError = error
        }
        await load()
    }

    private func syncAppleHealth() async {
        do {
            try await appleHealth.sync()
        } catch {
            syncError = error
        }
        await load()
    }

    private func disconnect(_ provider: Integration, deleteCalendar: Bool = false, deleteActivities: Bool = false) async {
        toDisconnect = nil
        connectResult = nil
        let isAppleHealth = provider.provider == AppleHealthIntegration.provider
        // Stop syncing first, so no batch reconnects it after the API forgets it.
        if isAppleHealth { appleHealth.forget() }
        do {
            try await APIClient.shared.disconnectIntegration(provider: provider.provider, deleteCalendar: deleteCalendar,
                                                             deleteActivities: deleteActivities)
            await load()
        } catch APIError.httpError(404, _) where isAppleHealth {
            // Connected only on this device: its first batch never arrived.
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
    let syncing: Bool
    /// The screen's tip, on this row's Connect.
    var tip: (any Tip)? = nil
    let onConnect: () -> Void
    let onDisconnect: () -> Void
    let onSyncNow: () -> Void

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
            ForEach(IntegrationCopy.notes(for: provider), id: \.self) { note in
                Text(note)
                    .font(.footnote)
                    .foregroundStyle(.secondary)
                    .fixedSize(horizontal: false, vertical: true)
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
                    .screenTip(tip)
                case .enabled where provider.provider == AppleHealthIntegration.provider:
                    Button("Connect Apple Health", action: onConnect)
                        .buttonStyle(.borderedProminent)
                        .accessibilityIdentifier("integrationConnect-\(provider.provider)")
                        .screenTip(tip)
                case .enabled where provider.provider == "google_calendar":
                    GoogleButton(accessibilityLabel: provider.connected ? "Reconnect Google Calendar" : "Connect Google Calendar", action: onConnect)
                        .accessibilityIdentifier("integrationConnect-\(provider.provider)")
                        .screenTip(tip)
                case .enabled:
                    Button(provider.connected ? "Reconnect" : "Connect", action: onConnect)
                        .buttonStyle(.borderedProminent)
                        .accessibilityIdentifier("integrationConnect-\(provider.provider)")
                        .screenTip(tip)
                }
                if card.canSyncNow {
                    Button(action: onSyncNow) {
                        if syncing {
                            ProgressView()
                        } else {
                            Text("Sync Now")
                        }
                    }
                    .buttonStyle(.bordered)
                    .disabled(syncing)
                    .accessibilityLabel(syncing ? "Syncing" : "Sync Now")
                    .accessibilityIdentifier("integrationSyncNow-\(provider.provider)")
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

/// Google's sign-in button, per its branding guidelines: the G logo and
/// "Continue with Google", on white with a #747775 outline (on #131314 with a
/// #8E918F outline in dark mode).
private struct GoogleButton: View {
    let accessibilityLabel: String
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            HStack(spacing: 10) {
                Image("GoogleG")
                    .resizable()
                    .frame(width: 20, height: 20)
                    .accessibilityHidden(true)
                Text("Continue with Google")
                    .font(.system(size: 15, weight: .medium))
                    .foregroundStyle(Color.Theme.Brand.googleButtonText)
            }
            .padding(.horizontal, 12)
            .frame(minHeight: 44)
            .background(Color.Theme.Brand.googleButtonFill, in: RoundedRectangle(cornerRadius: 4))
            .overlay(
                RoundedRectangle(cornerRadius: 4)
                    .stroke(Color.Theme.Brand.googleButtonStroke, lineWidth: 1)
            )
        }
        .buttonStyle(.plain)
        .accessibilityLabel(accessibilityLabel)
    }
}
