import SwiftUI
import AuthKit

struct WorkoutMultiSelection {
    private(set) var isSelecting = false
    private(set) var selectedSourceIDs: Set<String> = []
    private var workoutIDBySourceID: [String: String] = [:]

    var canStart: Bool { (2...4).contains(selectedSourceIDs.count) }

    mutating func begin() {
        isSelecting = true
        selectedSourceIDs.removeAll()
        workoutIDBySourceID.removeAll()
    }

    mutating func cancel() {
        isSelecting = false
        selectedSourceIDs.removeAll()
        workoutIDBySourceID.removeAll()
    }

    func isSelected(sourceID: String) -> Bool {
        selectedSourceIDs.contains(sourceID)
    }

    func canSelect(sourceID: String, workoutID: String) -> Bool {
        isSelected(sourceID: sourceID)
            || (selectedSourceIDs.count < 4 && !workoutIDBySourceID.values.contains(workoutID))
    }

    mutating func toggle(sourceID: String, workoutID: String) {
        if selectedSourceIDs.remove(sourceID) != nil {
            workoutIDBySourceID.removeValue(forKey: sourceID)
        } else if canSelect(sourceID: sourceID, workoutID: workoutID) {
            selectedSourceIDs.insert(sourceID)
            workoutIDBySourceID[sourceID] = workoutID
        }
    }
}

/// A row picked for a combined session: a scheduled day or a queued workout.
struct CombinedQueueSource: Identifiable {
    let id: String
    let workoutID: String
    let scheduledWorkoutID: String?
}

// MARK: - Queued row

/// A queued workout with its repeat-weekly, assign-to-a-day and remove actions,
/// on Home's This Week section.
struct QueuedWorkoutRow: View {
    let item: QueuedWorkout
    let isSelecting: Bool
    let onSelect: () -> Void
    let onDelete: () -> Void
    let onToggleRepeat: () -> Void
    let onAssign: () -> Void
    /// Opens the linked workout; nil when the item has no workout behind it.
    var onOpen: (() -> Void)? = nil
    /// Opens the entry's editor, where its weekdays are chosen.
    var onEdit: (() -> Void)? = nil
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    /// Accessibility sizes leave a queued row's name a sliver beside its three
    /// buttons, where it breaks mid-word, so the row stacks instead: name and
    /// status, then the caption, then the buttons on their own line.
    static func stacks(at size: DynamicTypeSize) -> Bool {
        size.isAccessibilitySize
    }

    var body: some View {
        let stacks = Self.stacks(at: dynamicTypeSize)
        Group {
            if stacks {
                VStack(alignment: .leading, spacing: 8) {
                    details(stacks: true)
                    if !isSelecting {
                        HStack(spacing: 20) { buttons }
                    }
                }
                .frame(maxWidth: .infinity, alignment: .leading)
            } else {
                HStack(spacing: 12) {
                    details(stacks: false)
                    Spacer()
                    if !isSelecting { buttons }
                }
            }
        }
        .padding(.vertical, 4)
        .opacity(item.isMissed ? 0.7 : 1)
        .contentShape(Rectangle())
        .onTapGesture { if isSelecting { onSelect() } }
    }

    @ViewBuilder
    private func details(stacks: Bool) -> some View {
        if let onOpen, !isSelecting {
            Button(action: onOpen) { detailsContent(stacks: stacks) }
                .buttonStyle(.plain)
        } else {
            detailsContent(stacks: stacks)
        }
    }

    private func detailsContent(stacks: Bool) -> some View {
        let nameLayout = stacks
            ? AnyLayout(VStackLayout(alignment: .leading, spacing: 4))
            : AnyLayout(HStackLayout(spacing: 6))
        return VStack(alignment: .leading, spacing: 3) {
            nameLayout {
                Text(item.workoutName)
                    .font(.body)
                    .strikethrough(item.isComplete)
                    .foregroundStyle(item.isComplete ? .secondary : .primary)
                if item.isMissed {
                    Text("Missed")
                        .font(.caption2.weight(.semibold))
                        .foregroundStyle(Color.Theme.onTint)
                        .padding(.horizontal, 5)
                        .padding(.vertical, 2)
                        .background(Color.Theme.danger.opacity(0.8), in: Capsule())
                        .fixedSize()
                } else if item.isComplete {
                    Image(systemName: "checkmark.circle.fill")
                        .font(.caption)
                        .foregroundStyle(Color.Theme.success)
                }
            }
            if !caption.isEmpty {
                Text(caption)
                    .font(.caption)
                    .foregroundStyle(.secondary)
            }
        }
    }

    /// Progress, after a pinned entry's days; else its days or times a week.
    private var caption: String {
        if item.progressLabel.isEmpty { return item.scheduleCaption() }
        return item.isPinned ? "\(item.pinnedDaysLabel()) · \(item.progressLabel)" : item.progressLabel
    }

    @ViewBuilder
    private var buttons: some View {
        Button {
            onToggleRepeat()
        } label: {
            Image(systemName: item.repeatWeekly ? "repeat.circle.fill" : "repeat.circle")
                .foregroundStyle(item.repeatWeekly ? Color.Theme.accent : Color.secondary)
        }
        .buttonStyle(.plain)
        .accessibilityLabel(item.repeatWeekly ? "Stop repeating weekly" : "Repeat weekly")
        if let onEdit {
            Button(action: onEdit) {
                Image(systemName: "slider.horizontal.3")
                    .font(.subheadline)
                    .foregroundStyle(item.isPinned ? Color.Theme.accent : Color.secondary)
            }
            .buttonStyle(.plain)
            .accessibilityLabel("Edit days")
        }
        // A pinned entry's days come from its pins, not one at a time.
        if !item.isPinned {
            Button {
                onAssign()
            } label: {
                Image(systemName: "calendar.badge.plus")
                    .font(.subheadline)
                    .foregroundStyle(.secondary)
            }
            .buttonStyle(.plain)
            .accessibilityLabel("Assign to a day")
        }
        Button(action: onDelete) {
            Image(systemName: "trash")
                .font(.subheadline)
                .foregroundStyle(Color.Theme.danger.opacity(0.6))
        }
        .buttonStyle(.plain)
        .accessibilityLabel("Remove")
    }
}

// MARK: - Pinned row

/// A workout pinned to a weekday, under its day in This Week or on
/// Home's Today, where it can be skipped for the day.
struct PinnedWorkoutRow: View {
    let item: QueuedWorkout
    /// The day it falls on, as This Week's scheduled rows show it; nil on Today.
    var dayLabel: String? = nil
    /// Opens the linked workout; nil when the item has no workout behind it.
    var onOpen: (() -> Void)? = nil
    /// Skips it for the day; nil where it can't be skipped from.
    var onSkip: (() -> Void)? = nil

    var body: some View {
        HStack(spacing: 12) {
            if let onOpen {
                Button(action: onOpen) { details }
                    .buttonStyle(.plain)
            } else {
                details
            }
            if let onSkip {
                Button("Skip", action: onSkip)
                    .font(.subheadline)
                    .buttonStyle(.bordered)
                    .accessibilityLabel("Skip \(item.workoutName) today")
            }
        }
    }

    private var details: some View {
        HStack(spacing: 12) {
            RoundedRectangle(cornerRadius: 3)
                .fill(Color.Theme.accent)
                .frame(width: 4)
                .frame(minHeight: 44)
            VStack(alignment: .leading, spacing: 2) {
                Text(item.workoutName.isEmpty ? "Workout" : item.workoutName)
                    .font(.body)
                    .foregroundStyle(.primary)
                Text(dayLabel.map { "\($0) · Weekly plan" } ?? "Weekly plan")
                    .font(.caption.weight(.medium))
                    .foregroundStyle(.secondary)
            }
            Spacer()
        }
        .contentShape(Rectangle())
    }
}

// MARK: - Weekday choice

/// Seven toggles, Sunday to Saturday like the app's week, choosing the days a
/// This Week entry is pinned to. Each day is its own element.
struct WeekdayPicker: View {
    @Binding var selection: Set<Int>

    struct Day {
        /// 0 (Sunday) to 6.
        let weekday: Int
        let name: String
        let short: String
    }

    static func days(calendar: Calendar = .current) -> [Day] {
        (0..<7).map { Day(weekday: $0, name: calendar.weekdaySymbols[$0], short: calendar.shortWeekdaySymbols[$0]) }
    }

    var body: some View {
        HStack(spacing: 6) {
            ForEach(Self.days(), id: \.weekday) { day in
                let isOn = selection.contains(day.weekday)
                Button {
                    if isOn { selection.remove(day.weekday) } else { selection.insert(day.weekday) }
                } label: {
                    Text(day.short)
                        .font(.caption.weight(.semibold))
                        .lineLimit(1)
                        .minimumScaleFactor(0.6)
                        .frame(maxWidth: .infinity, minHeight: 44)
                        .foregroundStyle(isOn ? Color.Theme.onTint : Color.primary)
                        .background(isOn ? Color.Theme.accent : Color.secondary.opacity(0.12),
                                    in: RoundedRectangle(cornerRadius: 8))
                }
                .buttonStyle(.borderless)
                .accessibilityLabel(day.name)
                .accessibilityAddTraits(isOn ? .isSelected : [])
                .accessibilityIdentifier("weekday-\(day.weekday)")
            }
        }
    }
}

/// The days section the add sheet and the editor share: pinned days set how
/// often the entry runs.
private struct WeekdaysSection: View {
    @Binding var weekdays: Set<Int>

    var body: some View {
        Section {
            WeekdayPicker(selection: $weekdays)
        } header: {
            Text("Days")
        } footer: {
            Text(weekdays.isEmpty
                 ? "Pick days to do it on those days each week."
                 : "\(weekdays.count)× a week, on the days picked.")
        }
    }
}

// MARK: - Editor

/// Edits a This Week entry: its weekly repeat, the weekdays it is pinned to,
/// and, unpinned, how many times a week it runs.
struct QueuedWorkoutEditor: View {
    let item: QueuedWorkout
    let onSaved: (QueuedWorkout) -> Void

    @Environment(\.dismiss) private var dismiss
    @State private var repeatWeekly: Bool
    @State private var weekdays: Set<Int>
    @State private var timesPerWeek: Int
    @State private var isSaving = false
    @State private var errorMessage: String?

    init(item: QueuedWorkout, onSaved: @escaping (QueuedWorkout) -> Void) {
        self.item = item
        self.onSaved = onSaved
        _repeatWeekly = State(initialValue: item.repeatWeekly)
        _weekdays = State(initialValue: Set(item.weekdays))
        _timesPerWeek = State(initialValue: max(1, item.timesPerWeek))
    }

    /// How often the entry runs: once per pinned day, else the count chosen.
    static func timesPerWeek(weekdays: Set<Int>, chosen: Int) -> Int {
        weekdays.isEmpty ? chosen : weekdays.count
    }

    var body: some View {
        NavigationStack {
            Form {
                Section("Workout") {
                    Text(item.workoutName)
                        .foregroundStyle(.secondary)
                }
                WeekdaysSection(weekdays: $weekdays)
                Section("Recurrence") {
                    Toggle("Repeat each week", isOn: $repeatWeekly)
                    if weekdays.isEmpty {
                        Stepper("Times per week: \(timesPerWeek)", value: $timesPerWeek, in: 1...7)
                    }
                }
                if let errorMessage {
                    Section {
                        Text(errorMessage).foregroundStyle(Color.Theme.danger)
                    }
                }
            }
            .navigationTitle("Edit Days")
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
        Task {
            do {
                let saved = try await APIClient.shared.updateQueuedWorkout(
                    id: item.id, repeatWeekly: repeatWeekly,
                    timesPerWeek: Self.timesPerWeek(weekdays: weekdays, chosen: timesPerWeek),
                    sortOrder: item.sortOrder, notes: item.notes, weekdays: weekdays.sorted())
                await MainActor.run {
                    onSaved(saved)
                    dismiss()
                }
            } catch {
                await MainActor.run {
                    errorMessage = "Failed to save. Please try again."
                    isSaving = false
                }
            }
        }
    }
}

// MARK: - Assign Day Sheet

struct AssignDaySheet: View {
    let item: QueuedWorkout
    let onAssigned: () -> Void

    @Environment(\.dismiss) private var dismiss
    @State private var selectedDate = Date()
    @State private var isSaving = false
    @State private var errorMessage: String?

    private static let dateFormatter: DateFormatter = {
        let f = DateFormatter()
        f.dateFormat = "yyyy-MM-dd"
        return f
    }()

    var body: some View {
        NavigationStack {
            Form {
                Section("Workout") {
                    Text(item.workoutName)
                        .foregroundStyle(.secondary)
                }
                Section("Date") {
                    DatePicker(
                        "Schedule Date",
                        selection: $selectedDate,
                        displayedComponents: .date
                    )
                    .datePickerStyle(.graphical)
                }
                if let errorMessage {
                    Section {
                        Text(errorMessage).foregroundStyle(Color.Theme.danger)
                    }
                }
            }
            .navigationTitle("Assign a Day")
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Cancel") { dismiss() }
                }
                ToolbarItem(placement: .confirmationAction) {
                    Button("Assign") { assign() }
                        .disabled(isSaving)
                }
            }
        }
    }

    private func assign() {
        isSaving = true
        errorMessage = nil
        let dateString = Self.dateFormatter.string(from: selectedDate)
        Task {
            do {
                _ = try await APIClient.shared.assignQueuedWorkout(id: item.id, date: dateString)
                await MainActor.run {
                    onAssigned()
                    dismiss()
                }
            } catch {
                await MainActor.run {
                    errorMessage = "Could not assign workout. Please try again."
                    isSaving = false
                }
            }
        }
    }
}

// MARK: - Add sheet

struct AddQueuedWorkoutSheet: View {
    let onSaved: (QueuedWorkout) -> Void
    var preselectedWorkout: Workout? = nil

    @Environment(\.dismiss) private var dismiss
    @State private var selectedWorkout: Workout?
    @State private var customName = ""
    @State private var repeatWeekly = false
    @State private var timesPerWeek = 1
    @State private var weekdays: Set<Int> = []
    @State private var allWorkouts: [Workout] = []
    @State private var isLoadingWorkouts = false
    @State private var isSaving = false
    @State private var errorMessage: String?

    private var effectiveWorkout: Workout? { preselectedWorkout ?? selectedWorkout }
    private var workoutName: String {
        effectiveWorkout?.name ?? customName.trimmingCharacters(in: .whitespaces)
    }
    private var isValid: Bool { !workoutName.isEmpty }

    var body: some View {
        NavigationStack {
            Form {
                Section("Workout") {
                    if let preset = preselectedWorkout {
                        Text(preset.name)
                            .foregroundStyle(.secondary)
                    } else if isLoadingWorkouts {
                        ProgressView()
                    } else {
                        Picker("My Workouts", selection: $selectedWorkout) {
                            Text("None / Custom").tag(nil as Workout?)
                            ForEach(allWorkouts) { w in
                                Text(w.name).tag(w as Workout?)
                            }
                        }
                        .pickerStyle(.navigationLink)
                        if selectedWorkout == nil {
                            TextField("Custom name", text: $customName)
                        }
                    }
                }
                WeekdaysSection(weekdays: $weekdays)
                Section("Recurrence") {
                    Toggle("Repeat each week", isOn: $repeatWeekly)
                    if repeatWeekly && weekdays.isEmpty {
                        Stepper("Times per week: \(timesPerWeek)", value: $timesPerWeek, in: 1...7)
                    }
                }
                if !repeatWeekly && weekdays.isEmpty {
                    Section("This week") {
                        Stepper("Times this week: \(timesPerWeek)", value: $timesPerWeek, in: 1...7)
                    }
                }
                if let errorMessage {
                    Section {
                        Text(errorMessage).foregroundStyle(Color.Theme.danger)
                    }
                }
            }
            .navigationTitle("Add to This Week")
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Cancel") { dismiss() }
                }
                ToolbarItem(placement: .confirmationAction) {
                    Button("Add") { save() }
                        .disabled(!isValid || isSaving)
                }
            }
            .task {
                guard preselectedWorkout == nil else { return }
                await loadWorkouts()
            }
        }
    }

    private func loadWorkouts() async {
        isLoadingWorkouts = true
        allWorkouts = (try? await APIClient.shared.fetchMyWorkouts()) ?? []
        isLoadingWorkouts = false
    }

    private func save() {
        isSaving = true
        errorMessage = nil
        Task {
            do {
                let saved: QueuedWorkout
                if OnboardingUITestStub.isEnabled {
                    saved = OnboardingUITestStub.shared.queue(workoutId: effectiveWorkout?.id, workoutName: workoutName)
                } else {
                    saved = try await APIClient.shared.createQueuedWorkout(
                        workoutId: effectiveWorkout?.id,
                        workoutName: workoutName,
                        repeatWeekly: repeatWeekly,
                        timesPerWeek: QueuedWorkoutEditor.timesPerWeek(weekdays: weekdays, chosen: timesPerWeek),
                        weekdays: weekdays.sorted()
                    )
                }
                await MainActor.run {
                    onSaved(saved)
                    dismiss()
                }
            } catch {
                await MainActor.run {
                    errorMessage = "Failed to save. Please try again."
                    isSaving = false
                }
            }
        }
    }
}
