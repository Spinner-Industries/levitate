import SwiftUI

/// The optional pre-session readiness check-in (ADR 031 Task 9). One tap per
/// question; Start with nothing selected skips it, and "Don't ask again" turns
/// it off for good (it can be turned back on in Settings).
struct ReadinessCheckInSheet: View {
    @Binding var checkIn: ReadinessCheckIn

    @Environment(\.dismiss) private var dismiss
    @AppStorage(ReadinessCheckIn.enabledKey) private var isEnabled = true

    var body: some View {
        NavigationStack {
            ScrollView {
                VStack(spacing: 24) {
                    ForEach(ReadinessCheckIn.Question.allCases, id: \.self) { question in
                        questionRow(question)
                    }

                    Button {
                        dismiss()
                    } label: {
                        Text("Start Workout")
                            .frame(maxWidth: .infinity, minHeight: 32)
                    }
                    .buttonStyle(.borderedProminent)
                    .accessibilityIdentifier("readinessStart")

                    Button("Don't ask again") {
                        checkIn = ReadinessCheckIn()
                        isEnabled = false
                        dismiss()
                    }
                    .font(.footnote)
                }
                .padding()
            }
            .navigationTitle("Quick Check-In")
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Skip") {
                        checkIn = ReadinessCheckIn()
                        dismiss()
                    }
                }
            }
        }
        .presentationDetents([.large])
    }

    private func questionRow(_ question: ReadinessCheckIn.Question) -> some View {
        VStack(spacing: 8) {
            Text(question.prompt)
                .font(.headline)
                .multilineTextAlignment(.center)
            HStack(spacing: 6) {
                ForEach(ReadinessCheckIn.values, id: \.self) { value in
                    ratingButton(question, value: value)
                }
            }
            HStack {
                Text(question.anchors.low)
                Spacer()
                Text(question.anchors.high)
            }
            .font(.caption)
            .foregroundStyle(.secondary)
            .accessibilityHidden(true)
        }
    }

    private func ratingButton(_ question: ReadinessCheckIn.Question, value: Int) -> some View {
        let isSelected = checkIn[question] == value
        let anchor = value == 1 ? question.anchors.low : value == 5 ? question.anchors.high : nil
        return Button {
            checkIn.toggle(question, tapped: value)
        } label: {
            Text("\(value)")
                .font(.subheadline.monospacedDigit().weight(isSelected ? .bold : .regular))
                .foregroundStyle(isSelected ? Color.Theme.onTint : Color.primary)
                .frame(maxWidth: .infinity, minHeight: 44)
                .background(isSelected ? Color.Theme.accent : Color(.tertiarySystemFill))
                .clipShape(RoundedRectangle(cornerRadius: 8))
        }
        .buttonStyle(.plain)
        .accessibilityLabel(anchor.map { "\(question.title) \(value), \($0)" } ?? "\(question.title) \(value)")
        .accessibilityAddTraits(isSelected ? .isSelected : [])
    }
}
