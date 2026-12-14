import SwiftUI
import AuthKit

struct FitnessGoalsView: View {
    @State private var goals = LoadState<[FitnessGoal]>()
    @State private var showAdd = false
    @State private var editingGoal: FitnessGoal?
    @State private var goalToAbandon: FitnessGoal?
    @State private var completeError: Error?
    @State private var abandonError: Error?
    private let fetchGoals: () async throws -> [FitnessGoal]
    private let completeGoal: (FitnessGoal) async throws -> FitnessGoal

    init(
        fetchGoals: @escaping () async throws -> [FitnessGoal] = { try await APIClient.shared.listFitnessGoals() },
        completeGoal: @escaping (FitnessGoal) async throws -> FitnessGoal = { try await APIClient.shared.completeFitnessGoal(id: $0.id) }
    ) {
        self.fetchGoals = fetchGoals
        self.completeGoal = completeGoal
    }

    var body: some View {
        List {
            goalsSection
        }
        .navigationTitle("Goals")
        .bugReportToolbarItem()
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            ToolbarItem(placement: .topBarTrailing) {
                Button { showAdd = true } label: {
                    Image(systemName: "plus")
                }
            }
        }
        .sheet(isPresented: $showAdd) {
            GoalFormSheet(goal: nil) { saved in
                goals.edit { $0.insert(saved, at: 0) }
            }
        }
        .sheet(item: $editingGoal) { goal in
            GoalFormSheet(goal: goal) { updated in
                replace(updated)
            }
        }
        .confirmationDialog(
            "Abandon \"\(goalToAbandon?.title ?? "")\"?",
            isPresented: Binding(
                get: { goalToAbandon != nil },
                set: { if !$0 { goalToAbandon = nil } }
            ),
            titleVisibility: .visible
        ) {
            Button("Abandon", role: .destructive) {
                if let goal = goalToAbandon { abandon(goal) }
                goalToAbandon = nil
            }
        } message: {
            Text("This goal will be marked as abandoned and removed from your list.")
        }
        .errorAlert("Couldn't Complete Goal", error: $completeError)
        .errorAlert("Couldn't Abandon Goal", error: $abandonError)
        .task {
            await loadGoals()
        }
        .refreshable {
            await loadGoals()
        }
    }

    // MARK: - Sections

    private var goalsSection: some View {
        Section("My Goals") {
            LoadStateView(goals, failedTitle: "Couldn't Load Goals", retry: loadGoals) { goals in
                let activeGoals = goals.filter { $0.status == "active" }
                if activeGoals.isEmpty {
                    noActiveGoals
                } else {
                    activeGoalRows(activeGoals)
                }
            } empty: {
                noActiveGoals
            }
        }
    }

    private var noActiveGoals: some View {
        Text("No active goals. Tap + to add your first goal.")
            .foregroundStyle(.secondary)
            .font(.subheadline)
    }

    private func activeGoalRows(_ activeGoals: [FitnessGoal]) -> some View {
        ForEach(activeGoals) { goal in
            // One element with the Button trait: VoiceOver reads the row
            // whole and says it can be activated to open Edit Goal (#2922).
            GoalRow(goal: goal)
                .frame(maxWidth: .infinity, alignment: .leading)
                .contentShape(Rectangle())
                .onTapGesture { editingGoal = goal }
                .accessibilityElement(children: .combine)
                .accessibilityAddTraits(.isButton)
                .accessibilityAction { editingGoal = goal }
                .accessibilityIdentifier("goalRow")
                .swipeActions(edge: .trailing, allowsFullSwipe: false) {
                    Button(role: .destructive) {
                        goalToAbandon = goal
                    } label: {
                        Label("Abandon", systemImage: "xmark.circle")
                    }
                }
                .swipeActions(edge: .leading) {
                    Button {
                        complete(goal)
                    } label: {
                        Label("Mark Complete", systemImage: "checkmark.circle")
                    }
                    .tint(Color.Theme.success)
                }
        }
    }

    // MARK: - Actions

    private func loadGoals() async {
        goals.begin()
        do {
            goals.finish(.success(try await fetchGoals()))
        } catch {
            goals.finish(.failure(error))
        }
    }

    private func replace(_ updated: FitnessGoal) {
        goals.edit { goals in
            if let idx = goals.firstIndex(where: { $0.id == updated.id }) {
                goals[idx] = updated
            }
        }
    }

    private func complete(_ goal: FitnessGoal) {
        Task {
            do {
                replace(try await completeGoal(goal))
            } catch {
                completeError = error
            }
        }
    }

    private func abandon(_ goal: FitnessGoal) {
        Task {
            do {
                replace(try await APIClient.shared.abandonFitnessGoal(id: goal.id))
            } catch {
                abandonError = error
            }
        }
    }

}

// MARK: - Goal row

struct GoalRow: View {
    let goal: FitnessGoal

    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            Text(goal.title)
                .font(.body)
            HStack(spacing: 6) {
                GoalCategoryBadge(category: goal.category)
                Text(Self.daysUntilText(goal.targetDate))
                    .font(.caption)
                    .foregroundStyle(.secondary)
            }
        }
        .padding(.vertical, 2)
    }

    static func daysUntilText(_ date: Date, now: Date = Date(), calendar cal: Calendar = .current) -> String {
        let today = cal.startOfDay(for: now)
        let target = cal.startOfDay(for: date)
        let days = cal.dateComponents([.day], from: today, to: target).day ?? 0
        if days == -1 { return "1 day ago" }
        if days < 0 { return "\(-days) days ago" }
        if days == 0 { return "Today!" }
        if days == 1 { return "1 day away" }
        return "\(days) days away"
    }
}

// MARK: - Category badge

/// Single source of truth for the four fitness-goal categories the API
/// accepts. The API uses snake_case enum values
/// (`strength_milestone` / `endurance_event` / `body_composition` / `custom`)
/// — historically the iOS Picker and Badge used the human-readable names
/// directly, which meant *every* POST returned 400 invalid category and
/// every existing goal's badge fell into the default colour branch. Pair
/// (apiValue, displayName, colour) here so both the editor and the badge
/// stay in sync with the API.
struct GoalCategoryOption: Identifiable {
    let id: String       // the API value sent to /fitness-goals
    let displayName: String
    let color: Color
    /// The badge's text, readable on `color` at 15% (#2923).
    let textColor: Color

    static let all: [GoalCategoryOption] = [
        .init(id: "strength_milestone", displayName: "Strength Milestone",
              color: Color.Theme.Palette.orange, textColor: Color.Theme.Palette.orangeText),
        .init(id: "endurance_event",    displayName: "Endurance Event",
              color: Color.Theme.Palette.blue, textColor: Color.Theme.Palette.blueText),
        .init(id: "body_composition",   displayName: "Body Composition",
              color: Color.Theme.Palette.purple, textColor: Color.Theme.Palette.purpleText),
        .init(id: "custom",             displayName: "Custom",
              color: .secondary, textColor: .primary),
    ]

    static func option(for apiValue: String) -> GoalCategoryOption {
        all.first(where: { $0.id == apiValue })
            ?? .init(id: apiValue, displayName: apiValue, color: .secondary, textColor: .primary)
    }
}

struct GoalCategoryBadge: View {
    let category: String  // API value, e.g. "body_composition"

    private var opt: GoalCategoryOption { GoalCategoryOption.option(for: category) }

    var body: some View {
        Text(opt.displayName)
            .font(.caption2.weight(.medium))
            .padding(.horizontal, 7)
            .padding(.vertical, 3)
            .background(opt.color.opacity(0.15))
            .foregroundStyle(opt.textColor)
            .clipShape(Capsule())
    }
}

// MARK: - Goal form sheet (add + edit)

struct GoalFormSheet: View {
    let goal: FitnessGoal?
    let onSaved: (FitnessGoal) -> Void

    @Environment(\.dismiss) private var dismiss
    @State private var title: String
    @State private var category: String
    @State private var targetDate: Date
    @State private var notes: String
    @State private var isSaving = false
    @State private var errorMessage: String?

    init(goal: FitnessGoal?, onSaved: @escaping (FitnessGoal) -> Void) {
        self.goal = goal
        self.onSaved = onSaved
        _title      = State(initialValue: goal?.title ?? "")
        // `category` always holds the API value (snake_case). The Picker
        // labels it with the display name; the save() call sends `category`
        // straight through. New goals default to the first category's API value.
        _category   = State(initialValue: goal?.category ?? GoalCategoryOption.all[0].id)
        _targetDate = State(initialValue: goal?.targetDate
            ?? Calendar.current.date(byAdding: .month, value: 3, to: Date()) ?? Date())
        _notes      = State(initialValue: goal?.notes ?? "")
    }

    private var isEditing: Bool { goal != nil }

    private var isValid: Bool {
        !title.trimmingCharacters(in: .whitespaces).isEmpty
    }

    var body: some View {
        NavigationStack {
            Form {
                Section("Goal Details") {
                    TextField("Title", text: $title)
                    Picker("Category", selection: $category) {
                        ForEach(GoalCategoryOption.all) { opt in
                            Text(opt.displayName).tag(opt.id)
                        }
                    }
                    DatePicker("Target Date", selection: $targetDate,
                               displayedComponents: .date)
                }

                Section {
                    TextEditor(text: $notes)
                        .frame(minHeight: 80)
                } header: {
                    Text("Notes (optional)")
                }

                if let errorMessage {
                    Section {
                        Text(errorMessage).foregroundStyle(Color.Theme.danger)
                    }
                }
            }
            .navigationTitle(isEditing ? "Edit Goal" : "Add Goal")
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarLeading) {
                    Button("Cancel") { dismiss() }
                }
                ToolbarItem(placement: .topBarTrailing) {
                    Button("Save") { save() }
                        .disabled(!isValid || isSaving)
                }
            }
        }
    }

    private func save() {
        isSaving = true
        errorMessage = nil
        let trimmedTitle = title.trimmingCharacters(in: .whitespaces)
        let trimmedNotes = notes.trimmingCharacters(in: .whitespaces)

        Task {
            do {
                let saved: FitnessGoal
                if let goal {
                    saved = try await APIClient.shared.updateFitnessGoal(
                        id: goal.id,
                        title: trimmedTitle,
                        category: category,
                        targetDate: targetDate,
                        notes: trimmedNotes.isEmpty ? nil : trimmedNotes
                    )
                } else {
                    saved = try await APIClient.shared.createFitnessGoal(
                        title: trimmedTitle,
                        category: category,
                        targetDate: targetDate,
                        notes: trimmedNotes.isEmpty ? nil : trimmedNotes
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
