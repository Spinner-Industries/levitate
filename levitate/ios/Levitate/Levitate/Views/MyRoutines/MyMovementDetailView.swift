import SwiftUI
import AuthKit

struct MyMovementDetailView: View {
    @Environment(\.dismiss) private var dismiss

    let movement: Movement
    var onUpdated: (Movement) -> Void
    var onDeleted: () -> Void

    @State private var current: Movement
    @State private var showEdit = false
    @State private var showDeleteConfirm = false
    @State private var showSubmitConfirm = false
    @State private var isSubmitting = false
    @State private var submitError: Error?
    @State private var deleteError: Error?

    init(movement: Movement, onUpdated: @escaping (Movement) -> Void, onDeleted: @escaping () -> Void) {
        self.movement = movement
        self.onUpdated = onUpdated
        self.onDeleted = onDeleted
        _current = State(initialValue: movement)
    }

    private var photoURL: URL? {
        guard current.hasPhoto else { return nil }
        return URL(string: AuthKit.config.apiBaseURL + "/movements/\(current.id)/photo")
    }

    private var canSubmit: Bool {
        current.catalogStatus == "private" || current.catalogStatus == "rejected"
    }

    var body: some View {
        List {
            if let url = photoURL {
                Section {
                    AsyncImage(url: url) { phase in
                        switch phase {
                        case .success(let image): image.resizable().scaledToFit()
                        default: Color.secondary.opacity(0.1).frame(height: 200).overlay(ProgressView())
                        }
                    }
                    .frame(maxWidth: .infinity)
                    .clipShape(RoundedRectangle(cornerRadius: 8))
                    .listRowInsets(EdgeInsets())
                }
            }

            PoseFigureSection(pose: current.pose, name: current.name)

            MuscleDiagramSection(movement: current)

            Section("Status") {
                HStack {
                    Text("Catalog Status")
                    Spacer()
                    CatalogStatusBadge(status: current.catalogStatus)
                }
                if let note = current.catalogNote, !note.isEmpty {
                    VStack(alignment: .leading, spacing: 4) {
                        Text("Reviewer Note").font(.caption).foregroundStyle(.secondary)
                        Text(note)
                    }
                }
            }

            Section("Details") {
                LabeledContent("Category", value: current.category)
                if !current.muscleTargeted.isEmpty {
                    LabeledContent("Muscles", value: current.muscleTargeted.joined(separator: ", "))
                }
            }

            if let notes = current.notes, !notes.isEmpty {
                Section("Notes") {
                    Text(notes).foregroundStyle(.secondary)
                }
            }

            if let urlStr = current.videoURL, let url = URL(string: urlStr) {
                Section("Video") {
                    Link("Watch Video", destination: url)
                }
            } else if let url = current.youtubeSearchURL {
                Section("Video") {
                    Link(destination: url) {
                        Label("Search on YouTube", systemImage: "play.rectangle")
                    }
                }
            }

            if let steps = current.instructions, !steps.isEmpty {
                Section("Coaching Cues") {
                    ForEach(Array(steps.enumerated()), id: \.offset) { index, cue in
                        Text("\(index + 1). \(cue)")
                    }
                }
            }

            if canSubmit {
                Section {
                    Button {
                        showSubmitConfirm = true
                    } label: {
                        Label("Submit for Catalog Review", systemImage: "arrow.up.circle")
                    }
                    .disabled(isSubmitting)
                } footer: {
                    Text("Once submitted, an admin will review your movement for inclusion in the public catalog.")
                }
            }

            if current.catalogStatus == "pending" {
                Section {
                    Label("Pending review by an admin.", systemImage: "clock")
                        .foregroundStyle(.secondary)
                }
            }

            if current.catalogStatus != "approved" {
                Section {
                    Button(role: .destructive) {
                        showDeleteConfirm = true
                    } label: {
                        Label("Delete Movement", systemImage: "trash")
                    }
                }
            }
        }
        .navigationTitle(current.name)
        .bugReportToolbarItem()
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            if current.catalogStatus != "approved" {
                ToolbarItem(placement: .topBarTrailing) {
                    Button("Edit") { showEdit = true }
                }
            }
        }
        .sheet(isPresented: $showEdit) {
            EditMyMovementView(movement: current) { updated in
                current = updated
                onUpdated(updated)
            }
        }
        .confirmationDialog(
            "Submit \"\(current.name)\" for catalog review?",
            isPresented: $showSubmitConfirm,
            titleVisibility: .visible
        ) {
            Button("Submit") { submitForReview() }
        } message: {
            Text("An admin will review your movement. You can still edit it while it's pending.")
        }
        .confirmationDialog(
            "Delete \"\(current.name)\"?",
            isPresented: $showDeleteConfirm,
            titleVisibility: .visible
        ) {
            Button("Delete", role: .destructive) { deleteMovement() }
        } message: {
            Text("This cannot be undone.")
        }
        .errorAlert("Couldn't Submit Movement", error: $submitError)
        .errorAlert("Couldn't Delete Movement", error: $deleteError)
    }

    private func submitForReview() {
        isSubmitting = true
        Task {
            do {
                let updated = try await APIClient.shared.submitMovement(id: current.id)
                await MainActor.run {
                    current = updated
                    onUpdated(updated)
                    isSubmitting = false
                }
            } catch {
                await MainActor.run {
                    isSubmitting = false
                    submitError = error
                }
            }
        }
    }

    /// Leaves the list only once the API has deleted it.
    private func deleteMovement() {
        Task {
            do {
                try await APIClient.shared.deleteMyMovement(id: current.id)
                await MainActor.run {
                    onDeleted()
                    dismiss()
                }
            } catch {
                await MainActor.run { deleteError = error }
            }
        }
    }
}
