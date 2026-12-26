import SwiftUI

/// A small pill marking a workout that was assigned by a coach. Shows the coach's
/// name when known, otherwise a generic "Assigned". Used across the schedule
/// surfaces (Today, This Week, Calendar) so assigned workouts read consistently.
struct CoachAssignedBadge: View {
    let coachName: String?

    private var label: String {
        if let name = coachName, !name.isEmpty { return name }
        return "Assigned"
    }

    var body: some View {
        PillBadge(text: label, color: Color.Theme.coach)
            .lineLimit(1)
            .accessibilityLabel(coachName.map { "Assigned by \($0)" } ?? "Assigned by coach")
    }
}
