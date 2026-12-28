import SwiftUI
import AuthKit

struct ProgressionEnrollmentView: View {
    let progression: Progression
    @State var enrollment: ProgressionEnrollment
    var onDeleted: ((String) -> Void)?

    @Environment(\.dismiss) private var dismiss
    @EnvironmentObject private var userSession: UserSession
    @State private var scheduledWorkouts: [ScheduledWorkout] = []
    @State private var showDeleteConfirm = false
    @State private var isDeleting = false
    @State private var deleteError: Error?
    @State private var scheduleWeekTarget: ScheduleWeekTarget? = nil
    @State private var reportContext: ContentReportContext?

    private struct ScheduleWeekTarget: Identifiable {
        let id: Int // weekNumber
    }

    var body: some View {
        List {
            if showReminderBanner {
                reminderBanner
            }
            enrollmentSection
            weeksSection
            unenrollSection
        }
        .listStyle(.insetGrouped)
        .navigationTitle(progression.name)
        .bugReportToolbarItem()
        .navigationBarTitleDisplayMode(.inline)
        .task {
            await loadSchedule()
            await loadReportContext()
        }
        .toolbar {
            if let reportContext {
                ToolbarItem(placement: .topBarTrailing) {
                    ContentReportAction(context: reportContext)
                }
            }
        }
        .sheet(item: $scheduleWeekTarget) { target in
            ScheduleWeekSheet(
                progression: progression,
                enrollment: enrollment,
                weekNumber: target.id,
                onScheduled: { result in
                    scheduledWorkouts.removeAll { $0.weekNumber == target.id }
                    scheduledWorkouts.append(contentsOf: result.scheduledWorkouts)
                    enrollment = result.enrollment
                }
            )
        }
        .confirmationDialog(
            "Leave \"\(progression.name)\"?",
            isPresented: $showDeleteConfirm,
            titleVisibility: .visible
        ) {
            Button("Leave Program", role: .destructive) { unenroll() }
        } message: {
            Text("Your enrollment and progress will be removed.")
        }
        .errorAlert("Couldn't Leave Program", error: $deleteError)
    }

    // MARK: - Week Status

    private enum WeekStatus {
        case completed   // all scheduled workout dates are in the past
        case scheduled   // at least one scheduled workout is today or upcoming
        case unscheduled // no scheduled workouts for this week
    }

    private func weekStatus(_ weekNumber: Int) -> WeekStatus {
        let weekWorkouts = scheduledWorkouts.filter { $0.weekNumber == weekNumber }
        guard !weekWorkouts.isEmpty else { return .unscheduled }
        let today = Calendar.current.startOfDay(for: Date())
        let allPast = weekWorkouts.allSatisfy { sw in
            guard let d = sw.parsedDate else { return true }
            return Calendar.current.startOfDay(for: d) < today
        }
        return allPast ? .completed : .scheduled
    }

    private var showReminderBanner: Bool {
        let lsw = enrollment.lastScheduledWeek
        guard lsw > 0, lsw < progression.totalWeeks else { return false }
        return weekStatus(lsw) == .completed
    }

    private func loadReportContext() async {
        guard let coachID = enrollment.assignedByUserId,
              let currentUserID = userSession.profile?.id else { return }
        let relationships = (try? await APIClient.shared.fetchCoachClientRelationships()) ?? []
        guard let relationship = relationships.first(where: {
            $0.isActive && $0.coachUserId == coachID && $0.clientUUID == currentUserID
        }) else { return }
        reportContext = ContentReportContext(
            reportedUserId: coachID,
            relationshipId: relationship.id,
            contentType: "progression",
            contentId: progression.id,
            userName: relationship.coachName.isEmpty ? "Coach" : relationship.coachName
        )
    }

    // MARK: - Sections

    private var reminderBanner: some View {
        Section {
            HStack(spacing: 12) {
                Image(systemName: "bell.badge.fill")
                    .foregroundStyle(Color.Theme.warning)
                    .font(.title3)
                VStack(alignment: .leading, spacing: 2) {
                    Text("Week \(enrollment.lastScheduledWeek) Complete!")
                        .font(.subheadline.bold())
                    Text("Schedule Week \(enrollment.lastScheduledWeek + 1) to keep your momentum.")
                        .font(.caption)
                        .foregroundStyle(.secondary)
                }
            }
            .padding(.vertical, 4)
        }
    }

    private var enrollmentSection: some View {
        Section("Enrollment") {
            LabeledContent("Status") {
                Text(enrollment.status.capitalized)
                    .foregroundStyle(enrollment.isActive ? Color.Theme.success : .secondary)
            }
            LabeledContent("Started", value: enrollment.formattedStartDate)
            LabeledContent("Duration", value: "\(progression.totalWeeks) weeks · \(progression.workoutsPerWeek)×/week")
            if let goal = progression.goal, !goal.isEmpty {
                VStack(alignment: .leading, spacing: 2) {
                    Text("Goal").font(.caption).foregroundStyle(.secondary)
                    Text(goal)
                }
            }
        }
    }

    @ViewBuilder
    private var weeksSection: some View {
        let total = max(1, progression.totalWeeks)
        Section("Program Weeks") {
            ForEach(1...total, id: \.self) { weekNumber in
                weekRow(weekNumber)
            }
        }
    }

    private func weekRow(_ weekNumber: Int) -> some View {
        let entries = progression.entriesForWeek(weekNumber)
        let status = weekStatus(weekNumber)
        return HStack {
            VStack(alignment: .leading, spacing: 2) {
                Text("Week \(weekNumber)")
                    .font(.body)
                Text("\(entries.count) workout\(entries.count == 1 ? "" : "s")")
                    .font(.caption)
                    .foregroundStyle(.secondary)
            }
            Spacer()
            statusBadge(for: status)
        }
        .contentShape(Rectangle())
        .padding(.vertical, 2)
        .onTapGesture { scheduleWeekTarget = ScheduleWeekTarget(id: weekNumber) }
    }

    @ViewBuilder
    private func statusBadge(for status: WeekStatus) -> some View {
        switch status {
        case .completed:
            Label("Done", systemImage: "checkmark.circle.fill")
                .font(.caption)
                .foregroundStyle(Color.Theme.success)
                .labelStyle(.titleAndIcon)
        case .scheduled:
            Label("Scheduled", systemImage: "calendar")
                .font(.caption)
                .foregroundStyle(Color.Theme.accent)
                .labelStyle(.titleAndIcon)
        case .unscheduled:
            Text("Not scheduled")
                .font(.caption2)
                .foregroundStyle(.tertiary)
        }
    }

    private var unenrollSection: some View {
        Section {
            Button(role: .destructive) {
                showDeleteConfirm = true
            } label: {
                Label("Leave Program", systemImage: "xmark.circle")
            }
            .disabled(isDeleting)
        }
    }

    // MARK: - Actions

    private func loadSchedule() async {
        scheduledWorkouts = (try? await APIClient.shared.fetchEnrollmentScheduledWorkouts(enrollmentId: enrollment.id)) ?? []
    }

    private func unenroll() {
        isDeleting = true
        Task {
            deleteError = await ItemDeletion.run {
                try await APIClient.shared.deleteProgressionEnrollment(id: enrollment.id)
            } onDeleted: {
                onDeleted?(enrollment.id)
                dismiss()
            }
            if deleteError != nil { isDeleting = false }
        }
    }
}
