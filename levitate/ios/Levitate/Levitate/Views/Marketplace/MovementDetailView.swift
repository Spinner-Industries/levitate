import SwiftUI
import AuthKit

struct MovementDetailView: View {
    @EnvironmentObject var userSession: UserSession
    @Environment(\.dismiss) private var dismiss

    let movement: Movement
    var onUpdated: (Movement) -> Void = { _ in }
    var onDeleted: () -> Void = {}

    @State private var showEdit = false
    @State private var showDeleteConfirm = false
    @State private var deleteError: Error?
    @State private var showFlag = false
    @State private var current: Movement

    init(movement: Movement, onUpdated: @escaping (Movement) -> Void = { _ in }, onDeleted: @escaping () -> Void = {}) {
        self.movement = movement
        self.onUpdated = onUpdated
        self.onDeleted = onDeleted
        _current = State(initialValue: movement)
    }

    private var photoURL: URL? {
        guard current.hasPhoto else { return nil }
        return URL(string: AuthKit.config.apiBaseURL + "/movements/\(current.id)/photo")
    }

    private var primaryMuscles: [String] {
        current.muscleLinks.filter(\.isPrimary).map(\.name)
    }

    private var secondaryMuscles: [String] {
        current.muscleLinks.filter { !$0.isPrimary }.map(\.name)
    }

    var body: some View {
        screenContent.diagnosticsScreen("MovementDetail")
    }

    @ViewBuilder private var screenContent: some View {
        List {
            if let url = photoURL {
                Section {
                    AsyncImage(url: url) { phase in
                        switch phase {
                        case .success(let image):
                            image.resizable().scaledToFit()
                        default:
                            Color.secondary.opacity(0.1)
                                .frame(height: 200)
                                .overlay(ProgressView())
                        }
                    }
                    .frame(maxWidth: .infinity)
                    .clipShape(RoundedRectangle(cornerRadius: 8))
                    .listRowInsets(EdgeInsets())
                }
            }

            PoseFigureSection(pose: current.pose, name: current.name)

            MuscleDiagramSection(movement: current)

            Section("Details") {
                LabeledContent("Category", value: current.category)
                if !primaryMuscles.isEmpty {
                    LabeledContent("Primary Muscles", value: primaryMuscles.joined(separator: ", "))
                } else if !current.muscleTargeted.isEmpty {
                    LabeledContent("Muscles", value: current.muscleTargeted.joined(separator: ", "))
                }
                if !secondaryMuscles.isEmpty {
                    LabeledContent("Secondary Muscles", value: secondaryMuscles.joined(separator: ", "))
                }
            }

            if let notes = current.notes, !notes.isEmpty {
                Section("Notes") {
                    Text(notes)
                        .foregroundStyle(.secondary)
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
                Section("How to Do It") {
                    ForEach(Array(steps.enumerated()), id: \.offset) { index, step in
                        Text("\(index + 1). \(step)")
                    }
                }
            }

            let cues = Movement.listItems(current.cues)
            if !cues.isEmpty {
                Section("Cues") {
                    ForEach(cues, id: \.self) { cue in
                        Label(cue, systemImage: "checkmark.circle")
                    }
                }
            }

            let mistakes = Movement.listItems(current.commonMistakes)
            if !mistakes.isEmpty {
                Section("Common Mistakes") {
                    ForEach(mistakes, id: \.self) { mistake in
                        Label(mistake, systemImage: "exclamationmark.triangle")
                    }
                }
            }

            if userSession.isAdmin {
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
            if userSession.isAdmin {
                ToolbarItem(placement: .topBarTrailing) {
                    Button("Edit") { showEdit = true }
                }
            }
            if !current.isCustom {
                ToolbarItem(placement: .topBarTrailing) {
                    Button {
                        showFlag = true
                    } label: {
                        Label("Flag", systemImage: "flag")
                    }
                }
            }
        }
        .sheet(isPresented: $showFlag) {
            FlagCatalogItemSheet(itemName: current.name) { reason in
                try await APIClient.shared.flagMovement(id: current.id, reason: reason)
            }
        }
        .sheet(isPresented: $showEdit) {
            EditMovementView(movement: current) { updated in
                current = updated
                onUpdated(updated)
            }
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
        .errorAlert("Couldn't Delete Movement", error: $deleteError)
    }

    private func deleteMovement() {
        Task {
            deleteError = await ItemDeletion.run {
                try await APIClient.shared.adminDeleteMovement(id: current.id)
            } onDeleted: {
                onDeleted()
                dismiss()
            }
        }
    }
}
