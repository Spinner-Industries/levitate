import SwiftUI
import AuthKit
import UIKit

// MARK: - Completion View

struct WorkoutCompletionView: View {
    let workoutName: String
    let durationSeconds: Int
    let setCount: Int
    /// The session's completed sets by movement, for the "Muscles worked" diagram.
    var work: [MusclesWorked.Work] = []
    /// Badge tiers the session's logs newly earned.
    var badges: [EarnedBadge] = []
    /// Volume, sets against the plan and volume by exercise.
    var summary: SessionSummary? = nil
    /// The workout's root, to compare with its last run; nil for a free-form
    /// or combined session, which have no single last run.
    var workoutRootID: String? = nil
    /// The logs this session saved, so the last run is never this one.
    var savedLogIDs: Set<String> = []
    /// The exercises personal records fell on, for the share card.
    var records: [String] = []
    /// The together session the log was saved from: its
    /// group summary shows above the rest, and the share card names the others.
    var togetherSessionID: UUID? = nil
    var fetchTogetherSummary: @MainActor (UUID) async throws -> TogetherSummary = {
        try await TogetherSources.current.summary($0)
    }
    var fetchRecentLogs: (String) async throws -> [WorkoutLogSummary] = {
        try await APIClient.shared.fetchWorkoutLogs(workoutRootID: $0, limit: 2)
    }
    var onDone: () -> Void

    @AppStorage("weightUnit") private var weightUnit = "lb"
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @AppStorage(MuscleMapView.Gender.storageKey) private var bodyGender: MuscleMapView.Gender = .male
    @State private var intensities: [String: Double] = [:]
    @State private var comparison: SessionComparison?
    @State private var groupSummary: TogetherSummary?
    @State private var shareImage: UIImage?
    /// The card and its link, once Share has made the post behind the link.
    @State private var shareSheetItems: ShareSheetItems?
    @State private var isPreparingShare = false
    /// 'Share to Followers'; for everyone, like the rest of social.
    @StateObject private var share = WorkoutShareModel()
    @EnvironmentObject private var userSession: UserSession
    @Environment(\.colorScheme) private var colorScheme
    /// This session ended the first workout tour, so the closing line shows.
    @State private var closesTour = false

    var body: some View {
        // Scrolls so the badge row and diagram never push Done off a small
        // screen or out at large text sizes; centred when it all fits.
        GeometryReader { geo in
            ScrollView {
                VStack(spacing: 24) {
                    Spacer(minLength: 0)

                    if let groupSummary {
                        groupSummaryCard(groupSummary)
                    }

                    Image(systemName: "checkmark.seal.fill")
                        .resizable()
                        .scaledToFit()
                        .frame(width: 80, height: 80)
                        .foregroundStyle(Color.Theme.success)

                    VStack(spacing: 8) {
                        Text("Workout Complete!")
                            .font(.title.bold())
                        Text(workoutName)
                            .font(.title3)
                            .foregroundStyle(.secondary)
                    }

                    ViewThatFits(in: .horizontal) {
                        HStack(spacing: 32) { stats }
                        VStack(spacing: 12) { stats }
                    }
                    .padding()
                    .cardStyle()

                    if closesTour {
                        closingLine
                    }

                    if !savedLogIDs.isEmpty {
                        shareCard
                    }

                    if let comparison {
                        comparisonCard(comparison)
                    }

                    if let summary, !summary.exercises.isEmpty {
                        exerciseVolumeCard(summary.exercises)
                    }

                    if !badges.isEmpty {
                        VStack(spacing: 8) {
                            Text("Earned Today")
                                .font(.headline)
                                .accessibilityAddTraits(.isHeader)
                            ViewThatFits(in: .horizontal) {
                                badgeRow
                                ScrollView(.horizontal, showsIndicators: false) {
                                    badgeRow
                                }
                                .scrollClipDisabled()
                            }
                        }
                    }

                    let musclesWorked = MuscleMapView(intensities: intensities, gender: bodyGender)
                    if !musclesWorked.isHidden {
                        VStack(spacing: 8) {
                            Text("Muscles Worked")
                                .font(.headline)
                            musclesWorked
                                .frame(maxHeight: 220)
                                .accessibilityHidden(true)
                        }
                    }

                    Spacer(minLength: 0)
                }
                .padding()
                .frame(minHeight: geo.size.height)
            }
            .scrollBounceBehavior(.basedOnSize)
        }
        .safeAreaInset(edge: .bottom) {
            HStack(spacing: 12) {
                if let shareImage {
                    Button {
                        presentShareSheet(shareImage)
                    } label: {
                        if isPreparingShare {
                            ProgressView()
                        } else {
                            Label("Share", systemImage: "square.and.arrow.up")
                        }
                    }
                    .buttonStyle(.bordered)
                    .disabled(isPreparingShare || share.isPosting)
                    .accessibilityIdentifier("shareSummaryButton")
                }
                Button {
                    finish()
                } label: {
                    if share.isPosting {
                        ProgressView()
                    } else {
                        Text("Done")
                    }
                }
                .buttonStyle(.borderedProminent)
                .disabled(share.isPosting)
                .accessibilityLabel("Done")
            }
            .controlSize(.large)
            .padding()
            .frame(maxWidth: .infinity)
            .background(.bar)
        }
        .navigationBarBackButtonHidden(true)
        .sheet(item: $shareSheetItems) { ActivityShareSheet(items: $0) }
        .onAppear {
            share.applyDefault(userSession.profile?.shareWorkoutsByDefault ?? false)
            if FirstWorkoutTour.runs(), let userID = userSession.profile?.id,
               FirstWorkoutTour.finishSession(for: userID) {
                closesTour = true
            }
            // The badges are fixed when the screen appears, so this fires once.
            if !badges.isEmpty { UINotificationFeedbackGenerator().notificationOccurred(.success) }
        }
        .task { await loadComparison() }
        .task {
            let ids = Set(work.compactMap(\.movementId))
            let movements = await MovementCache.shared.movements(ids: ids)
            intensities = MusclesWorked.intensities(work, movements: movements)
            renderShareCard()
        }
        .onChange(of: colorScheme) { _, _ in renderShareCard() }
        .task(id: togetherSessionID) { await loadGroupSummary() }
        .onChange(of: groupSummary) { _, _ in renderShareCard() }
    }

    /// The first workout tour's last word: where the session went.
    private var closingLine: some View {
        Label {
            Text("That's your first workout. It's saved in Train → History, and your trends build in Progress.")
                .fixedSize(horizontal: false, vertical: true)
        } icon: {
            Image(systemName: "flag.checkered")
                .foregroundStyle(Color.Theme.accent)
        }
        .font(.subheadline)
        .padding()
        .frame(maxWidth: .infinity, alignment: .leading)
        .cardStyle()
        .accessibilityElement(children: .combine)
        .accessibilityIdentifier("firstWorkoutClosingLine")
    }

    /// Reads the group summary, and again every five seconds while someone
    /// is still to save their log, for up to two minutes. A failed read
    /// leaves the card out.
    private func loadGroupSummary() async {
        guard let togetherSessionID else { return }
        for _ in 0..<24 {
            if let summary = try? await fetchTogetherSummary(togetherSessionID) { groupSummary = summary }
            guard groupSummary?.isWaiting == true else { return }
            try? await Task.sleep(for: .seconds(5))
            if Task.isCancelled { return }
        }
    }

    /// Everyone's session: duration, volume, sets and records.
    private func groupSummaryCard(_ summary: TogetherSummary) -> some View {
        VStack(alignment: .leading, spacing: 12) {
            Label("Trained Together", systemImage: "person.2.fill")
                .font(.headline)
                .accessibilityAddTraits(.isHeader)
            ForEach(summary.participants) { entry in
                HStack(spacing: 12) {
                    ProfileAvatarView(userID: entry.user.id, version: entry.user.avatarUpdatedAt, size: .listRow)
                    VStack(alignment: .leading, spacing: 2) {
                        Text(entry.id == userSession.profile?.id ? "You" : entry.user.name)
                            .font(.subheadline.weight(.semibold))
                        Text(entry.detail(weightUnit: weightUnit))
                            .font(.footnote.monospacedDigit())
                            .foregroundStyle(.secondary)
                    }
                    Spacer(minLength: 0)
                }
                .accessibilityElement(children: .combine)
                .accessibilityIdentifier("groupSummary-\(entry.id.uuidString.lowercased())")
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding()
        .cardStyle()
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("groupSummary")
    }

    /// Done posts the session to followers first when sharing is on, and
    /// stays on this screen with the reason if that fails.
    private func finish() {
        Task {
            if await share.finish(logIDs: savedLogIDs.sorted()) { onDone() }
        }
    }

    /// Shares the card with the session's link: the
    /// post behind the link is made first — to followers when Share to
    /// Followers is on, else privately. Without the post the card goes alone.
    private func presentShareSheet(_ image: UIImage) {
        Task {
            var link: URL?
            if let logID = savedLogIDs.sorted().first {
                isPreparingShare = true
                if let post = await share.linkPost(logID: logID) {
                    link = PostLink.url(for: post.id)
                }
                isPreparingShare = false
            }
            shareSheetItems = ShareSheetItems(image: image, link: link)
        }
    }

    private var shareCard: some View {
        VStack(alignment: .leading, spacing: 10) {
            Toggle(isOn: $share.isOn) {
                Label("Share to Followers", systemImage: "person.2")
            }
            .accessibilityIdentifier("shareToFollowersToggle")
            if share.isOn {
                TextField("Add a caption (optional)", text: $share.caption, axis: .vertical)
                    .lineLimit(1...4)
                    .textFieldStyle(.roundedBorder)
                    .accessibilityIdentifier("shareCaptionField")
            }
            if let failure = share.failure {
                Text(failure)
                    .font(.footnote)
                    .foregroundStyle(Color.Theme.danger)
                    .accessibilityIdentifier("shareError")
            }
        }
        .padding()
        .cardStyle()
    }

    @ViewBuilder private var stats: some View {
        statView(value: formatTime(durationSeconds), label: "Duration")
        statView(value: summary?.setsLabel ?? "\(setCount)", label: "Sets")
        if let summary, summary.volume > 0 {
            statView(value: SessionSummary.volumeLabel(summary.volume, unit: weightUnit), label: "Volume")
        }
    }

    /// This run against the workout's last one; hidden on a first run.
    private func comparisonCard(_ comparison: SessionComparison) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            Text(comparisonTitle(comparison.previous))
                .font(.headline)
                .accessibilityAddTraits(.isHeader)
            if let volume = comparison.volume {
                deltaRow("Volume", delta: volume, label: volume.volumeLabel(unit: weightUnit))
            }
            deltaRow("Duration", delta: comparison.duration, label: comparison.duration.durationLabel)
            deltaRow("Sets", delta: comparison.sets, label: comparison.sets.setsLabel)
        }
        .padding()
        .frame(maxWidth: .infinity, alignment: .leading)
        .cardStyle()
        .accessibilityIdentifier("lastRunComparison")
    }

    private func comparisonTitle(_ previous: WorkoutLogSummary) -> String {
        guard let date = previous.parsedDate else { return "Since Last Time" }
        return "Since \(date.formatted(.dateTime.month(.abbreviated).day()))"
    }

    private func deltaRow(_ title: String, delta: SessionComparison.Delta, label: String) -> some View {
        HStack {
            Text(title)
            Spacer()
            Text(label)
                .monospacedDigit()
            Image(systemName: Self.arrow(for: delta.direction))
                .foregroundStyle(.secondary)
                .frame(width: 20)
        }
        .font(.subheadline)
        // The label's sign says which way; the arrow repeats it for the eye.
        .accessibilityElement(children: .ignore)
        .accessibilityLabel("\(title), \(label)")
    }

    static func arrow(for direction: SessionComparison.Delta.Direction) -> String {
        switch direction {
        case .up: return "arrow.up"
        case .down: return "arrow.down"
        case .same: return "equal"
        }
    }

    private func exerciseVolumeCard(_ exercises: [SessionSummary.ExerciseVolume]) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            Text("Volume by Exercise")
                .font(.headline)
                .accessibilityAddTraits(.isHeader)
            ForEach(exercises) { exercise in
                HStack(alignment: .firstTextBaseline) {
                    Text(exercise.name)
                    Spacer()
                    Text(SessionSummary.volumeLabel(exercise.volume, unit: weightUnit))
                        .monospacedDigit()
                        .foregroundStyle(.secondary)
                }
                .font(.subheadline)
                .accessibilityElement(children: .combine)
            }
        }
        .padding()
        .frame(maxWidth: .infinity, alignment: .leading)
        .cardStyle()
    }

    /// Hidden on a first run, and when the last run can't be loaded.
    private func loadComparison() async {
        guard let summary, let workoutRootID, !workoutRootID.isEmpty,
              let logs = try? await fetchRecentLogs(workoutRootID) else { return }
        comparison = SessionComparison(
            volume: summary.volume,
            durationSeconds: durationSeconds,
            sets: summary.setsLogged,
            previous: SessionComparison.previousRun(in: logs, excluding: savedLogIDs),
            weightUnit: weightUnit
        )
    }

    /// Drawn once the muscle map's intensities are in, and again if the
    /// appearance changes, so the shared card matches the screen.
    private func renderShareCard() {
        let card = WorkoutShareCard(
            firstName: WorkoutShareCard.firstName(from: userSession.profile?.name),
            workoutName: workoutName,
            date: Date(),
            durationSeconds: durationSeconds,
            volumeLabel: summary.flatMap { $0.volume > 0 ? SessionSummary.volumeLabel($0.volume, unit: weightUnit) : nil },
            records: records,
            intensities: intensities,
            gender: bodyGender,
            partners: groupSummary?.partnerNames(excluding: userSession.profile?.id) ?? []
        )
        shareImage = WorkoutShareCard.render(card, colorScheme: colorScheme)
    }

    private var badgeRow: some View {
        HStack(spacing: 12) {
            ForEach(Array(badges.enumerated()), id: \.element.id) { index, badge in
                BadgeReveal(delay: Celebration.badgeRevealDelay(index: index, reduceMotion: reduceMotion)) {
                    BadgeTile(badge: badge, weightUnit: weightUnit)
                }
            }
        }
    }

    private func statView(value: String, label: String) -> some View {
        VStack(spacing: 4) {
            Text(value)
                .font(.title2.bold().monospacedDigit())
            Text(label)
                .font(.caption)
                .foregroundStyle(.secondary)
        }
    }

    private func formatTime(_ seconds: Int) -> String {
        let h = seconds / 3600
        let m = (seconds % 3600) / 60
        let s = seconds % 60
        if h > 0 { return String(format: "%d:%02d:%02d", h, m, s) }
        return String(format: "%d:%02d", m, s)
    }
}
