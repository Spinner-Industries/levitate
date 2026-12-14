import SwiftUI
import AuthKit
import UIKit

// MARK: - Rest Duration Edit Sheet

struct RestDurationEditSheet: View {
    let exercise: WorkoutExercise
    let defaultRestDuration: Int
    var onSaved: (Int?) -> Void

    @Environment(\.dismiss) private var dismiss
    @State private var durationText: String

    init(exercise: WorkoutExercise, defaultRestDuration: Int, onSaved: @escaping (Int?) -> Void) {
        self.exercise = exercise
        self.defaultRestDuration = defaultRestDuration
        self.onSaved = onSaved
        // Start empty so tests can type without needing to clear a pre-filled value;
        // the current duration is visible via the placeholder and footer.
        _durationText = State(initialValue: "")
    }

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    TextField(
                        "",
                        text: $durationText,
                        prompt: Text("\(exercise.restDuration ?? defaultRestDuration)")
                    )
                    .keyboardType(.numberPad)
                    .accessibilityIdentifier("restDurationField")
                } header: {
                    Text("Rest Duration (seconds)")
                } footer: {
                    if let current = exercise.restDuration {
                        Text("Currently \(current)s. Enter 0 to reset to the workout default (\(defaultRestDuration)s).")
                    } else {
                        Text("Currently using workout default (\(defaultRestDuration)s). Enter a value to override.")
                    }
                }
            }
            .navigationTitle("Rest Duration")
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarLeading) {
                    Button("Cancel") { dismiss() }
                }
                ToolbarItem(placement: .topBarTrailing) {
                    Button("Save") {
                        if durationText.isEmpty {
                            dismiss()
                            return
                        }
                        guard let seconds = Int(durationText), seconds >= 0 else { return }
                        onSaved(seconds > 0 ? seconds : nil)
                        dismiss()
                    }
                    .fontWeight(.semibold)
                }
            }
        }
        .presentationDetents([.height(260)])
    }
}

// MARK: - Group Rest Edit Sheet

/// A superset rest being edited mid-workout: the pane's id and the rest the
/// workout planned for it.
struct GroupRestEdit: Identifiable {
    let restID: String
    let planned: Int
    /// What the pane runs now: the session's value, else `planned`.
    let current: Int

    var id: String { restID }
}

/// Edits a superset's rest (between exercises, or between rounds) for the
/// session. Unlike an exercise's own rest, 0 here means no rest: a superset
/// often plans none between exercises.
struct GroupRestEditSheet: View {
    let edit: GroupRestEdit
    var onSaved: (Int) -> Void

    @Environment(\.dismiss) private var dismiss
    @State private var durationText = ""

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    TextField("", text: $durationText, prompt: Text("\(edit.current)"))
                        .keyboardType(.numberPad)
                        .accessibilityIdentifier("groupRestDurationField")
                } header: {
                    Text("Rest Duration (seconds)")
                } footer: {
                    Text(GroupRestEditCopy.footer(current: edit.current, planned: edit.planned))
                }
            }
            .navigationTitle("Rest Duration")
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarLeading) {
                    Button("Cancel") { dismiss() }
                }
                ToolbarItem(placement: .topBarTrailing) {
                    Button("Save") {
                        if let seconds = Int(durationText), seconds >= 0 { onSaved(seconds) }
                        dismiss()
                    }
                    .fontWeight(.semibold)
                }
            }
        }
        .presentationDetents([.height(260)])
    }
}

enum GroupRestEditCopy {
    static func footer(current: Int, planned: Int) -> String {
        let now = current == planned ? "Currently \(current)s." : "Currently \(current)s; the workout plans \(planned)s."
        return now + " Applies for the rest of this workout."
    }
}

// MARK: - Session Notes Sheet

struct SessionNotesSheet: View {
    @Binding var notes: String
    var title = "Session Notes"
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        NavigationStack {
            TextEditor(text: $notes)
                .padding()
                .navigationTitle(title)
                .bugReportToolbarItem()
                .navigationBarTitleDisplayMode(.inline)
                .toolbar {
                    ToolbarItem(placement: .topBarTrailing) {
                        Button("Done") { dismiss() }
                            .fontWeight(.semibold)
                    }
                }
        }
        .presentationDetents([.medium, .large])
    }
}

// MARK: - Band Picker Sheet

struct BandPickerSheet: View {
    @Binding var brand: String
    @Binding var color: String
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        NavigationStack {
            VStack(spacing: 20) {
                Picker("Brand", selection: $brand) {
                    Text("Theraband").tag("Theraband")
                    Text("Rogue").tag("Rogue")
                }
                .pickerStyle(.segmented)
                .padding(.horizontal)
                .onChange(of: brand) { _, newBrand in
                    color = bandsForBrand(newBrand).first?.name ?? ""
                }

                LazyVGrid(columns: Array(repeating: GridItem(.flexible()), count: 4), spacing: 16) {
                    ForEach(bandsForBrand(brand), id: \.name) { band in
                        let isSelected = color == band.name
                        Button {
                            color = band.name
                        } label: {
                            VStack(spacing: 5) {
                                ZStack {
                                    Circle()
                                        .fill(band.swatchColor)
                                        .frame(width: 52, height: 52)
                                    if isSelected {
                                        Circle()
                                            .stroke(Color.Theme.accent, lineWidth: 3)
                                            .frame(width: 58, height: 58)
                                    }
                                }
                                Text(band.name)
                                    .font(.caption.weight(isSelected ? .bold : .regular))
                                    .foregroundStyle(.primary)
                                Text(band.difficulty)
                                    .font(.system(size: 9))
                                    .foregroundStyle(.secondary)
                                    .multilineTextAlignment(.center)
                            }
                        }
                        .buttonStyle(.plain)
                    }
                }
                .padding(.horizontal)

                Spacer()
            }
            .padding(.top)
            .navigationTitle("Select Band")
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarTrailing) {
                    Button("Done") { dismiss() }
                        .fontWeight(.semibold)
                }
            }
        }
        .presentationDetents([.medium])
    }
}
