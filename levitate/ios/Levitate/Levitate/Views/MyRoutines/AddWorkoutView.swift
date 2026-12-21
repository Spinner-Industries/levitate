import SwiftUI
import AuthKit

struct AddWorkoutView: View {
    @Environment(\.dismiss) private var dismiss
    @EnvironmentObject private var userSession: UserSession

    var workoutType: String = "personalized"
    var onAdded: (Workout) -> Void

    @State private var name = ""
    @State private var defaultSessionMode = "youLead"
    @State private var defaultRestDuration = 60
    @State private var selectedSportId: String? = nil
    @State private var notes = ""
    @State private var allSports: [Sport] = []
    @State private var isSubmitting = false
    @State private var errorMessage: String?

    private let sessionModes = [("youLead", "You Lead"), ("appLeads", "App Leads")]

    var body: some View {
        NavigationStack {
            Form {
                Section("Workout") {
                    TextField("Name", text: $name)
                    Picker("Default Mode", selection: $defaultSessionMode) {
                        ForEach(sessionModes, id: \.0) { Text($1).tag($0) }
                    }
                }

                Section {
                    Stepper("\(defaultRestDuration)s rest between sets", value: $defaultRestDuration, in: 0...300, step: 15)
                } header: {
                    Text("Default Rest Duration")
                } footer: {
                    Text("Used in App Leads mode when an exercise has no rest override.")
                }

                if !allSports.isEmpty {
                    Section {
                        Picker("Sport", selection: $selectedSportId) {
                            Text("General / None").tag(String?.none)
                            ForEach(allSports) { sport in
                                Text(sport.label).tag(Optional(sport.id))
                            }
                        }
                    } header: {
                        Text("Target Sport")
                    } footer: {
                        Text("Optionally tag this workout for a specific sport.")
                    }
                }

                Section("Notes (optional)") {
                    TextField("Any notes about this workout", text: $notes, axis: .vertical)
                        .lineLimit(3...6)
                }

                if let errorMessage {
                    Section { Text(errorMessage).foregroundStyle(Color.Theme.danger) }
                }
            }
            .safeAreaInset(edge: .top) {
                if let guideUserID {
                    FirstWorkoutGuideStrip(userID: guideUserID, workoutRootID: nil)
                }
            }
            .navigationTitle("New Workout")
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarLeading) { Button("Cancel") { dismiss() } }
                ToolbarItem(placement: .topBarTrailing) {
                    Button("Save") { submit() }
                        .disabled(name.trimmingCharacters(in: .whitespaces).isEmpty || isSubmitting)
                }
            }
            .task { allSports = (try? await APIClient.shared.fetchSports()) ?? [] }
        }
    }

    /// The user whose first workout tour may guide this workout.
    private var guideUserID: UUID? {
        FirstWorkoutTour.runs() ? userSession.profile?.id : nil
    }

    private func submit() {
        isSubmitting = true
        errorMessage = nil
        let trimmedName = name.trimmingCharacters(in: .whitespaces)
        let trimmedNotes = notes.trimmingCharacters(in: .whitespaces)

        Task {
            do {
                let workout: Workout
                if OnboardingUITestStub.isEnabled {
                    workout = OnboardingUITestStub.shared.createWorkout(
                        name: trimmedName, defaultSessionMode: defaultSessionMode,
                        defaultRestDuration: defaultRestDuration)
                } else {
                    workout = try await APIClient.shared.createWorkout(
                        name: trimmedName,
                        workoutType: workoutType,
                        defaultSessionMode: defaultSessionMode,
                        defaultRestDuration: defaultRestDuration,
                        setupDuration: 0,
                        notes: trimmedNotes.isEmpty ? nil : trimmedNotes,
                        sportId: selectedSportId
                    )
                }
                await MainActor.run {
                    if let guideUserID { FirstWorkoutGuide.workoutCreated(rootID: workout.rootId, for: guideUserID) }
                    onAdded(workout)
                    dismiss()
                }
            } catch APIError.conflict(let message) {
                await MainActor.run {
                    errorMessage = message
                    isSubmitting = false
                }
            } catch {
                await MainActor.run {
                    errorMessage = "Failed to save. Please try again."
                    isSubmitting = false
                }
            }
        }
    }
}
