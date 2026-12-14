import SwiftUI
import AuthKit

/// A workout's version history: each version's author, the app's stated reason
/// for its adjustments, what changed, and a revert to any earlier version.
struct WorkoutVersionHistoryView: View {
    let workoutId: String
    /// Called with the new current version's id after a revert.
    let onReverted: (String) -> Void

    @State private var versions: [WorkoutVersion] = []
    @State private var isLoading = false
    @State private var versionToRevert: WorkoutVersion?
    @State private var revertError: String?

    private static let dateFormatter: DateFormatter = {
        let f = DateFormatter()
        f.dateStyle = .medium
        f.timeStyle = .short
        return f
    }()

    var body: some View {
        Group {
            if isLoading && versions.isEmpty {
                ProgressView().frame(maxWidth: .infinity, maxHeight: .infinity)
            } else if versions.isEmpty {
                ContentUnavailableView("No Versions", systemImage: "clock.arrow.circlepath")
            } else {
                List(versions) { version in
                    versionRow(version)
                }
                .listStyle(.insetGrouped)
            }
        }
        .navigationTitle("Versions")
        .bugReportToolbarItem()
        .navigationBarTitleDisplayMode(.inline)
        .task { await load() }
        .refreshable { await load() }
        .confirmationDialog(
            "Revert to Version \(versionToRevert?.version ?? 0)?",
            isPresented: Binding(get: { versionToRevert != nil }, set: { if !$0 { versionToRevert = nil } }),
            titleVisibility: .visible,
            presenting: versionToRevert
        ) { version in
            Button("Revert") { revert(to: version) }
            Button("Cancel", role: .cancel) {}
        } message: { _ in
            Text("This saves a new version with the earlier workout. Nothing in the history is deleted.")
        }
        .alert("Could Not Revert", isPresented: Binding(get: { revertError != nil }, set: { if !$0 { revertError = nil } })) {
            Button("OK", role: .cancel) {}
        } message: { Text(revertError ?? "") }
    }

    private func versionRow(_ version: WorkoutVersion) -> some View {
        VStack(alignment: .leading, spacing: 6) {
            HStack(spacing: 6) {
                Text("v\(version.version)")
                    .font(.caption2.weight(.semibold))
                    .padding(.horizontal, 6)
                    .padding(.vertical, 2)
                    .background(Color.Theme.accent.opacity(0.12))
                    .foregroundStyle(Color.Theme.accent)
                    .clipShape(Capsule())
                Label(version.authorLabel,
                      systemImage: version.isEngineChange ? "wand.and.stars" : "person")
                    .font(.subheadline.weight(.semibold))
                Spacer()
                if version.isCurrent {
                    Text("Current")
                        .font(.caption.weight(.semibold))
                        .foregroundStyle(Color.Theme.success)
                }
            }
            if let date = version.parsedDate {
                Text(Self.dateFormatter.string(from: date))
                    .font(.caption)
                    .foregroundStyle(.secondary)
            }
            if let reason = version.reason, !reason.isEmpty {
                Text(reason).font(.subheadline)
            }
            ForEach(version.changes, id: \.self) { change in
                Text(change.summary)
                    .font(.caption)
                    .foregroundStyle(.secondary)
            }
            if !version.isCurrent {
                Button("Revert to This Version") { versionToRevert = version }
                    .font(.caption.weight(.semibold))
                    .buttonStyle(.borderless)
            }
        }
        .padding(.vertical, 2)
    }

    private func revert(to version: WorkoutVersion) {
        Task {
            do {
                let current = versions.first(where: \.isCurrent)?.id ?? workoutId
                let reverted = try await APIClient.shared.revertWorkout(workoutId: current, toVersion: version.version)
                await load()
                await MainActor.run { onReverted(reverted.id) }
            } catch APIError.conflict(let msg) {
                await MainActor.run { revertError = msg }
            } catch {
                await MainActor.run { revertError = "Could not revert. Please try again." }
            }
        }
    }

    private func load() async {
        isLoading = true
        versions = (try? await APIClient.shared.fetchWorkoutVersions(workoutId: workoutId)) ?? versions
        isLoading = false
    }
}
