import SwiftUI
import AuthKit

/// A list section with a muscle diagram: one movement's, or the union of a
/// workout's movements under a "Muscles Worked" header. Adds nothing — no
/// section, no space — when there is no movement or none has muscle regions.
struct MuscleDiagramSection: View {
    let links: [MuscleLink]
    let title: String?

    @AppStorage(MuscleMapView.Gender.storageKey) private var gender: MuscleMapView.Gender = .male

    init(movement: Movement?) {
        links = movement?.muscleLinks ?? []
        title = nil
    }

    init(movements: [Movement]) {
        links = Movement.combinedMuscleLinks(movements)
        title = "Muscles Worked"
    }

    var body: some View {
        let regions = Movement.muscleRegions(links)
        let diagram = MuscleMapView(primary: regions.primary, secondary: regions.secondary, gender: gender)
        if !diagram.isHidden {
            let row = diagram
                .frame(maxWidth: .infinity, maxHeight: 240)
                .padding(.vertical, 8)
                .accessibilityElement(children: .ignore)
                .accessibilityLabel(Movement.muscleDiagramLabel(links))
            if let title {
                Section { row } header: { Text(title) }
            } else {
                Section { row }
            }
        }
    }
}

/// Movements loaded for the muscle diagrams (exercise detail screens, the
/// workout summary), kept for the session so the catalog is fetched once.
final class MovementCache {
    static let shared = MovementCache()

    private var loaded: [Movement] = []

    /// The exercise's movement, from the catalog or the user's own movements.
    func movement(for exercise: Exercise) async -> Movement? {
        guard let id = exercise.movementId else { return nil }
        return await movements(ids: [id]).first
    }

    /// The loaded movements among `ids`. Refetches once when any isn't loaded
    /// yet (a new or just-edited movement).
    func movements(ids: Set<String>) async -> [Movement] {
        if ids.isEmpty { return [] }
        if !ids.isSubset(of: Set(loaded.map(\.id))) {
            async let catalog = try? APIClient.shared.fetchMovements()
            async let mine = try? APIClient.shared.fetchMyMovements()
            let (c, m) = await (catalog, mine)
            if c != nil || m != nil {
                loaded = (c ?? []) + (m ?? [])
            }
        }
        return loaded.filter { ids.contains($0.id) }
    }
}
