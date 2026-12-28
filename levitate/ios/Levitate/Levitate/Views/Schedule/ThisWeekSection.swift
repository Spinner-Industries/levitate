import SwiftUI
import AuthKit

/// Upcoming's "This Week": the week's scheduled workouts from today on (after
/// today while today's own section is showing them) and the unscheduled
/// queue, each editable in place.
/// A scheduled workout can change day or come off the schedule; an
/// unscheduled one can be given a day, pinned to weekdays (listed under each
/// of those days), set to repeat, or removed; "+" adds one. Home shows the
/// same week, to start workouts from; this is where the
/// week is arranged.
struct ThisWeekSection: View {
    let scheduled: [ScheduledWorkout]
    let queued: [QueuedWorkout]
    /// False while Upcoming's Today section is drawn above, so today's
    /// workouts aren't listed twice.
    var includesToday = true
    /// Called after a change is saved, to reload the schedule.
    let onChanged: () -> Void
    let onOpenScheduled: (ScheduledWorkout) -> Void
    let onOpenQueued: (QueuedWorkout) -> Void

    @State private var showAddSheet = false
    @State private var itemToAssign: QueuedWorkout?
    @State private var itemToEdit: QueuedWorkout?
    @State private var workoutToMove: ScheduledWorkout?
    @State private var workoutToUnschedule: ScheduledWorkout?
    @State private var changeError: Error?

    private var thisWeek: [ScheduledWorkout] {
        includesToday ? ScheduleWeek.fromToday(scheduled) : ScheduleWeek.upcoming(scheduled)
    }

    /// Each remaining day's pinned workouts, shown under that day.
    private var pinnedDays: [PinnedDay] {
        ScheduleWeek.pinnedDays(queued, includesToday: includesToday)
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            HStack {
                SectionHeader(ThisWeekCopy.title, systemImage: "checklist")
                Spacer()
                Button { showAddSheet = true } label: {
                    Image(systemName: "plus")
                }
                .accessibilityLabel("Add to This Week")
                .accessibilityIdentifier("upcomingAddToWeekButton")
            }

            if thisWeek.isEmpty && queued.isEmpty {
                Text(ThisWeekCopy.empty)
                    .font(.subheadline)
                    .foregroundStyle(.secondary)
            }

            ForEach(thisWeek) { workout in
                HStack(spacing: 12) {
                    TodayWorkoutRow(
                        scheduledWorkout: workout,
                        onNavigate: { onOpenScheduled(workout) },
                        dayLabel: ScheduleWeek.dayLabel(workout)
                    )
                    Menu {
                        Button { workoutToMove = workout } label: {
                            Label(ThisWeekCopy.changeDay, systemImage: "calendar")
                        }
                        Button(role: .destructive) { workoutToUnschedule = workout } label: {
                            Label(ThisWeekCopy.unschedule, systemImage: "calendar.badge.minus")
                        }
                    } label: {
                        Image(systemName: "ellipsis.circle")
                            .foregroundStyle(Color.secondary)
                    }
                    .accessibilityLabel("Edit \(workout.workoutName)")
                }
                Divider()
            }

            ForEach(pinnedDays) { day in
                ForEach(day.items) { item in
                    PinnedWorkoutRow(
                        item: item,
                        dayLabel: ScheduleWeek.dayLabel(day),
                        onOpen: item.workoutId == nil ? nil : { onOpenQueued(item) }
                    )
                    Divider()
                }
            }

            if !queued.isEmpty {
                Text(ThisWeekCopy.unscheduledHeader)
                    .font(.subheadline.weight(.semibold))
                    .foregroundStyle(.secondary)
                    .accessibilityIdentifier("upcomingUnscheduledHeader")
                ForEach(queued) { item in
                    QueuedWorkoutRow(
                        item: item,
                        isSelecting: false,
                        onSelect: {},
                        onDelete: { remove(item) },
                        onToggleRepeat: { toggleRepeat(item) },
                        onAssign: { itemToAssign = item },
                        onOpen: item.workoutId == nil ? nil : { onOpenQueued(item) },
                        onEdit: { itemToEdit = item }
                    )
                    if item.id != queued.last?.id {
                        Divider()
                    }
                }
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .sheet(isPresented: $showAddSheet) {
            AddQueuedWorkoutSheet { _ in onChanged() }
        }
        .sheet(item: $itemToAssign) { item in
            AssignDaySheet(item: item) { onChanged() }
        }
        .sheet(item: $itemToEdit) { item in
            QueuedWorkoutEditor(item: item) { _ in onChanged() }
        }
        .sheet(item: $workoutToMove) { workout in
            ChangeDaySheet(workout: workout) { onChanged() }
        }
        // An alert, not a confirmationDialog, which iOS 26 can open as a
        // Cancel-less popover from the menu.
        .alert(
            ThisWeekCopy.unscheduleTitle(workoutToUnschedule),
            isPresented: Binding(get: { workoutToUnschedule != nil }, set: { if !$0 { workoutToUnschedule = nil } }),
            presenting: workoutToUnschedule
        ) { workout in
            Button(ThisWeekCopy.unschedule, role: .destructive) { unschedule(workout) }
            Button("Cancel", role: .cancel) {}
        } message: { workout in
            Text(ThisWeekCopy.unscheduleMessage(workout))
        }
        .errorAlert("Couldn't Change This Week", error: $changeError)
    }

    private func save(_ change: @escaping () async throws -> Void) {
        Task {
            do {
                try await change()
                onChanged()
            } catch {
                changeError = error
            }
        }
    }

    private func unschedule(_ workout: ScheduledWorkout) {
        save { try await APIClient.shared.deleteScheduledWorkout(id: workout.id) }
    }

    private func remove(_ item: QueuedWorkout) {
        save { try await APIClient.shared.deleteQueuedWorkout(id: item.id) }
    }

    private func toggleRepeat(_ item: QueuedWorkout) {
        save {
            _ = try await APIClient.shared.updateQueuedWorkout(
                id: item.id, repeatWeekly: !item.repeatWeekly, timesPerWeek: item.timesPerWeek,
                sortOrder: item.sortOrder, notes: item.notes)
        }
    }
}

enum ThisWeekCopy {
    static let title = "This Week"
    static let unscheduledHeader = "Unscheduled"
    static let empty = "Nothing planned for the rest of this week."
    static let changeDay = "Change Day or Time…"
    static let unschedule = "Remove from Schedule"

    static func unscheduleTitle(_ workout: ScheduledWorkout?) -> String {
        "Remove \"\(workout?.workoutName ?? "Workout")\" from your schedule?"
    }

    static func unscheduleMessage(_ workout: ScheduledWorkout) -> String {
        workout.isAssignedByCoach
            ? "Your coach assigned this workout. It can't be added back from here."
            : "You can schedule it again from the calendar."
    }
}

/// Moves a scheduled workout to another day, and sets, changes or clears
/// its start time.
struct ChangeDaySheet: View {
    let workout: ScheduledWorkout
    let onChanged: () -> Void

    @Environment(\.dismiss) private var dismiss
    @State private var selectedDate: Date
    @State private var hasStartTime: Bool
    @State private var startTime: Date
    @State private var isSaving = false
    @State private var errorMessage: String?

    init(workout: ScheduledWorkout, onChanged: @escaping () -> Void) {
        self.workout = workout
        self.onChanged = onChanged
        let day = workout.parsedDate ?? Date()
        _selectedDate = State(initialValue: day)
        _hasStartTime = State(initialValue: workout.startTime != nil)
        _startTime = State(initialValue: workout.startTime.flatMap { ScheduledTime.date($0, on: day) } ?? ScheduledTime.suggested())
    }

    var body: some View {
        NavigationStack {
            Form {
                Section("Workout") {
                    Text(workout.workoutName)
                        .foregroundStyle(.secondary)
                }
                Section("Date") {
                    DatePicker("Scheduled Date", selection: $selectedDate, displayedComponents: .date)
                        .datePickerStyle(.graphical)
                }
                Section {
                    Toggle("Start Time", isOn: $hasStartTime.animation())
                        .accessibilityIdentifier("changeStartTimeToggle")
                    if hasStartTime {
                        DatePicker("Starts At", selection: $startTime, displayedComponents: .hourAndMinute)
                            .accessibilityIdentifier("changeStartTimePicker")
                    }
                } footer: {
                    Text("Without a time it is for the day as a whole.")
                }
                if let errorMessage {
                    Section {
                        Text(errorMessage).foregroundStyle(Color.Theme.danger)
                    }
                }
            }
            .navigationTitle("Change Day or Time")
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Cancel") { dismiss() }
                }
                ToolbarItem(placement: .confirmationAction) {
                    Button("Save") { save() }
                        .disabled(isSaving)
                }
            }
        }
    }

    private func save() {
        isSaving = true
        errorMessage = nil
        let date = ScheduleWeek.dayKey(selectedDate)
        let time: String? = hasStartTime ? ScheduledTime.string(from: startTime) : nil
        Task {
            do {
                _ = try await APIClient.shared.updateScheduledWorkout(
                    id: workout.id, date: date, notes: workout.notes, startTime: .some(time))
                await MainActor.run {
                    onChanged()
                    dismiss()
                }
            } catch {
                await MainActor.run {
                    errorMessage = "Could not change the day or time. Please try again."
                    isSaving = false
                }
            }
        }
    }
}
