import SwiftUI

/// Replaces the "Finish workout?" confirmation. Rating the session is the one
/// optional extra tap (ADR 031 Task 7): Save & Finish without a rating skips it,
/// and tapping the selected rating again clears it.
struct FinishWorkoutSheet: View {
    @Binding var sessionRPE: Int?
    let onSave: () -> Void

    @Environment(\.dismiss) private var dismiss

    var body: some View {
        NavigationStack {
            VStack(spacing: 20) {
                VStack(spacing: 10) {
                    Text(SessionEffort.prompt)
                        .font(.headline)
                    HStack(spacing: 4) {
                        ForEach(SessionEffort.values, id: \.self) { value in
                            ratingButton(value)
                        }
                    }
                    HStack {
                        ForEach([0, 5, 10], id: \.self) { value in
                            Text(SessionEffort.anchor(for: value) ?? "")
                                .frame(maxWidth: .infinity, alignment: value == 0 ? .leading : value == 10 ? .trailing : .center)
                        }
                    }
                    .font(.caption)
                    .foregroundStyle(.secondary)
                    .accessibilityHidden(true)
                }

                Button {
                    onSave()
                    dismiss()
                } label: {
                    Text("Save & Finish")
                        .frame(maxWidth: .infinity, minHeight: 32)
                }
                .buttonStyle(.borderedProminent)
                .accessibilityIdentifier("saveAndFinish")
                Spacer()
            }
            .padding()
            .navigationTitle("Finish workout?")
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Cancel") { dismiss() }
                }
            }
        }
        .presentationDetents([.medium])
    }

    private func ratingButton(_ value: Int) -> some View {
        let isSelected = sessionRPE == value
        return Button {
            sessionRPE = SessionEffort.toggled(sessionRPE, tapped: value)
        } label: {
            Text("\(value)")
                .font(.subheadline.monospacedDigit().weight(isSelected ? .bold : .regular))
                .foregroundStyle(isSelected ? Color.Theme.onTint : Color.primary)
                .frame(maxWidth: .infinity, minHeight: 44)
                .background(isSelected ? Color.Theme.accent : Color(.tertiarySystemFill))
                .clipShape(RoundedRectangle(cornerRadius: 8))
        }
        .buttonStyle(.plain)
        .accessibilityLabel(SessionEffort.anchor(for: value).map { "\(value), \($0)" } ?? "\(value)")
        .accessibilityAddTraits(isSelected ? .isSelected : [])
    }
}
