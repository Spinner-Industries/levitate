import SwiftUI
import AuthKit

struct ScheduleWeekSheet: View {
    typealias Schedule = (
        _ enrollmentId: String,
        _ weekNumber: Int,
        _ assignments: [(workoutRootId: String, version: Int, dayInWeek: Int, date: String)]
    ) async throws -> ScheduleWeekResult

    let progression: Progression
    let enrollment: ProgressionEnrollment
    let weekNumber: Int
    /// Sends the week for the user's own enrollment.
    let schedule: Schedule
    var onScheduled: ((ScheduleWeekResult) -> Void)?

    @Environment(\.dismiss) private var dismiss

    private let entries: [ProgressionWorkoutEntry]
    @State private var dates: [Date]
    @State private var isSaving = false
    @State private var errorMessage: String?

    private static let dateFormatter: DateFormatter = {
        let f = DateFormatter()
        f.dateFormat = "yyyy-MM-dd"
        return f
    }()

    init(
        progression: Progression,
        enrollment: ProgressionEnrollment,
        weekNumber: Int,
        schedule: @escaping Schedule = { try await APIClient.shared.scheduleWeek(enrollmentId: $0, weekNumber: $1, assignments: $2) },
        onScheduled: ((ScheduleWeekResult) -> Void)? = nil
    ) {
        self.progression = progression
        self.enrollment = enrollment
        self.weekNumber = weekNumber
        self.schedule = schedule
        self.onScheduled = onScheduled

        let weekEntries = progression.entriesForWeek(weekNumber)
        self.entries = weekEntries

        // Default dates: start from today, space each workout 2 days apart.
        let today = Calendar.current.startOfDay(for: Date())
        let defaults = weekEntries.indices.map { i in
            Calendar.current.date(byAdding: .day, value: i * 2, to: today) ?? today
        }
        _dates = State(initialValue: defaults)
    }

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    LabeledContent("Program", value: progression.name)
                    LabeledContent("Week", value: "\(weekNumber) of \(progression.totalWeeks)")
                }

                if entries.isEmpty {
                    Section {
                        Text("No workouts defined for this week.")
                            .foregroundStyle(.secondary)
                    }
                } else {
                    Section("Assign Dates") {
                        ForEach(entries.indices, id: \.self) { i in
                            VStack(alignment: .leading, spacing: 6) {
                                Text(entries[i].name)
                                    .font(.body)
                                DatePicker(
                                    "Date",
                                    selection: $dates[i],
                                    displayedComponents: .date
                                )
                                .datePickerStyle(.compact)
                                .labelsHidden()
                            }
                            .padding(.vertical, 2)
                        }
                    }
                }

                if let msg = errorMessage {
                    Section {
                        Text(msg)
                            .foregroundStyle(Color.Theme.danger)
                            .font(.subheadline)
                    }
                }
            }
            .navigationTitle("Schedule Week \(weekNumber)")
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Cancel") { dismiss() }
                }
                ToolbarItem(placement: .confirmationAction) {
                    Button("Schedule") {
                        Task { await save() }
                    }
                    .disabled(isSaving || entries.isEmpty)
                }
            }
        }
    }

    private func save() async {
        isSaving = true
        errorMessage = nil

        let assignments = entries.enumerated().map { (i, entry) in
            (
                workoutRootId: entry.workoutRootId,
                version: entry.version,
                dayInWeek: i + 1,
                date: Self.dateFormatter.string(from: dates[i])
            )
        }

        do {
            let result = try await schedule(enrollment.id, weekNumber, assignments)
            await MainActor.run {
                onScheduled?(result)
                dismiss()
            }
        } catch {
            await MainActor.run {
                errorMessage = "Could not schedule week. Please try again."
                isSaving = false
            }
        }
    }
}
