import SwiftUI
import UIKit

/// What each welcome card says, and how its picture is described to VoiceOver.
extension OnboardingModel.WelcomeCard {
    var title: String {
        switch self {
        case .workouts: return "Build your workouts"
        case .scheduling: return "Plan your week"
        case .progressions: return "Follow a program"
        }
    }

    var sentence: String {
        switch self {
        case .workouts:
            return "Group exercises into sections, supersets and choices, then train at your own pace in You Lead or one step at a time in App Leads."
        case .scheduling:
            return "Put workouts on This Week or a day on the calendar, and Home shows what is on today."
        case .progressions:
            return "Start a multi-week program from the Library or write your own, and put it on your calendar a week at a time."
        }
    }

    var pictureLabel: String {
        switch self {
        case .workouts:
            return "Example: a workout with a warm-up, a superset of two exercises and a choice between two"
        case .scheduling:
            return "Example: a week on the calendar, with today's workout and one later in the week"
        case .progressions:
            return "Example: a four-week program, with week 1 on the calendar"
        }
    }

    var identifier: String {
        switch self {
        case .workouts: return "welcomeCard-workouts"
        case .scheduling: return "welcomeCard-scheduling"
        case .progressions: return "welcomeCard-progressions"
        }
    }
}

/// A welcome card's picture: a few of the app's own rows drawn with fixed
/// sample content. It shows and does nothing: it is drawn into an image, so
/// it takes no taps and none of the rows inside is an element VoiceOver or a
/// UI test can reach (hiding or merging them still leaves rows in the tree UI
/// tests query). VoiceOver reads it as one described image.
struct WelcomeCardPicture: View {
    let card: OnboardingModel.WelcomeCard

    @Environment(\.colorScheme) private var colorScheme
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    @Environment(\.displayScale) private var displayScale
    @State private var width: CGFloat = 0

    var body: some View {
        Group {
            if let image = drawing(width: width) {
                // The image is the element itself: wrapping it in another
                // (`accessibilityElement`) leaves it a child UI tests see.
                Image(uiImage: image)
                    .accessibilityLabel(card.pictureLabel)
                    .accessibilityAddTraits(.isImage)
                    .accessibilityIdentifier("\(card.identifier)-picture")
            } else {
                Color.clear
                    .frame(height: 1)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .onGeometryChange(for: CGFloat.self) { $0.size.width } action: { width = $0 }
        .allowsHitTesting(false)
    }

    private func drawing(width: CGFloat) -> UIImage? {
        guard width > 0 else { return nil }
        let view = picture
            .frame(width: width, alignment: .leading)
            // The label describes the picture, so its text need not grow
            // past what fits.
            .environment(\.dynamicTypeSize, min(dynamicTypeSize, .xxxLarge))
            // The renderer has no environment of its own: without this the
            // theme colours resolve light in dark mode.
            .environment(\.colorScheme, colorScheme)
        let renderer = ImageRenderer(content: view)
        renderer.proposedSize = ProposedViewSize(width: width, height: nil)
        renderer.scale = displayScale
        return renderer.uiImage
    }

    @ViewBuilder
    private var picture: some View {
        switch card {
        case .workouts: WelcomeWorkoutPicture()
        case .scheduling: WelcomeSchedulingPicture()
        case .progressions: WelcomeProgressionPicture()
        }
    }
}

// MARK: - Workouts

/// Part of a workout: a warm-up, then a self-paced main section with a
/// superset and a "choose one" group.
private struct WelcomeWorkoutPicture: View {
    var body: some View {
        VStack(alignment: .leading, spacing: Theme.Spacing.small) {
            SectionBadge(section: "warmup", name: "Warm-up")
            WelcomeSampleExercise(exercise: WelcomeSample.warmUp)
            HStack(spacing: Theme.Spacing.small) {
                SectionBadge(section: "main", name: "Main")
                SectionSessionModeChip(mode: WorkoutSection.selfPaced)
            }
            .padding(.top, Theme.Spacing.xSmall)
            WelcomeSampleGroup(group: WelcomeSample.superset)
            WelcomeSampleGroup(group: WelcomeSample.choice)
        }
        .padding(Theme.Spacing.medium)
        .frame(maxWidth: .infinity, alignment: .leading)
        .cardStyle()
    }
}

/// A superset or choice group as the workout page draws it: the group's
/// symbol and accent name, its rounds capsule, and its exercises on accent bars.
private struct WelcomeSampleGroup: View {
    let group: WelcomeSample.ExerciseGroup

    var body: some View {
        VStack(alignment: .leading, spacing: Theme.Spacing.small) {
            HStack(alignment: .firstTextBaseline) {
                Image(systemName: group.isChoice ? "checklist" : "arrow.triangle.2.circlepath")
                    .font(.caption.bold())
                    .foregroundStyle(Color.Theme.accent)
                Text(group.name)
                    .font(.caption.bold())
                    .foregroundStyle(Color.Theme.accent)
                if group.rounds > 1 {
                    PillBadge(text: "\(group.rounds) rounds", color: Color.Theme.accent)
                }
            }
            ForEach(group.exercises, id: \.name) { exercise in
                HStack(spacing: Theme.Spacing.small) {
                    RoundedRectangle(cornerRadius: 2)
                        .fill(Color.Theme.accent)
                        .frame(width: 3)
                    WelcomeSampleExercise(exercise: exercise)
                }
                .fixedSize(horizontal: false, vertical: true)
            }
        }
        .padding(Theme.Spacing.small)
        .frame(maxWidth: .infinity, alignment: .leading)
        .cardStyle(.emphasised(), radius: Theme.Radius.small)
    }
}

private struct WelcomeSampleExercise: View {
    let exercise: WelcomeSample.Exercise

    var body: some View {
        VStack(alignment: .leading, spacing: 2) {
            Text(exercise.name)
                .font(.subheadline.weight(.semibold))
            Text(exercise.detail)
                .font(.caption)
                .foregroundStyle(.secondary)
        }
    }
}

// MARK: - Scheduling

/// One week of the calendar with its dots, today's workout, and one later in
/// the week.
private struct WelcomeSchedulingPicture: View {
    var body: some View {
        VStack(alignment: .leading, spacing: Theme.Spacing.medium) {
            HStack(spacing: 0) {
                ForEach(WelcomeSample.week, id: \.number) { day in
                    VStack(spacing: 2) {
                        Text(day.weekday)
                            .font(.caption2)
                            .foregroundStyle(.secondary)
                        CalendarDayNumber(day: day.number, isSelected: false,
                                          isToday: day.number == WelcomeSample.today, dimmed: false)
                        HStack(spacing: 2) {
                            ForEach(Array(day.dots.enumerated()), id: \.offset) { _, dot in
                                Circle()
                                    .fill(dot.color)
                                    .frame(width: 5, height: 5)
                            }
                        }
                        .frame(height: 6)
                    }
                    .frame(maxWidth: .infinity)
                }
            }
            SectionHeader("Today", systemImage: "calendar.day.timeline.left")
            TodayWorkoutRow(scheduledWorkout: WelcomeSample.todaysWorkout, onNavigate: {})
            SectionHeader("This Week", systemImage: "checklist")
            TodayWorkoutRow(scheduledWorkout: WelcomeSample.laterWorkout, onNavigate: {},
                            dayLabel: WelcomeSample.laterDayLabel)
        }
        .padding(Theme.Spacing.medium)
        .frame(maxWidth: .infinity, alignment: .leading)
        .cardStyle()
    }
}

// MARK: - Progressions

/// A program as the Library lists it, above its weeks with the first on the
/// calendar.
private struct WelcomeProgressionPicture: View {
    var body: some View {
        VStack(alignment: .leading, spacing: Theme.Spacing.small) {
            ProgressionMarketRow(progression: WelcomeSample.progression)
                .padding(Theme.Spacing.medium)
                .cardStyle()
            ForEach(1...WelcomeSample.progression.totalWeeks, id: \.self) { week in
                HStack {
                    Text("Week \(week)")
                        .font(.subheadline)
                    Spacer()
                    if week == 1 {
                        Label("On calendar", systemImage: "calendar")
                            .font(.caption.weight(.medium))
                            .foregroundStyle(Color.Theme.accent)
                    }
                }
                .padding(.horizontal, Theme.Spacing.medium)
                .padding(.vertical, Theme.Spacing.small)
                .cardStyle(week == 1 ? CardStyle.emphasised() : .standard, radius: Theme.Radius.small)
            }
        }
    }
}

// MARK: - Sample content

/// The pictures' fixed content: no network and nothing from the account.
private enum WelcomeSample {
    struct Exercise {
        let name: String
        let detail: String
    }

    struct ExerciseGroup {
        let name: String
        let isChoice: Bool
        let rounds: Int
        let exercises: [Exercise]
    }

    struct Day {
        let weekday: String
        let number: Int
        let dots: [CalendarDayDot]
    }

    static let warmUp = Exercise(name: "Jumping Jacks", detail: "1 × 60 s")

    static let superset = ExerciseGroup(name: "Superset A", isChoice: false, rounds: 3, exercises: [
        Exercise(name: "Bench Press", detail: "3 × 8"),
        Exercise(name: "Bent-Over Row", detail: "3 × 10"),
    ])

    static let choice = ExerciseGroup(name: "Choose one", isChoice: true, rounds: 1, exercises: [
        Exercise(name: "Back Squat", detail: "3 × 5"),
        Exercise(name: "Leg Press", detail: "3 × 12"),
    ])

    /// Monday 2 to Sunday 8 March 2026, with today the Wednesday.
    static let today = 4
    static let week: [Day] = [
        Day(weekday: "M", number: 2, dots: [.done]),
        Day(weekday: "T", number: 3, dots: []),
        Day(weekday: "W", number: 4, dots: [.todo]),
        Day(weekday: "T", number: 5, dots: [.todo]),
        Day(weekday: "F", number: 6, dots: []),
        Day(weekday: "S", number: 7, dots: [.todo]),
        Day(weekday: "S", number: 8, dots: []),
    ]

    static let todaysWorkout = scheduled(id: "welcome-today", name: "Full Body A", date: "2026-03-04")
    static let laterWorkout = scheduled(id: "welcome-later", name: "Full Body B", date: "2026-03-05")
    static let laterDayLabel = "Thu, Mar 5"

    static let progression = Progression(
        id: "welcome-progression", rootId: "welcome-progression", version: 1,
        name: "Strength Basics", description: nil, goal: nil,
        category: "full body", difficulty: "beginner", totalWeeks: 4, workoutsPerWeek: 3,
        source: "marketplace", structure: "{}", icon: nil, isMarketplace: true,
        createdAt: "2026-01-01T00:00:00Z", updatedAt: "2026-01-01T00:00:00Z"
    )

    private static func scheduled(id: String, name: String, date: String) -> ScheduledWorkout {
        ScheduledWorkout(
            id: id, workoutId: nil, workoutName: name,
            enrollmentId: nil, weekNumber: nil, dayInWeek: nil, date: "\(date)T00:00:00Z",
            notes: nil, flagReason: nil, flagNote: nil,
            createdAt: "2026-01-01T00:00:00Z", updatedAt: "2026-01-01T00:00:00Z",
            assignedByCoach: nil, coachName: nil, coachUserId: nil, coachClientRelationshipId: nil
        )
    }
}
