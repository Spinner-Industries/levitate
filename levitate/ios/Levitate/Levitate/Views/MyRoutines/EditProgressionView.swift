import SwiftUI
import AuthKit

struct EditProgressionView: View {
    @Environment(\.dismiss) private var dismiss

    let progression: Progression
    var onSaved: (Progression) -> Void

    @State private var name: String
    @State private var description: String
    @State private var goal: String
    @State private var category: String
    @State private var difficulty: String
    @State private var totalWeeks: Int
    @State private var workoutsPerWeek: Int
    @State private var icon: String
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

    init(progression: Progression, onSaved: @escaping (Progression) -> Void) {
        self.progression = progression
        self.onSaved = onSaved
        _name = State(initialValue: progression.name)
        _description = State(initialValue: progression.description ?? "")
        _goal = State(initialValue: progression.goal ?? "")
        _category = State(initialValue: progression.category)
        _difficulty = State(initialValue: progression.difficulty)
        _totalWeeks = State(initialValue: progression.totalWeeks)
        _workoutsPerWeek = State(initialValue: progression.workoutsPerWeek)
        _icon = State(initialValue: progression.icon ?? "figure.strengthtraining.traditional")
    }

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
            .navigationTitle("Edit Progression")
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
                let updated = try await APIClient.shared.updateProgression(
                    id: progression.id,
                    name: trimmedName,
                    description: trimmedDesc.isEmpty ? nil : trimmedDesc,
                    goal: trimmedGoal.isEmpty ? nil : trimmedGoal,
                    category: category,
                    difficulty: difficulty,
                    totalWeeks: totalWeeks,
                    workoutsPerWeek: workoutsPerWeek,
                    structure: progression.structure,
                    icon: icon
                )
                await MainActor.run { onSaved(updated); dismiss() }
            } catch {
                await MainActor.run {
                    errorMessage = "Failed to save. Please try again."
                    isSubmitting = false
                }
            }
        }
    }
}
