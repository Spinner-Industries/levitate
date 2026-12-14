import SwiftUI
import AuthKit

struct ScheduleWorkoutSheet: View {
    // When non-nil, the workout is pre-selected and no picker is shown.
    let workoutId: String?
    let workoutName: String?
    var onScheduled: ((ScheduledWorkout) -> Void)?

    @Environment(\.dismiss) private var dismiss

    @State private var selectedDate: Date
    @State private var selectedWorkout: Workout?
    @State private var allWorkouts = LoadState<[Workout]>()
    @State private var isSaving = false
    @State private var errorMessage: String?
    private let fetchWorkouts: () async throws -> [Workout]

    private static let dateFormatter: DateFormatter = {
        let f = DateFormatter()
        f.dateFormat = "yyyy-MM-dd"
        return f
    }()

    init(
        workoutId: String? = nil,
        workoutName: String? = nil,
        initialDate: Date = Date(),
        onScheduled: ((ScheduledWorkout) -> Void)? = nil,
        fetchWorkouts: @escaping () async throws -> [Workout] = ScheduleWorkoutSheet.fetchAllWorkouts
    ) {
        self.workoutId = workoutId
        self.workoutName = workoutName
        self.onScheduled = onScheduled
        self.fetchWorkouts = fetchWorkouts
        _selectedDate = State(initialValue: initialDate)
    }

    private var effectiveWorkoutId: String? {
        workoutId ?? selectedWorkout?.id
    }

    var body: some View {
        NavigationStack {
            Form {
                if let name = workoutName, workoutId != nil {
                    Section("Workout") {
                        Text(name)
                            .foregroundStyle(.secondary)
                    }
                } else {
                    Section("Workout") {
                        LoadStateView(allWorkouts, failedTitle: "Couldn't Load Workouts", retry: loadWorkouts) { workouts in
                            Picker("Select Workout", selection: $selectedWorkout) {
                                Text("None").tag(nil as Workout?)
                                ForEach(workouts) { w in
                                    Text(w.name).tag(w as Workout?)
                                }
                            }
                            .pickerStyle(.navigationLink)
                        } empty: {
                            Text("No workouts available")
                                .foregroundStyle(.secondary)
                        }
                    }
                }

                Section("Date") {
                    DatePicker(
                        "Schedule Date",
                        selection: $selectedDate,
                        displayedComponents: .date
                    )
                    .datePickerStyle(.graphical)
                }

                if let msg = errorMessage {
                    Section {
                        Text(msg)
                            .foregroundStyle(Color.Theme.danger)
                            .font(.subheadline)
                    }
                }
            }
            .navigationTitle("Schedule Workout")
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Cancel") { dismiss() }
                }
                ToolbarItem(placement: .confirmationAction) {
                    Button("Schedule") {
                        Task { await schedule() }
                    }
                    .disabled(isSaving || effectiveWorkoutId == nil)
                }
            }
            .task {
                guard workoutId == nil else { return }
                await loadWorkouts()
            }
        }
    }

    static func fetchAllWorkouts() async throws -> [Workout] {
        async let personalFetch = APIClient.shared.fetchMyWorkouts()
        async let professionalFetch = APIClient.shared.fetchMyProfessionalWorkouts()
        return try await personalFetch + professionalFetch
    }

    private func loadWorkouts() async {
        allWorkouts.begin()
        do {
            allWorkouts.finish(.success(try await fetchWorkouts()))
        } catch {
            allWorkouts.finish(.failure(error))
        }
    }

    private func schedule() async {
        guard let wid = effectiveWorkoutId else { return }
        isSaving = true
        errorMessage = nil

        let dateString = Self.dateFormatter.string(from: selectedDate)

        do {
            let scheduled = try await APIClient.shared.createScheduledWorkout(
                workoutId: wid,
                date: dateString,
                notes: nil
            )
            await MainActor.run {
                onScheduled?(scheduled)
                dismiss()
            }
        } catch {
            await MainActor.run {
                errorMessage = "Could not schedule workout. Please try again."
                isSaving = false
            }
        }
    }
}
