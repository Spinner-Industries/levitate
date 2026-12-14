import SwiftUI

struct ReportUserSheet: View {
    let userName: String
    let onSubmit: (String) async throws -> Void

    @Environment(\.dismiss) private var dismiss
    @State private var reason = ""
    @State private var isSubmitting = false
    @State private var errorMessage: String?
    @State private var submitted = false

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    TextField("Reason", text: $reason, axis: .vertical)
                        .lineLimit(3...6)
                } header: {
                    Text("Why are you reporting \(userName)?")
                }

                if let errorMessage {
                    Section {
                        Text(errorMessage)
                            .foregroundStyle(Color.Theme.danger)
                    }
                }
            }
            .navigationTitle("Report User")
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .alert("Thanks for the report", isPresented: $submitted) {
                Button("OK") { dismiss() }
            } message: {
                Text("Our team will review it.")
            }
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Cancel") { dismiss() }
                        .disabled(isSubmitting)
                }
                ToolbarItem(placement: .confirmationAction) {
                    Button("Submit") { submit() }
                        .disabled(reason.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty || isSubmitting)
                }
            }
        }
    }

    private func submit() {
        let submittedReason = reason.trimmingCharacters(in: .whitespacesAndNewlines)
        Task {
            isSubmitting = true
            errorMessage = nil
            do {
                try await onSubmit(submittedReason)
                submitted = true
            } catch {
                errorMessage = "Your report could not be submitted. Please try again."
            }
            isSubmitting = false
        }
    }
}
