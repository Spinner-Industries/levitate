import SwiftUI

/// The first workout guide's strip at the top of the create flow: the three
/// steps, ticked as they are done, the current step's line of help, and a
/// close button that hides the guide only. Reads the guide and the tour as
/// `@AppStorage`, so a save on another screen ticks it at once.
struct FirstWorkoutGuideStrip: View {
    let userID: UUID
    /// The guided workout on its screens; nil on Add Workout.
    let workoutRootID: String?

    @AppStorage private var storedTour: Data?
    @AppStorage private var storedGuide: Data?
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    init(userID: UUID, workoutRootID: String?) {
        self.userID = userID
        self.workoutRootID = workoutRootID
        _storedTour = AppStorage(FirstWorkoutTour.key(for: userID))
        _storedGuide = AppStorage(FirstWorkoutGuide.key(for: userID))
    }

    var body: some View {
        let guide = FirstWorkoutGuide.guide(from: storedGuide)
        if FirstWorkoutGuide.shows(forRootID: workoutRootID, guide: guide,
                                   tour: FirstWorkoutTour.state(from: storedTour)) {
            strip(guide ?? FirstWorkoutGuide())
        }
    }

    private func strip(_ guide: FirstWorkoutGuide) -> some View {
        let steps = dynamicTypeSize.isAccessibilitySize
            ? AnyLayout(VStackLayout(alignment: .leading, spacing: 6))
            : AnyLayout(HStackLayout(spacing: 12))
        return VStack(alignment: .leading, spacing: 8) {
            HStack(alignment: .firstTextBaseline) {
                Text("Your first workout")
                    .font(.subheadline.bold())
                    .accessibilityAddTraits(.isHeader)
                Spacer()
                Button {
                    FirstWorkoutGuide.close(for: userID)
                } label: {
                    Image(systemName: "xmark")
                        .font(.caption.bold())
                        .foregroundStyle(.secondary)
                        .frame(minWidth: 44, minHeight: 44)
                        .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .accessibilityLabel("Close guide")
                .accessibilityIdentifier("firstWorkoutGuideClose")
            }
            steps {
                ForEach(Array(FirstWorkoutGuide.Step.allCases.enumerated()), id: \.element) { index, step in
                    stepLabel(step, number: index + 1, guide: guide)
                }
            }
            if let current = guide.currentStep {
                Text(current.help)
                    .font(.caption)
                    .foregroundStyle(.secondary)
                    .fixedSize(horizontal: false, vertical: true)
                    .accessibilityIdentifier("firstWorkoutGuideHelp")
            }
        }
        .padding(.horizontal, 12)
        .padding(.bottom, 10)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(.bar)
        .animation(reduceMotion ? nil : .default, value: guide)
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("firstWorkoutGuide")
    }

    private func stepLabel(_ step: FirstWorkoutGuide.Step, number: Int, guide: FirstWorkoutGuide) -> some View {
        let isDone = guide.done.contains(step)
        let isCurrent = guide.currentStep == step
        return Label {
            Text(step.title)
                .font(.caption.weight(isCurrent ? .semibold : .regular))
                .foregroundStyle(isDone || isCurrent ? .primary : .secondary)
                .fixedSize(horizontal: false, vertical: true)
        } icon: {
            Image(systemName: isDone ? "checkmark.circle.fill" : "\(number).circle")
                .foregroundStyle(isDone ? Color.Theme.success : isCurrent ? Color.Theme.accent : .secondary)
        }
        .accessibilityElement(children: .ignore)
        .accessibilityLabel("Step \(number) of \(FirstWorkoutGuide.Step.allCases.count): \(step.title)")
        .accessibilityValue(isDone ? "Done" : isCurrent ? "Current step" : "To do")
        .accessibilityIdentifier("firstWorkoutGuideStep-\(step.rawValue)")
    }
}
