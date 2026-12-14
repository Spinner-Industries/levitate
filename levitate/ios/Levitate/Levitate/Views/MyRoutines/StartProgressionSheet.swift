import SwiftUI
import AuthKit

struct StartProgressionSheet: View {
    let progression: Progression
    var onEnrolled: (ProgressionEnrollment) -> Void
    private let createEnrollment: (_ progressionId: String, _ startDate: String) async throws -> ProgressionEnrollment
    /// Set by onboarding's starter step (#2366): schedules week one from the
    /// start date and returns, instead of opening the enrollment screen.
    private let scheduleFirstWeek: ((ProgressionEnrollment, Date) async throws -> Void)?

    init(
        progression: Progression,
        enroll: @escaping (_ progressionId: String, _ startDate: String) async throws -> ProgressionEnrollment = {
            try await APIClient.shared.createProgressionEnrollment(progressionId: $0, startDate: $1)
        },
        scheduleFirstWeek: ((ProgressionEnrollment, Date) async throws -> Void)? = nil,
        onEnrolled: @escaping (ProgressionEnrollment) -> Void
    ) {
        self.progression = progression
        self.createEnrollment = enroll
        self.scheduleFirstWeek = scheduleFirstWeek
        self.onEnrolled = onEnrolled
    }

    @Environment(\.dismiss) private var dismiss

    @State private var startDate = Date()
    @State private var isSaving = false
    @State private var errorMessage: String?
    @State private var createdEnrollment: ProgressionEnrollment?
    @State private var showEnrollmentView = false

    private static let dateFormatter: DateFormatter = {
        let f = DateFormatter()
        f.dateFormat = "yyyy-MM-dd"
        return f
    }()

    var body: some View {
        NavigationStack {
            Form {
                Section("Program") {
                    Text(progression.name)
                        .foregroundStyle(.secondary)
                    HStack(spacing: 8) {
                        Text(progression.categoryLabel)
                            .font(.caption)
                            .padding(.horizontal, 8)
                            .padding(.vertical, 2)
                            .background(Color.Theme.accent.opacity(0.1))
                            .foregroundStyle(Color.Theme.accent)
                            .clipShape(Capsule())
                        Text(progression.difficulty)
                            .font(.caption)
                            .foregroundStyle(.secondary)
                        Text("·").foregroundStyle(.tertiary)
                        Text("\(progression.totalWeeks) weeks · \(progression.workoutsPerWeek)×/week")
                            .font(.caption)
                            .foregroundStyle(.secondary)
                    }
                }

                Section("Start Date") {
                    DatePicker(
                        "Start Date",
                        selection: $startDate,
                        displayedComponents: .date
                    )
                    .datePickerStyle(.graphical)
                }

                if let msg = errorMessage {
                    Section {
                        Text(msg)
                            .foregroundStyle(Color.Theme.danger)
                            .font(.subheadline)
                    }
                }
            }
            .navigationTitle("Start Program")
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Cancel") { dismiss() }
                }
                ToolbarItem(placement: .confirmationAction) {
                    Button("Start") {
                        Task { await enroll() }
                    }
                    .disabled(isSaving)
                }
            }
            .navigationDestination(isPresented: $showEnrollmentView) {
                if let enrollment = createdEnrollment {
                    ProgressionEnrollmentView(
                        progression: progression,
                        enrollment: enrollment,
                        onDeleted: { _ in dismiss() }
                    )
                    .toolbar {
                        ToolbarItem(placement: .topBarTrailing) {
                            Button("Done") {
                                onEnrolled(enrollment)
                                dismiss()
                            }
                        }
                    }
                }
            }
        }
    }

    private func enroll() async {
        isSaving = true
        errorMessage = nil
        let dateString = Self.dateFormatter.string(from: startDate)
        do {
            // A retry after week one failed to schedule reuses the enrollment.
            let enrollment: ProgressionEnrollment
            if let createdEnrollment, scheduleFirstWeek != nil {
                enrollment = createdEnrollment
            } else {
                enrollment = try await createEnrollment(progression.id, dateString)
            }
            if let scheduleFirstWeek {
                createdEnrollment = enrollment
                try await scheduleFirstWeek(enrollment, startDate)
                onEnrolled(enrollment)
                dismiss()
                return
            }
            await MainActor.run {
                createdEnrollment = enrollment
                showEnrollmentView = true
                isSaving = false
            }
        } catch {
            await MainActor.run {
                errorMessage = "Could not start program. Please try again."
                isSaving = false
            }
        }
    }
}
