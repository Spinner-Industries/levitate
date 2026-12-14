import SwiftUI
import AuthKit

struct EnrolledItem: Identifiable, Hashable {
    var id: String { enrollment.id }
    let progression: Progression
    var enrollment: ProgressionEnrollment
}

/// The user's own progressions and the programs they are enrolled in.
struct MyProgressionsLibrary {
    var custom: [Progression] = []
    var enrolled: [EnrolledItem] = []

    var isEmpty: Bool { custom.isEmpty && enrolled.isEmpty }

    /// Any fetch failing fails the load, so a missing enrollment is never
    /// quietly dropped from the list.
    static func fetch() async throws -> MyProgressionsLibrary {
        async let fetchCustom = APIClient.shared.fetchMyProgressions()
        async let fetchEnrollments = APIClient.shared.fetchProgressionEnrollments()
        let (custom, enrollments) = try await (fetchCustom, fetchEnrollments)

        // Fetch progression details for each enrollment concurrently.
        var items: [EnrolledItem] = []
        try await withThrowingTaskGroup(of: EnrolledItem.self) { group in
            for enrollment in enrollments {
                group.addTask {
                    let progression = try await APIClient.shared.fetchProgression(id: enrollment.progressionId)
                    return EnrolledItem(progression: progression, enrollment: enrollment)
                }
            }
            for try await item in group {
                items.append(item)
            }
        }
        // Sort by enrollment creation date (newest first, preserving server order).
        items.sort { $0.enrollment.createdAt > $1.enrollment.createdAt }
        return MyProgressionsLibrary(custom: custom, enrolled: items)
    }
}

struct MyProgressionsView: View {
    @State private var library = LoadState<MyProgressionsLibrary>()
    @State private var showAdd = false
    @State private var deleteError: Error?
    // Bumped when a delete fails: rebuilds the List, whose swipe already took the row away.
    @State private var listVersion = 0
    @Environment(AppNavigation.self) private var navigation: AppNavigation?
    private let fetchLibrary: () async throws -> MyProgressionsLibrary

    init(fetchLibrary: @escaping () async throws -> MyProgressionsLibrary = MyProgressionsLibrary.fetch) {
        self.fetchLibrary = fetchLibrary
    }

    var body: some View {
        NavigationStack {
            LoadStateView(library, failedTitle: "Couldn't Load Progressions", retry: load) { library in
                List {
                    if !library.enrolled.isEmpty {
                        Section {
                            ForEach(library.enrolled) { item in
                                NavigationLink(destination:
                                    ProgressionEnrollmentView(
                                        progression: item.progression,
                                        enrollment: item.enrollment,
                                        onDeleted: { id in
                                            editLibrary { $0.enrolled.removeAll { $0.enrollment.id == id } }
                                        }
                                    )
                                ) {
                                    enrolledRow(item)
                                }
                            }
                        } header: {
                            SectionHeader("Enrolled Programs", systemImage: "checkmark.circle")
                        }
                    }

                    if !library.custom.isEmpty {
                        Section {
                            ForEach(library.custom) { progression in
                                NavigationLink(value: progression) {
                                    progressionRow(progression)
                                }
                            }
                            .onDelete { offsets in
                                deleteProgressions(offsets.map { library.custom[$0] })
                            }
                        } header: {
                            SectionHeader("My Progressions", systemImage: AppIcon.progression.systemImage)
                        }
                    }
                }
                .id(listVersion)
                .listStyle(.insetGrouped)
            } empty: {
                ContentUnavailableView {
                    Label("No Progressions", systemImage: AppIcon.progression.systemImage)
                } description: {
                    Text("Enroll in a program from the Library, or create your own progression.")
                } actions: {
                    Button("Browse the Library") { navigation?.browseLibrary(.progressions) }
                        .buttonStyle(.borderedProminent)
                    Button("Create") { showAdd = true }
                        .buttonStyle(.bordered)
                }
            }
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarTrailing) {
                    Button { showAdd = true } label: {
                        Image(systemName: "plus")
                    }
                }
            }
            .navigationDestination(for: Progression.self) { progression in
                ProgressionDetailView(
                    progression: progression,
                    onUpdated: { updated in
                        // Match on rootId: editing creates a new version (new id, same rootId).
                        editLibrary { library in
                            if let i = library.custom.firstIndex(where: { $0.rootId == updated.rootId }) {
                                library.custom[i] = updated
                            }
                        }
                    },
                    onDeleted: { rootId in
                        editLibrary { $0.custom.removeAll { $0.rootId == rootId } }
                    }
                )
            }
            .sheet(isPresented: $showAdd) {
                AddProgressionView { newProgression in
                    editLibrary { $0.custom.insert(newProgression, at: 0) }
                }
            }
            .errorAlert("Couldn't Delete Progression", error: $deleteError)
            .task { await load() }
        }
    }

    // MARK: - Row views

    private func enrolledRow(_ item: EnrolledItem) -> some View {
        VStack(alignment: .leading, spacing: 4) {
            HStack(spacing: 8) {
                if let icon = item.progression.icon {
                    MovementIconView(icon: icon, size: 24)
                }
                Text(item.progression.name).font(.body)
                Spacer()
                enrollmentStatusBadge(item.enrollment)
            }
            HStack(spacing: 8) {
                Text(item.progression.categoryLabel)
                    .font(.caption)
                    .padding(.horizontal, 8)
                    .padding(.vertical, 2)
                    .background(Color.Theme.accent.opacity(0.1))
                    .foregroundStyle(Color.Theme.accent)
                    .clipShape(Capsule())
                Text(item.progression.difficulty)
                    .font(.caption)
                    .foregroundStyle(.secondary)
                Text("·").foregroundStyle(.tertiary)
                Text("Week \(item.enrollment.lastScheduledWeek)/\(item.progression.totalWeeks)")
                    .font(.caption)
                    .foregroundStyle(.secondary)
            }
        }
        .padding(.vertical, 2)
    }

    @ViewBuilder
    private func enrollmentStatusBadge(_ enrollment: ProgressionEnrollment) -> some View {
        switch enrollment.status {
        case "active":
            Text("Active")
                .font(.caption2)
                .fontWeight(.semibold)
                .padding(.horizontal, 6)
                .padding(.vertical, 2)
                .background(Color.Theme.success.opacity(0.12))
                .foregroundStyle(Color.Theme.success)
                .clipShape(Capsule())
        case "completed":
            Text("Done")
                .font(.caption2)
                .fontWeight(.semibold)
                .padding(.horizontal, 6)
                .padding(.vertical, 2)
                .background(Color.secondary.opacity(0.12))
                .foregroundStyle(.secondary)
                .clipShape(Capsule())
        case "paused":
            Text("Paused")
                .font(.caption2)
                .fontWeight(.semibold)
                .padding(.horizontal, 6)
                .padding(.vertical, 2)
                .background(Color.Theme.warning.opacity(0.12))
                .foregroundStyle(Color.Theme.warning)
                .clipShape(Capsule())
        default:
            EmptyView()
        }
    }

    private func progressionRow(_ progression: Progression) -> some View {
        VStack(alignment: .leading, spacing: 4) {
            HStack(spacing: 8) {
                if let icon = progression.icon {
                    MovementIconView(icon: icon, size: 24)
                }
                Text(progression.name).font(.body)
            }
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
                Text("\(progression.totalWeeks) weeks")
                    .font(.caption)
                    .foregroundStyle(.secondary)
            }
        }
        .padding(.vertical, 2)
    }

    // MARK: - Actions

    private func editLibrary(_ change: (inout MyProgressionsLibrary) -> Void) {
        library.edit(empty: MyProgressionsLibrary(), isEmpty: \.isEmpty, change)
    }

    /// Rows go only once the API has deleted them; a failure leaves the row.
    private func deleteProgressions(_ toDelete: [Progression]) {
        Task {
            let result = await ListDeletion.run(toDelete) { try await APIClient.shared.deleteProgression(id: $0.id) }
            editLibrary { $0.custom.removeAll { result.deleted.contains($0.id) } }
            deleteError = result.error
            if result.error != nil { listVersion += 1 }
        }
    }

    private func load() async {
        library.begin()
        do {
            library.finish(.success(try await fetchLibrary()), isEmpty: \.isEmpty)
        } catch {
            library.finish(.failure(error), isEmpty: \.isEmpty)
        }
    }
}
