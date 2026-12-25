import SwiftUI
import AuthKit

/// One engine suggestion on a workout that is not opted in to adaptive changes:
/// the reason, the suggested value pre-filled and editable,
/// one tap to accept (or apply an edited value), one tap to reject.
struct EngineSuggestionRow: View {
    let suggestion: EngineSuggestion
    var onDecided: () -> Void

    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    @State private var entry: String
    @State private var isSubmitting = false
    @State private var errorMessage: String?

    init(suggestion: EngineSuggestion, onDecided: @escaping () -> Void) {
        self.suggestion = suggestion
        self.onDecided = onDecided
        _entry = State(initialValue: suggestion.prefilled)
    }

    private var pending: SuggestionDecision? { suggestion.decision(for: entry) }

    /// At accessibility sizes "Now …", a 70-point value field and Accept can't
    /// share a line, so "Now …" takes its own and the field widens.
    static func stacksValueRow(at size: DynamicTypeSize) -> Bool {
        size.isAccessibilitySize
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack(alignment: .firstTextBaseline) {
                Label(suggestion.exerciseName, systemImage: "wand.and.stars")
                    .font(.subheadline.bold())
                Spacer()
                Button {
                    submit(.reject)
                } label: {
                    Image(systemName: "xmark")
                        .font(.caption.bold())
                        .foregroundStyle(.secondary)
                }
                .buttonStyle(.borderless)
                .accessibilityLabel("Reject suggestion")
            }
            Text(suggestion.reason)
                .font(.caption)
                .foregroundStyle(.secondary)
            if Self.stacksValueRow(at: dynamicTypeSize) {
                currentValue
                HStack {
                    valueField
                    unitAndAccept
                }
            } else {
                HStack {
                    currentValue
                    Spacer()
                    valueField
                        .frame(maxWidth: 70)
                    unitAndAccept
                }
            }
            if let errorMessage {
                Text(errorMessage).font(.caption).foregroundStyle(Color.Theme.danger)
            }
        }
        .disabled(isSubmitting)
    }

    private var currentValue: some View {
        Text("\(Text("Now").font(Theme.TypeScale.supporting).foregroundStyle(.secondary)) \(suggestion.label(suggestion.currentValue))")
            .font(Theme.TypeScale.number)
    }

    private var valueField: some View {
        TextField("Value", text: $entry)
            .keyboardType(suggestion.isWorkingSets ? .numberPad : .decimalPad)
            .multilineTextAlignment(.trailing)
            .textFieldStyle(.roundedBorder)
    }

    @ViewBuilder
    private var unitAndAccept: some View {
        if !suggestion.isWorkingSets, let unit = suggestion.unit {
            Text(unit).font(Theme.TypeScale.supporting).fixedSize()
        }
        Button(pending.map { $0 == .accept ? "Accept" : "Use this" } ?? "Accept") {
            if let pending { submit(pending) }
        }
        .buttonStyle(.borderedProminent)
        .controlSize(.small)
        .disabled(pending == nil)
    }

    private func submit(_ decision: SuggestionDecision) {
        isSubmitting = true
        errorMessage = nil
        Task {
            do {
                _ = try await APIClient.shared.decideSuggestion(id: suggestion.id, decision)
                await MainActor.run {
                    isSubmitting = false
                    onDecided()
                }
            } catch {
                await MainActor.run {
                    isSubmitting = false
                    errorMessage = "Couldn't save that. Pull to refresh and try again."
                }
            }
        }
    }
}
