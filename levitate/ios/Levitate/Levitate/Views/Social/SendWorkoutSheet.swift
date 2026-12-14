import SwiftUI

/// 'Send to a Friend' from a workout's menu (#2567): one of the people the
/// user follows or who follows them, an optional message, then Send. The
/// workout lands in their Train inbox.
struct SendWorkoutSheet: View {
    @Environment(\.dismiss) private var dismiss
    @StateObject private var model: SendWorkoutModel
    private let workoutName: String

    init(workoutID: String, workoutName: String, ownID: UUID) {
        _model = StateObject(wrappedValue: SendWorkoutModel(workoutID: workoutID, ownID: ownID))
        self.workoutName = workoutName
    }

    var body: some View {
        NavigationStack {
            content
                .navigationTitle("Send to a Friend")
                .bugReportToolbarItem()
                .navigationBarTitleDisplayMode(.inline)
                .toolbar {
                    if model.sentTo == nil {
                        ToolbarItem(placement: .cancellationAction) {
                            Button("Cancel") { dismiss() }
                        }
                        ToolbarItem(placement: .confirmationAction) {
                            if model.isSending {
                                ProgressView()
                            } else {
                                Button("Send") { Task { await model.send() } }
                                    .fontWeight(.semibold)
                                    .disabled(!model.canSend)
                                    .accessibilityIdentifier("sendWorkoutButton")
                            }
                        }
                    } else {
                        ToolbarItem(placement: .confirmationAction) {
                            Button("Done") { dismiss() }
                        }
                    }
                }
        }
        .task { await model.load() }
    }

    @ViewBuilder private var content: some View {
        if let sent = model.sentTo {
            ContentUnavailableView {
                Label("Sent to \(sent.title)", systemImage: "paperplane")
            } description: {
                Text("\(workoutName) is waiting in their Train inbox.")
            }
            .accessibilityIdentifier("sendWorkoutSent")
        } else {
            switch model.state {
            case .loading:
                ProgressView()
            case .failed:
                ContentUnavailableView {
                    Label("Couldn't Load Your Friends", systemImage: "wifi.exclamationmark")
                } actions: {
                    Button("Try Again") { Task { await model.load() } }
                        .buttonStyle(.borderedProminent)
                }
            case .loaded where model.connections.isEmpty:
                ContentUnavailableView {
                    Label("No One to Send To", systemImage: "person.2")
                } description: {
                    Text("Workouts go to people you follow or who follow you.")
                }
            case .loaded:
                form
            }
        }
    }

    private var form: some View {
        List {
            Section("Workout") {
                Text(workoutName)
            }

            Section("To") {
                ForEach(model.results) { person in
                    let picked = model.recipient?.id == person.id
                    Button { model.toggle(person) } label: {
                        HStack {
                            PersonRow(profile: person)
                            Spacer()
                            if picked {
                                Image(systemName: "checkmark")
                                    .foregroundStyle(Color.Theme.accent)
                            }
                        }
                        .contentShape(Rectangle())
                    }
                    .tint(.primary)
                    .accessibilityAddTraits(picked ? .isSelected : [])
                    .accessibilityIdentifier("sendRecipient-\(person.handle ?? person.id.uuidString.lowercased())")
                }
                if model.results.isEmpty {
                    Text("No friends match \u{201C}\(model.query)\u{201D}.")
                        .foregroundStyle(.secondary)
                }
            }

            Section {
                TextField("Add a message (optional)", text: $model.message, axis: .vertical)
                    .lineLimit(1...4)
                    .accessibilityIdentifier("sendWorkoutMessage")
            } header: {
                Text("Message")
            } footer: {
                if model.messageTooLong {
                    Text("Use at most \(WorkoutShareRules.messageMaxLength) characters.")
                        .foregroundStyle(Color.Theme.danger)
                }
            }

            if let failure = model.failure {
                Section {
                    Text(failure)
                        .foregroundStyle(Color.Theme.danger)
                        .accessibilityIdentifier("sendWorkoutError")
                }
            }
        }
        .searchable(text: $model.query, prompt: "Search friends")
    }
}
