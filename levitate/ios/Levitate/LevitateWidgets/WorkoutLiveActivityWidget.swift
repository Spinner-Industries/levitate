import ActivityKit
import Foundation
import SwiftUI
import WidgetKit

/// The active workout on the Lock Screen and in the Dynamic Island (#2351):
/// the exercise, the set, and the running rest counting down.
struct WorkoutLiveActivityWidget: Widget {
    var body: some WidgetConfiguration {
        ActivityConfiguration(for: WorkoutActivityAttributes.self) { context in
            WorkoutLockScreenView(workoutName: context.attributes.workoutName, state: context.state)
        } dynamicIsland: { context in
            DynamicIsland {
                DynamicIslandExpandedRegion(.leading) {
                    Image(systemName: "figure.strengthtraining.traditional")
                        .font(.title2)
                        .foregroundStyle(.orange)
                }
                DynamicIslandExpandedRegion(.trailing) {
                    if let restEndsAt = context.state.restEndsAt {
                        RestCountdownText(endsAt: restEndsAt)
                            .font(.title2.bold())
                            .foregroundStyle(.orange)
                            .frame(maxWidth: 80)
                    }
                }
                DynamicIslandExpandedRegion(.center) {
                    Text(context.state.exerciseName)
                        .font(.headline)
                        .lineLimit(1)
                }
                DynamicIslandExpandedRegion(.bottom) {
                    Text(context.state.restEndsAt == nil ? context.state.setLabel : "Rest · next \(context.state.setLabel)")
                        .font(.subheadline)
                        .foregroundStyle(.secondary)
                }
            } compactLeading: {
                Image(systemName: "figure.strengthtraining.traditional")
                    .foregroundStyle(.orange)
            } compactTrailing: {
                if let restEndsAt = context.state.restEndsAt {
                    RestCountdownText(endsAt: restEndsAt)
                        .foregroundStyle(.orange)
                        .frame(maxWidth: 44)
                } else {
                    Text(context.state.compactSetLabel)
                        .monospacedDigit()
                }
            } minimal: {
                if let restEndsAt = context.state.restEndsAt {
                    RestCountdownText(endsAt: restEndsAt)
                        .foregroundStyle(.orange)
                } else {
                    Image(systemName: "figure.strengthtraining.traditional")
                        .foregroundStyle(.orange)
                }
            }
        }
    }
}

private struct WorkoutLockScreenView: View {
    let workoutName: String
    let state: WorkoutActivityAttributes.ContentState

    var body: some View {
        HStack(alignment: .center, spacing: 12) {
            VStack(alignment: .leading, spacing: 2) {
                Text(workoutName)
                    .font(.caption)
                    .foregroundStyle(.secondary)
                    .lineLimit(1)
                Text(state.exerciseName)
                    .font(.headline)
                    .lineLimit(1)
                Text(state.setLabel)
                    .font(.subheadline)
                    .foregroundStyle(.secondary)
            }
            Spacer()
            if let restEndsAt = state.restEndsAt {
                VStack(alignment: .trailing, spacing: 2) {
                    Text("Rest")
                        .font(.caption)
                        .foregroundStyle(.secondary)
                    RestCountdownText(endsAt: restEndsAt)
                        .font(.title.bold())
                        .foregroundStyle(.orange)
                }
            }
        }
        .padding()
    }
}

/// Counts down to the rest's end on its own, so the activity needs no update
/// each second; it stops at 0:00.
private struct RestCountdownText: View {
    let endsAt: Date

    var body: some View {
        let now = Date()
        Text(timerInterval: now...max(now, endsAt), countsDown: true)
            .monospacedDigit()
            .multilineTextAlignment(.trailing)
    }
}
