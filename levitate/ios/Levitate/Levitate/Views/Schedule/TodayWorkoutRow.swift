import SwiftUI

// Displays a single scheduled workout in the Today's Workouts section.
struct TodayWorkoutRow: View {
    let scheduledWorkout: ScheduledWorkout
    let onNavigate: () -> Void
    /// Set on Home's Today rows: a Start button that opens the session in
    /// the remembered mode (nil), or in a mode picked from its long-press menu.
    var onStart: ((WorkoutDetailView.StartChoice?) -> Void)? = nil
    var isStarting = false
    /// Set on Upcoming's This Week rows: the day the workout falls on.
    var dayLabel: String? = nil
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    /// At accessibility sizes the coach badge drops below the name instead of
    /// squeezing it into a mid-word wrap beside it.
    static func stacksBadge(at size: DynamicTypeSize) -> Bool {
        size.isAccessibilitySize
    }

    var body: some View {
        HStack(spacing: 12) {
            row
            // Outside the row's button so it stays its own element.
            if scheduledWorkout.flagReason != nil {
                Image(systemName: "flag.fill")
                    .font(.caption)
                    .foregroundStyle(Color.Theme.warning)
                    .accessibilityLabel("Reported")
                    .accessibilityIdentifier("scheduledFlagIndicator")
            }
            if let onStart {
                StartWorkoutButton(workoutName: displayName, isStarting: isStarting, onStart: onStart)
            }
        }
    }

    private var displayName: String {
        scheduledWorkout.workoutName.isEmpty ? "Workout" : scheduledWorkout.workoutName
    }

    private var row: some View {
        Button { onNavigate() } label: {
            HStack(spacing: 12) {
                RoundedRectangle(cornerRadius: 3)
                    .fill(scheduledWorkout.isCompleted ? Color.Theme.success
                          : scheduledWorkout.isAssignedByCoach ? Color.Theme.coach : Color.Theme.accent)
                    .frame(width: 4)
                    .frame(minHeight: 44)

                VStack(alignment: .leading, spacing: 2) {
                    if Self.stacksBadge(at: dynamicTypeSize) {
                        VStack(alignment: .leading, spacing: 4) {
                            nameAndBadge
                        }
                    } else {
                        HStack(spacing: 6) {
                            nameAndBadge
                        }
                    }
                    if let dayLabel {
                        Text(dayLabel)
                            .font(.caption.weight(.medium))
                            .foregroundStyle(.secondary)
                            .accessibilityIdentifier("scheduledDayLabel")
                    }
                    if let time = scheduledWorkout.startTimeText {
                        Label(time, systemImage: "clock")
                            .font(.caption.weight(.medium))
                            .foregroundStyle(.secondary)
                            .accessibilityLabel("Starts at \(time)")
                            .accessibilityIdentifier("scheduledStartTime")
                    }
                    if let week = scheduledWorkout.weekNumber, let day = scheduledWorkout.dayInWeek {
                        Text("Week \(week), Day \(day)")
                            .font(.caption)
                            .foregroundStyle(.secondary)
                    }
                    if let notes = scheduledWorkout.notes, !notes.isEmpty {
                        Text(notes)
                            .font(.caption)
                            .foregroundStyle(.tertiary)
                            .lineLimit(2)
                    }
                }

                Spacer()

                // The calendar keeps a done workout on its day; say it is done.
                if scheduledWorkout.isCompleted {
                    Image(systemName: "checkmark.circle.fill")
                        .foregroundStyle(Color.Theme.success)
                        .accessibilityLabel("Done")
                        .accessibilityIdentifier("scheduledDoneIndicator")
                }

                if onStart == nil {
                    Image(systemName: "chevron.right")
                        .font(.caption)
                        .foregroundStyle(.tertiary)
                }
            }
            .padding(.vertical, 4)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
    }

    @ViewBuilder
    private var nameAndBadge: some View {
        Text(displayName)
            .font(.body.weight(.semibold))
            .foregroundStyle(.primary)
        if scheduledWorkout.isAssignedByCoach {
            CoachAssignedBadge(coachName: scheduledWorkout.coachName)
        }
    }
}

/// Start on Home, on the hero card and on a Today row: tap starts in the
/// remembered mode (nil); long-press offers the modes.
struct StartWorkoutButton: View {
    let workoutName: String
    var isStarting = false
    var choices = WorkoutDetailView.StartChoice.allCases
    var fillsWidth = false
    let onStart: (WorkoutDetailView.StartChoice?) -> Void

    var body: some View {
        Menu {
            ForEach(choices, id: \.self) { choice in
                Button(choice.title(defaultMode: "")) { onStart(choice) }
            }
        } label: {
            Group {
                if isStarting {
                    ProgressView()
                } else {
                    Label("Start", systemImage: "play.fill")
                        .font(fillsWidth ? .headline : .subheadline.weight(.semibold))
                }
            }
            .frame(maxWidth: fillsWidth ? .infinity : nil)
        } primaryAction: {
            onStart(nil)
        }
        .menuStyle(.button)
        .buttonStyle(.borderedProminent)
        .disabled(isStarting)
        .accessibilityLabel("Start \(workoutName)")
        .accessibilityIdentifier("todayStartButton")
    }
}
