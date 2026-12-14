import SwiftUI
import AuthKit

struct FlagCatalogItemSheet: View {
    let itemName: String
    /// When non-empty, the user picks a category first and the note is
    /// optional except for `.other`. Empty keeps the reason-only flow.
    let categories: [CatalogFlagCategory]
    private let onSubmit: (CatalogFlagCategory?, String) async throws -> Void

    /// Reason-only flag, for movements, bands and machines.
    init(itemName: String, onFlag: @escaping (String) async throws -> Void) {
        self.itemName = itemName
        self.categories = []
        self.onSubmit = { _, reason in try await onFlag(reason) }
    }

    /// Category flag, for exercises.
    init(itemName: String, categories: [CatalogFlagCategory],
         onFlag: @escaping (CatalogFlagCategory, String) async throws -> Void) {
        self.itemName = itemName
        self.categories = categories
        self.onSubmit = { category, reason in
            guard let category else { return }
            try await onFlag(category, reason)
        }
    }

    /// Whether Submit is enabled. Without categories a reason is required;
    /// with them a category is, and a note only for "Something else".
    static func canSubmit(categories: [CatalogFlagCategory], category: CatalogFlagCategory?, note: String) -> Bool {
        let hasNote = !note.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
        guard !categories.isEmpty else { return hasNote }
        guard let category else { return false }
        return category != .other || hasNote
    }

    @Environment(\.dismiss) private var dismiss

    @State private var category: CatalogFlagCategory?
    @State private var reason = ""
    @State private var isSubmitting = false
    @State private var errorMessage: String?
    @State private var submitted = false
    @State private var alreadyFlagged = false

    private var trimmedReason: String { reason.trimmingCharacters(in: .whitespacesAndNewlines) }

    var body: some View {
        NavigationStack {
            Form {
                Section("Item") {
                    Text(itemName)
                        .foregroundStyle(.secondary)
                }

                if !categories.isEmpty {
                    Section("What's wrong?") {
                        Picker("Category", selection: $category) {
                            ForEach(categories) { option in
                                Text(option.label).tag(Optional(option))
                            }
                        }
                        .pickerStyle(.inline)
                        .labelsHidden()
                    }
                }

                Section {
                    TextField(notePlaceholder, text: $reason, axis: .vertical)
                        .lineLimit(4...)
                } header: {
                    Text(categories.isEmpty ? "Reason" : "Note")
                } footer: {
                    Text("Flags are reviewed by administrators.")
                }

                if let msg = errorMessage {
                    Section {
                        Text(msg)
                            .foregroundStyle(Color.Theme.danger)
                            .font(.subheadline)
                    }
                }
            }
            .navigationTitle("Flag Item")
            .bugReportToolbarItem()
            // Confirm before closing; a silent dismiss read as "nothing happened".
            .alert(alreadyFlagged ? "Already reported" : "Thanks for the report", isPresented: $submitted) {
                Button("OK") { dismiss() }
            } message: {
                Text(alreadyFlagged
                     ? "You've already flagged \"\(itemName)\". An administrator will review it."
                     : "An administrator will review \"\(itemName)\".")
            }
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Cancel") { dismiss() }
                }
                ToolbarItem(placement: .confirmationAction) {
                    Button("Submit") {
                        Task { await submit() }
                    }
                    .disabled(!Self.canSubmit(categories: categories, category: category, note: reason) || isSubmitting)
                }
            }
        }
    }

    private var notePlaceholder: String {
        if categories.isEmpty || category == .other { return "Describe the issue..." }
        return "Add a note (optional)"
    }

    private func submit() async {
        isSubmitting = true
        errorMessage = nil
        do {
            try await onSubmit(category, trimmedReason)
            await MainActor.run { submitted = true }
        } catch APIError.conflict {
            // 409: this user already has an open flag on the item.
            await MainActor.run {
                alreadyFlagged = true
                submitted = true
            }
        } catch {
            await MainActor.run {
                errorMessage = "Could not submit flag. Please try again."
                isSubmitting = false
            }
        }
    }
}
