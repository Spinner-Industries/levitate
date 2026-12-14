import SwiftUI

/// The 'This Week' card at the top of Progress → Friends (#2574): the user
/// and the friends who follow them back and have joined, ranked by sessions,
/// volume and streak, each row opening that person's profile. Opted out, it
/// is a prompt to join instead; the same setting is the Weekly Board toggle
/// in Public Profile. The feed screen loads it and shows its errors, since
/// modifiers on a list section apply to each of its rows.
struct WeeklyBoardSection: View {
    @ObservedObject var model: WeeklyBoardModel
    @EnvironmentObject private var userSession: UserSession
    @AppStorage("weightUnit") private var weightUnit = "lb"

    var body: some View {
        Section {
            switch model.state {
            case .loading:
                ProgressView()
                    .frame(maxWidth: .infinity)
            case .failed:
                HStack {
                    Text("Couldn't load the board.")
                        .foregroundStyle(.secondary)
                    Spacer()
                    Button("Retry") { Task { await model.refresh() } }
                        .buttonStyle(.borderless)
                        .accessibilityIdentifier("boardRetry")
                }
            case .empty:
                EmptyView()
            case .loaded(let board):
                if board.optedIn {
                    ForEach(Array(board.entries.enumerated()), id: \.element.id) { index, entry in
                        NavigationLink {
                            UserProfileView(userID: entry.userID)
                        } label: {
                            BoardRow(rank: index + 1, entry: entry, weightUnit: weightUnit)
                        }
                        .accessibilityIdentifier("boardRow-\(index + 1)")
                    }
                    if board.entries.count < 2 {
                        Text("Friends who follow you back show up here once they join the board.")
                            .font(.footnote)
                            .foregroundStyle(.secondary)
                            .accessibilityIdentifier("boardNoFriendsYet")
                    }
                } else {
                    joinPrompt
                }
            }
        } header: {
            Text("This Week")
                .accessibilityIdentifier("weeklyBoardHeader")
        }
    }

    private var joinPrompt: some View {
        VStack(alignment: .leading, spacing: 10) {
            Text("Compare this week's sessions, volume and streak with friends who follow you back.")
                .font(.subheadline)
                .foregroundStyle(.secondary)
                .accessibilityIdentifier("boardJoinPrompt")
            Button {
                Task {
                    if let profile = await model.join() {
                        userSession.applyProfile(profile)
                    }
                }
            } label: {
                if model.isJoining {
                    ProgressView()
                } else {
                    Text("Join the Board")
                }
            }
            .buttonStyle(.borderedProminent)
            .disabled(model.isJoining)
            .accessibilityIdentifier("joinBoard")
        }
        .padding(.vertical, 4)
    }
}

/// One person's week: rank, avatar, name, and sessions, volume and streak.
struct BoardRow: View {
    let rank: Int
    let entry: BoardEntry
    let weightUnit: String

    var body: some View {
        HStack(spacing: 10) {
            Text("\(rank)")
                .font(.headline.monospacedDigit())
                .foregroundStyle(.secondary)
                .frame(minWidth: 20)
            ProfileAvatarView(userID: entry.userID, version: entry.avatarUpdatedAt, size: 36)
            VStack(alignment: .leading, spacing: 2) {
                Text(entry.name)
                    .font(.subheadline.bold())
                    .lineLimit(1)
                Text("\(entry.sessionsText) · \(entry.volumeText(weightUnit: weightUnit))")
                    .font(.caption.monospacedDigit())
                    .foregroundStyle(.secondary)
            }
            Spacer(minLength: 8)
            Label("\(entry.streakWeeks)", systemImage: "flame.fill")
                .font(.caption.bold().monospacedDigit())
                .foregroundStyle(entry.streakWeeks > 0 ? Color.Theme.accent : .secondary)
        }
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(BoardRow.accessibilityLabel(rank: rank, entry: entry, weightUnit: weightUnit))
    }

    static func accessibilityLabel(rank: Int, entry: BoardEntry, weightUnit: String) -> String {
        "\(rank). \(entry.name), \(entry.sessionsText), \(entry.volumeText(weightUnit: weightUnit)), \(entry.streakText)"
    }
}
