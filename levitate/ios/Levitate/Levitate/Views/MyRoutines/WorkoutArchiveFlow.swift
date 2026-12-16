import SwiftUI
import AuthKit

/// A workout the user asked to archive, from the library or its detail.
struct ArchiveRequest: Identifiable, Equatable {
    let id: String
    let rootId: String
    let name: String

    init(id: String, rootId: String, name: String) {
        self.id = id
        self.rootId = rootId
        self.name = name
    }

    init(_ workout: Workout) {
        self.init(id: workout.id, rootId: workout.rootId, name: workout.name)
    }
}

extension View {
    /// Archives the requested workout. When plans still hold it, a
    /// confirmation lists them and offers to unschedule and archive; any
    /// other failure is an error alert. onArchived gets the archived workout.
    func archiveWorkoutFlow(_ request: Binding<ArchiveRequest?>, onArchived: @escaping (Workout) -> Void) -> some View {
        modifier(WorkoutArchiveFlow(request: request, onArchived: onArchived))
    }
}

private struct WorkoutArchiveFlow: ViewModifier {
    @Binding var request: ArchiveRequest?
    let onArchived: (Workout) -> Void
    @State private var blocked: (request: ArchiveRequest, blocked: ArchiveBlocked)?
    @State private var error: Error?

    func body(content: Content) -> some View {
        content
            .task(id: request) {
                guard let request else { return }
                await archive(request, unschedule: false)
                self.request = nil
            }
            .confirmationDialog(
                "\"\(blocked?.request.name ?? "")\" Is Still Planned",
                isPresented: Binding(get: { blocked != nil }, set: { if !$0 { blocked = nil } }),
                titleVisibility: .visible,
                presenting: blocked
            ) { held in
                Button("Unschedule and Archive", role: .destructive) {
                    Task { await archive(held.request, unschedule: true) }
                }
                Button("Cancel", role: .cancel) {}
            } message: { held in
                Text(held.blocked.blockers.map(\.label).joined(separator: "\n"))
            }
            .errorAlert("Couldn't Archive Workout", error: $error)
    }

    private func archive(_ request: ArchiveRequest, unschedule: Bool) async {
        do {
            let archived = try await APIClient.shared.archiveWorkout(id: request.id, unschedule: unschedule)
            blocked = nil
            onArchived(archived)
        } catch {
            if !unschedule, let held = ArchiveBlocked.from(error) {
                blocked = (request, held)
            } else {
                self.error = error
            }
        }
    }
}
