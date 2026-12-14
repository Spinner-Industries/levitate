import SwiftUI
import AuthKit

struct AddProgressionView: View {
    @Environment(\.dismiss) private var dismiss

    var onAdded: (Progression) -> Void
    var source: String = "custom"

    @State private var name = ""
    @State private var description = ""
    @State private var goal = ""
    @State private var category = "other"
    @State private var difficulty = "Beginner"
    @State private var totalWeeks = 4
    @State private var workoutsPerWeek = 3
    @State private var icon = "figure.strengthtraining.traditional"
    @State private var isSubmitting = false
    @State private var errorMessage: String?

    private let categories = [
        ("upper body", "Upper Body"),
        ("lower body", "Lower Body"),
        ("full body", "Full Body"),
        ("cardio", "Cardio"),
        ("flexibility", "Flexibility"),
        ("other", "Other"),
    ]
    private let difficulties = ["Beginner", "Intermediate", "Advanced"]

    var body: some View {
        NavigationStack {
            Form {
                Section("Progression") {
                    TextField("Name", text: $name)
                    Picker("Category", selection: $category) {
                        ForEach(categories, id: \.0) { Text($1).tag($0) }
                    }
                    Picker("Difficulty", selection: $difficulty) {
                        ForEach(difficulties, id: \.self) { Text($0) }
                    }
                }

                Section {
                    Stepper("\(totalWeeks) weeks", value: $totalWeeks, in: 1...52)
                    Stepper("\(workoutsPerWeek) workouts per week", value: $workoutsPerWeek, in: 1...7)
                } header: {
                    Text("Schedule")
                }

                Section("Goal (optional)") {
                    TextField("E.g. First unassisted pull-up", text: $goal, axis: .vertical)
                        .lineLimit(2...4)
                }

                Section("Description (optional)") {
                    TextField("Describe this progression program", text: $description, axis: .vertical)
                        .lineLimit(3...6)
                }

                Section("Icon") {
                    MovementIconPicker(selection: $icon)
                }

                if let errorMessage {
                    Section { Text(errorMessage).foregroundStyle(Color.Theme.danger) }
                }
            }
            .navigationTitle("New Progression")
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarLeading) { Button("Cancel") { dismiss() } }
                ToolbarItem(placement: .topBarTrailing) {
                    Button("Save") { submit() }
                        .disabled(name.trimmingCharacters(in: .whitespaces).isEmpty || isSubmitting)
                }
            }
        }
    }

    private func submit() {
        isSubmitting = true
        errorMessage = nil
        let trimmedName = name.trimmingCharacters(in: .whitespaces)
        let trimmedGoal = goal.trimmingCharacters(in: .whitespaces)
        let trimmedDesc = description.trimmingCharacters(in: .whitespaces)

        Task {
            do {
                let progression = try await APIClient.shared.createProgression(
                    name: trimmedName,
                    description: trimmedDesc.isEmpty ? nil : trimmedDesc,
                    goal: trimmedGoal.isEmpty ? nil : trimmedGoal,
                    category: category,
                    difficulty: difficulty,
                    totalWeeks: totalWeeks,
                    workoutsPerWeek: workoutsPerWeek,
                    structure: "{}",
                    icon: icon,
                    source: source
                )
                await MainActor.run { onAdded(progression); dismiss() }
            } catch {
                await MainActor.run {
                    errorMessage = "Failed to save. Please try again."
                    isSubmitting = false
                }
            }
        }
    }
}
