import SwiftUI
import AuthKit

struct LogPainSheet: View {
    let exercise: WorkoutExercise
    let injuries: [Injury]
    var workoutLogId: String? = nil
    /// False for an exercise added mid-session: its id is a client-generated
    /// UUID with no `workout_exercises` row behind it, so sending it as a
    /// reference violates the FK. Mirrors the `persistedExerciseIDs` check the
    /// set-logging paths already do.
    var isPersistedExercise: Bool = true
    var onLogged: () -> Void

    @Environment(\.dismiss) private var dismiss

    @State private var selectedInjuryId: String
    @State private var painLevel: Double = 5
    @State private var notes: String = ""
    @State private var isSubmitting = false
    @State private var errorMessage: String? = nil

    init(
        exercise: WorkoutExercise,
        injuries: [Injury],
        workoutLogId: String? = nil,
        isPersistedExercise: Bool = true,
        onLogged: @escaping () -> Void
    ) {
        self.exercise = exercise
        self.injuries = injuries
        self.workoutLogId = workoutLogId
        self.isPersistedExercise = isPersistedExercise
        self.onLogged = onLogged
        _selectedInjuryId = State(initialValue: injuries.first?.id ?? "")
    }

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    Picker("Injury", selection: $selectedInjuryId) {
                        ForEach(injuries) { injury in
                            Text(injury.name).tag(injury.id)
                        }
                    }
                    .pickerStyle(.inline)
                    .labelsHidden()
                } header: {
                    Text("Injury")
                }

                Section {
                    VStack(alignment: .leading, spacing: 8) {
                        HStack {
                            Text("Severity")
                                .foregroundStyle(.secondary)
                            Spacer()
                            Text("\(Int(painLevel)) / 10")
                                .font(.headline)
                                .monospacedDigit()
                                .foregroundStyle(painLevelColor)
                        }
                        Slider(value: $painLevel, in: 1...10, step: 1)
                            .tint(painLevelColor)
                    }
                } header: {
                    Text("Pain Level")
                }

                Section {
                    TextField("How did it feel?", text: $notes, axis: .vertical)
                        .lineLimit(3...5)
                } header: {
                    Text("Notes (optional)")
                }
            }
            .navigationTitle("Log Pain · \(exercise.exerciseName)")
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarLeading) {
                    Button("Cancel") { dismiss() }
                        .foregroundStyle(.secondary)
                }
                ToolbarItem(placement: .topBarTrailing) {
                    if isSubmitting {
                        ProgressView()
                    } else {
                        Button("Log Pain", action: submit)
                            .fontWeight(.semibold)
                            .disabled(selectedInjuryId.isEmpty)
                    }
                }
            }
            .overlay {
                if let error = errorMessage {
                    VStack {
                        Spacer()
                        Text(error)
                            .font(.caption)
                            .foregroundStyle(Color.Theme.onTint)
                            .padding(.horizontal, 16)
                            .padding(.vertical, 10)
                            .background(Color.Theme.danger.opacity(0.85))
                            .clipShape(Capsule()) // capsule: exempt — a toast
                            .padding(.bottom, 24)
                    }
                }
            }
        }
        .presentationDetents([.medium, .large])
    }

    private var painLevelColor: Color {
        switch Int(painLevel) {
        case 1...3: return Color.Theme.success
        case 4...6: return Color.Theme.warning
        default: return Color.Theme.danger
        }
    }

    private func submit() {
        guard !selectedInjuryId.isEmpty else { return }
        isSubmitting = true
        errorMessage = nil
        let trimmedNotes = notes.trimmingCharacters(in: .whitespacesAndNewlines)
        Task {
            do {
                _ = try await APIClient.shared.logPain(
                    injuryId: selectedInjuryId,
                    exerciseId: isPersistedExercise ? exercise.id : "",
                    workoutLogId: workoutLogId,
                    painLevel: Int(painLevel),
                    notes: trimmedNotes.isEmpty ? nil : trimmedNotes
                )
                await MainActor.run {
                    onLogged()
                    dismiss()
                }
            } catch {
                await MainActor.run {
                    isSubmitting = false
                    errorMessage = "Failed to log pain. Please try again."
                }
            }
        }
    }
}
