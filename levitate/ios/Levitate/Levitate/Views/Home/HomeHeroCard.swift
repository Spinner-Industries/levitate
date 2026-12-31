import SwiftUI

/// The card at the top of Home, about today's workout.
struct HomeHeroCard<Content: View>: View {
    private let style: CardStyle
    private let content: Content

    init(style: CardStyle = .standard, @ViewBuilder content: () -> Content) {
        self.style = style
        self.content = content()
    }

    var body: some View {
        VStack(alignment: .leading, spacing: Theme.Spacing.medium) {
            content
        }
        .padding(Theme.Spacing.large)
        .frame(maxWidth: .infinity, alignment: .leading)
        .cardStyle(style, radius: Theme.Radius.large)
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("homeHeroCard")
    }
}

/// The hero with nothing to start: one line saying why.
struct HomeHeroNote: View {
    let text: String
    let systemImage: String
    let tint: Color

    var body: some View {
        HomeHeroCard {
            HStack(spacing: Theme.Spacing.medium) {
                Image(systemName: systemImage)
                    .font(.title3)
                    .foregroundStyle(tint)
                    .accessibilityHidden(true)
                Text(text)
                    .font(.headline)
            }
        }
    }
}

/// The hero for a workout to do today: its name, which opens it, a one-line
/// summary, and a full-width Start.
struct TodayHeroCard: View {
    let item: HomeToday.Item
    /// "6 exercises · about 45 min"; nil until the plan's summary loads.
    let summary: String?
    let isStarting: Bool
    /// Picking workouts to combine: the name picks this one, and nothing starts.
    let isSelecting: Bool
    /// Opens the workout; nil when a pinned item has none behind it.
    let onOpen: (() -> Void)?
    /// Starts in the remembered mode (nil), or in a mode picked from the menu.
    let onStart: (WorkoutDetailView.StartChoice?) -> Void
    /// Skips a pinned workout for today; nil for a scheduled one.
    let onSkip: (() -> Void)?

    var body: some View {
        HomeHeroCard(style: .emphasised()) {
            HStack {
                Text("Today")
                    .font(.subheadline.weight(.semibold))
                    .foregroundStyle(Color.Theme.accent)
                    .accessibilityAddTraits(.isHeader)
                Spacer()
                if scheduled?.flagReason != nil {
                    Image(systemName: "flag.fill")
                        .font(.caption)
                        .foregroundStyle(Color.Theme.warning)
                        .accessibilityLabel("Reported")
                        .accessibilityIdentifier("scheduledFlagIndicator")
                }
            }
            if let onOpen {
                Button(action: onOpen) { details }
                    .buttonStyle(.plain)
            } else {
                details
            }
            if onOpen != nil {
                StartWorkoutButton(workoutName: name, isStarting: isStarting, choices: choices,
                                   fillsWidth: true, onStart: onStart)
                    .controlSize(.large)
                    .disabled(isSelecting)
            }
            if let onSkip {
                Button("Skip", action: onSkip)
                    .font(.subheadline)
                    .buttonStyle(.bordered)
                    .disabled(isSelecting)
                    .accessibilityLabel("Skip \(name) today")
            }
        }
    }

    private var details: some View {
        HStack(spacing: Theme.Spacing.medium) {
            VStack(alignment: .leading, spacing: Theme.Spacing.xSmall) {
                Text(name)
                    .font(.title2.bold())
                    .foregroundStyle(.primary)
                    .multilineTextAlignment(.leading)
                if let summary {
                    Text(summary)
                        .font(.subheadline)
                        .foregroundStyle(.secondary)
                }
                if let planned {
                    Text(planned)
                        .font(.caption.weight(.medium))
                        .foregroundStyle(.secondary)
                }
                if let scheduled, scheduled.isAssignedByCoach {
                    CoachAssignedBadge(coachName: scheduled.coachName)
                }
                if let notes = scheduled?.notes, !notes.isEmpty {
                    Text(notes)
                        .font(.caption)
                        .foregroundStyle(.secondary)
                        .multilineTextAlignment(.leading)
                        .lineLimit(2)
                }
            }
            Spacer(minLength: 0)
            if onOpen != nil && !isSelecting {
                Image(systemName: "chevron.right")
                    .font(.caption)
                    .foregroundStyle(.tertiary)
                    .accessibilityHidden(true)
            }
        }
        .contentShape(Rectangle())
    }

    private var scheduled: ScheduledWorkout? {
        if case .scheduled(let workout) = item { return workout }
        return nil
    }

    private var name: String {
        let name: String
        switch item {
        case .scheduled(let workout): name = workout.workoutName
        case .pinned(let item): name = item.workoutName
        }
        return name.isEmpty ? "Workout" : name
    }

    /// Its start time and place in a program ("7:30 AM · Week 1, Day 2"), or
    /// that it comes from the weekly plan.
    private var planned: String? {
        guard let scheduled else { return "Weekly plan" }
        var parts: [String] = []
        if let time = scheduled.startTimeText { parts.append(time) }
        if let week = scheduled.weekNumber, let day = scheduled.dayInWeek { parts.append("Week \(week), Day \(day)") }
        return parts.isEmpty ? nil : parts.joined(separator: " · ")
    }

    /// Combine starts from a scheduled day; a pinned workout offers it on its
    /// own screen.
    private var choices: [WorkoutDetailView.StartChoice] {
        scheduled == nil ? [.youLead, .appLeads] : WorkoutDetailView.StartChoice.allCases
    }
}
