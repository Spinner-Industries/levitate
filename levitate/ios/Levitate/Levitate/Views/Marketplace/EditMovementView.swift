import SwiftUI
import AuthKit

struct EditMovementView: View {
    @Environment(\.dismiss) private var dismiss

    let movement: Movement
    var onSaved: (Movement) -> Void

    @State private var name: String
    @State private var category: String
    @State private var selectedMuscles: [SelectedMuscle]
    @State private var muscles = LoadState<[Muscle]>()
    @State private var showMusclePicker = false
    @State private var icon: String
    @State private var notes: String
    @State private var photo = EditedPhoto()
    @State private var showCamera = false
    @State private var isSubmitting = false
    @State private var errorMessage: String?

    private let categories = ["Push", "Pull", "Legs", "Core", "Cardio", "Olympic", "Other"]

    private var selectedNames: Set<String> { Set(selectedMuscles.map(\.name)) }

    init(movement: Movement, onSaved: @escaping (Movement) -> Void) {
        self.movement = movement
        self.onSaved = onSaved
        _name = State(initialValue: movement.name)
        _category = State(initialValue: movement.category)
        _selectedMuscles = State(initialValue: movement.muscleLinks.map {
            SelectedMuscle(name: $0.name, isPrimary: $0.isPrimary)
        })
        _icon = State(initialValue: movement.icon)
        _notes = State(initialValue: movement.notes ?? "")
    }

    var body: some View {
        NavigationStack {
            Form {
                Section("Movement") {
                    TextField("Name", text: $name)
                    Picker("Category", selection: $category) {
                        ForEach(categories, id: \.self) { Text($0) }
                    }
                }

                Section {
                    ForEach($selectedMuscles) { $muscle in
                        HStack {
                            Text(muscle.name)
                            Spacer()
                            Button(muscle.isPrimary ? "Primary" : "Secondary") {
                                muscle.isPrimary.toggle()
                            }
                            .buttonStyle(.bordered)
                            .controlSize(.small)
                            .tint(muscle.isPrimary ? .primary : .secondary)
                        }
                    }
                    .onDelete { selectedMuscles.remove(atOffsets: $0) }

                    LoadStateView(muscles, failedTitle: "Couldn't Load Muscles", retry: loadMuscles) { _ in
                        addMuscleButton
                    } empty: {
                        addMuscleButton.disabled(true)
                    }
                } header: {
                    Text("Muscles Targeted")
                } footer: {
                    Text("Tap Primary / Secondary to toggle each muscle's role.")
                }

                Section {
                    MovementIconPicker(selection: $icon)
                } header: {
                    Text("Icon")
                }

                Section("Photo") {
                    if photo.loadFailed && photo.data == nil {
                        Text("The current photo couldn't be loaded. It stays unless you choose another.")
                            .foregroundStyle(.secondary)
                            .font(.subheadline)
                    }
                    PhotoPickerView(
                        photoData: $photo.data,
                        searchQuery: name,
                        onRequestCamera: { showCamera = true }
                    )
                }

                Section("Notes (optional)") {
                    TextField("Any notes about this movement", text: $notes, axis: .vertical)
                        .lineLimit(3...6)
                }

                if let errorMessage {
                    Section {
                        Text(errorMessage).foregroundStyle(Color.Theme.danger)
                    }
                }
            }
            .navigationTitle("Edit Movement")
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarLeading) {
                    Button("Cancel") { dismiss() }
                }
                ToolbarItem(placement: .topBarTrailing) {
                    Button("Save") { submit() }
                        .disabled(name.trimmingCharacters(in: .whitespaces).isEmpty || isSubmitting)
                }
            }
            .sheet(isPresented: $showMusclePicker) {
                MuscleSelectorSheet(
                    muscles: muscles.value ?? [],
                    selected: selectedNames
                ) { muscle in
                    selectedMuscles.append(SelectedMuscle(name: muscle.name, isPrimary: true))
                }
            }
            .fullScreenCover(isPresented: $showCamera) {
                CameraPickerView { image in
                    photo.data = image.jpegData(compressionQuality: 0.7)
                }
            }
            .task { await loadMuscles() }
            .task { await loadCurrentPhoto() }
        }
    }

    private var addMuscleButton: some View {
        Button {
            showMusclePicker = true
        } label: {
            Label("Add Muscle", systemImage: "plus")
        }
    }

    private func loadMuscles() async {
        muscles.begin()
        do {
            muscles.finish(.success(try await APIClient.shared.fetchMuscles()))
        } catch {
            muscles.finish(.failure(error))
        }
    }

    private func loadCurrentPhoto() async {
        guard movement.hasPhoto, photo.data == nil,
              let url = URL(string: AuthKit.config.apiBaseURL + "/movements/\(movement.id)/photo") else { return }
        do {
            photo.finishLoad(.success(try await EditedPhoto.fetch(from: url)))
        } catch {
            photo.finishLoad(.failure(error))
        }
    }

    private func submit() {
        isSubmitting = true
        errorMessage = nil
        let muscleLinks = selectedMuscles.map(\.muscleLink)
        let notesValue = notes.trimmingCharacters(in: .whitespaces)

        Task {
            do {
                let updated = try await APIClient.shared.adminUpdateMovement(
                    id: movement.id,
                    name: name.trimmingCharacters(in: .whitespaces),
                    category: category,
                    muscleLinks: muscleLinks,
                    icon: icon.trimmingCharacters(in: .whitespaces),
                    notes: notesValue.isEmpty ? nil : notesValue,
                    photoData: photo.data,
                    updatePhoto: photo.isChanged
                )
                await MainActor.run {
                    onSaved(updated)
                    dismiss()
                }
            } catch {
                await MainActor.run {
                    errorMessage = "Failed to save. Please try again."
                    isSubmitting = false
                }
            }
        }
    }
}
