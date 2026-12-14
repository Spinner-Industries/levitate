import CoreImage.CIFilterBuiltins
import SwiftUI

/// A together session's lobby (ADR 063, #2675). The host sees the code, a QR
/// of the join link, Invite Friends and Start; a joiner sees who is in and
/// waits for the host. Once the session runs it opens App Leads on the
/// participant's own copy of the workout. `onClose` ends the whole flow.
struct TogetherLobbyView: View {
    @EnvironmentObject var userSession: UserSession
    @StateObject private var model: TogetherLobbyModel
    @State private var showFriendPicker = false
    private let onClose: () -> Void

    init(role: TogetherLobbyModel.Role, onClose: @escaping () -> Void) {
        _model = StateObject(wrappedValue: TogetherLobbyModel(role: role))
        self.onClose = onClose
    }

    var body: some View {
        content
            .navigationTitle(model.isHost ? "Work Out Together" : "Join a Workout")
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarTrailing) {
                    Button("Leave") {
                        Task {
                            await model.leave()
                            onClose()
                        }
                    }
                    .accessibilityIdentifier("togetherLeave")
                }
            }
            .task {
                await model.connect()
                await model.poll()
            }
            .sheet(isPresented: $showFriendPicker) {
                if let ownID = userSession.profile?.id {
                    TogetherFriendPicker(ownID: ownID, excluded: Set(model.session?.participants.map(\.id) ?? [])) { ids in
                        Task { await model.invite(ids) }
                    }
                }
            }
            .fullScreenCover(item: $model.launch) { launch in
                AppLeadsModeView(
                    workout: launch.workout,
                    sections: launch.sections,
                    initialExercises: launch.exercises,
                    initialSupersets: launch.supersets,
                    together: model.session.map {
                        TogetherLaunch(sessionID: $0.id, ownID: userSession.profile?.id, initial: $0)
                    }
                ) {
                    onClose()
                }
            }
    }

    @ViewBuilder private var content: some View {
        switch model.state {
        case .connecting:
            ProgressView(model.isHost ? "Opening the lobby…" : "Joining…")
                .frame(maxWidth: .infinity, maxHeight: .infinity)
        case .failed(let message):
            ContentUnavailableView {
                Label(model.isHost ? "Couldn't Open the Lobby" : "Couldn't Join", systemImage: "person.2.slash")
            } description: {
                Text(message)
                    .accessibilityIdentifier("togetherFailure")
            } actions: {
                Button("Close", action: onClose)
            }
        case .lobby:
            if let session = model.session {
                lobby(session)
            }
        }
    }

    private func lobby(_ session: TogetherSession) -> some View {
        List {
            Section {
                VStack(spacing: 12) {
                    Text(session.workoutName)
                        .font(.headline)
                    Text(session.code)
                        .font(.system(.largeTitle, design: .monospaced).weight(.bold))
                        .tracking(6)
                        .textSelection(.enabled)
                        .accessibilityIdentifier("togetherCode")
                    if model.isHost, let url = model.joinURL, let qr = TogetherQR.image(for: url) {
                        Image(uiImage: qr)
                            .interpolation(.none)
                            .resizable()
                            .scaledToFit()
                            .frame(width: 180, height: 180)
                            .accessibilityLabel("QR code to join")
                            .accessibilityIdentifier("togetherQR")
                    }
                    Text(model.isHost ? "Friends join with this code, or by scanning the code with their camera."
                                      : "Everyone runs the workout on the same clock.")
                        .font(.footnote)
                        .foregroundStyle(.secondary)
                        .multilineTextAlignment(.center)
                }
                .frame(maxWidth: .infinity)
                .padding(.vertical, 8)
            }

            if model.isHost {
                Section {
                    Button {
                        showFriendPicker = true
                    } label: {
                        Label("Invite Friends", systemImage: "person.badge.plus")
                    }
                    .accessibilityIdentifier("togetherInviteFriends")
                }
            }

            Section("In the Lobby") {
                ForEach(session.joined) { participant in
                    participantRow(participant, note: participant.isHost ? "Host" : nil)
                }
                ForEach(session.invited) { participant in
                    participantRow(participant, note: "Invited")
                }
            }

            if let failure = model.failure {
                Section {
                    Text(failure)
                        .font(.footnote)
                        .foregroundStyle(Color.Theme.danger)
                        .accessibilityIdentifier("togetherError")
                }
            }
        }
        .safeAreaInset(edge: .bottom) { footer(session) }
    }

    private func participantRow(_ participant: TogetherParticipant, note: String?) -> some View {
        HStack(spacing: 12) {
            ProfileAvatarView(userID: participant.user.id, version: participant.user.avatarUpdatedAt, size: 36)
            Text(participant.user.name)
            Spacer()
            if let note {
                Text(note)
                    .font(.footnote)
                    .foregroundStyle(.secondary)
            }
        }
        .accessibilityElement(children: .combine)
        .accessibilityIdentifier("togetherParticipant-\(participant.status)-\(participant.id.uuidString.lowercased())")
    }

    @ViewBuilder private func footer(_ session: TogetherSession) -> some View {
        if model.isHost {
            Button {
                Task { await model.start() }
            } label: {
                Label("Start Workout", systemImage: "play.fill")
                    .frame(maxWidth: .infinity)
                    .padding()
                    .background(Color.Theme.accent)
                    .foregroundStyle(Color.Theme.onTint)
                    .clipShape(RoundedRectangle(cornerRadius: 14))
                    .padding(.horizontal)
                    .padding(.bottom, 8)
            }
            .disabled(!model.canStart)
            .accessibilityIdentifier("togetherStart")
        } else {
            let host = session.participants.first(where: \.isHost)?.user.name ?? "the host"
            Text("Waiting for \(host) to start…")
                .font(.subheadline)
                .foregroundStyle(.secondary)
                .frame(maxWidth: .infinity)
                .padding()
                .background(.bar)
                .accessibilityIdentifier("togetherWaiting")
        }
    }
}

/// A QR of a session's join link, drawn with Core Image.
enum TogetherQR {
    static func image(for url: URL) -> UIImage? {
        let filter = CIFilter.qrCodeGenerator()
        filter.message = Data(url.absoluteString.utf8)
        filter.correctionLevel = "M"
        guard let output = filter.outputImage?.transformed(by: CGAffineTransform(scaleX: 10, y: 10)),
              let image = CIContext().createCGImage(output, from: output.extent) else { return nil }
        return UIImage(cgImage: image)
    }
}

/// A join flow opened from a link, a push or the Home banner.
struct TogetherFlowView: View {
    @Environment(\.dismiss) private var dismiss
    let target: TogetherJoinTarget

    var body: some View {
        NavigationStack {
            TogetherLobbyView(role: .join(target)) { dismiss() }
        }
    }
}

/// "Join a Workout": a code typed in, then the lobby.
struct TogetherJoinView: View {
    @Environment(\.dismiss) private var dismiss
    @State private var code = ""
    @State private var target: TogetherJoinTarget?

    private var normalized: String? { TogetherCode.normalize(code) }

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    TextField("Code", text: $code)
                        .textInputAutocapitalization(.characters)
                        .autocorrectionDisabled()
                        .font(.title2.monospaced())
                        .submitLabel(.join)
                        .onSubmit(join)
                        .accessibilityIdentifier("togetherCodeField")
                } footer: {
                    Text("Enter the six-character code on your friend's screen.")
                }
                Section {
                    Button("Join", action: join)
                        .disabled(normalized == nil)
                        .accessibilityIdentifier("togetherJoinButton")
                }
            }
            .navigationTitle("Join a Workout")
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarTrailing) {
                    Button("Cancel") { dismiss() }
                }
            }
            .navigationDestination(item: $target) { target in
                TogetherLobbyView(role: .join(target)) { dismiss() }
                    .navigationBarBackButtonHidden()
            }
        }
    }

    private func join() {
        guard let normalized else { return }
        target = .code(normalized)
    }
}

/// The host's friend picker: mutual follows not yet in the session.
struct TogetherFriendPicker: View {
    @Environment(\.dismiss) private var dismiss
    @StateObject private var model: TogetherFriendPickerModel
    private let onInvite: ([UUID]) -> Void

    init(ownID: UUID, excluded: Set<UUID>, onInvite: @escaping ([UUID]) -> Void) {
        _model = StateObject(wrappedValue: TogetherFriendPickerModel(ownID: ownID, excluded: excluded))
        self.onInvite = onInvite
    }

    var body: some View {
        NavigationStack {
            Group {
                if model.isLoading {
                    ProgressView()
                        .frame(maxWidth: .infinity, maxHeight: .infinity)
                } else if model.friends.isEmpty {
                    ContentUnavailableView("No Friends to Invite", systemImage: "person.2",
                                           description: Text("You can invite people who follow you and whom you follow."))
                } else {
                    List(model.friends) { person in
                        let picked = model.selected.contains(person.id)
                        Button {
                            model.toggle(person)
                        } label: {
                            HStack {
                                PersonRow(profile: person)
                                Spacer()
                                if picked {
                                    Image(systemName: "checkmark")
                                        .foregroundStyle(Color.Theme.accent)
                                }
                            }
                        }
                        .accessibilityAddTraits(picked ? .isSelected : [])
                        .accessibilityIdentifier("togetherFriend-\(person.id.uuidString.lowercased())")
                    }
                }
            }
            .navigationTitle("Invite Friends")
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarTrailing) {
                    Button("Invite") {
                        onInvite(Array(model.selected))
                        dismiss()
                    }
                    .disabled(model.selected.isEmpty)
                    .accessibilityIdentifier("togetherSendInvites")
                }
            }
            .task { await model.load() }
        }
    }
}
