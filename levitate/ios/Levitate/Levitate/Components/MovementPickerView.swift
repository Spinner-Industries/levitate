import SwiftUI
import AuthKit

/// The user's own movements and the catalog, as the picker lists them.
struct MovementPickerLibrary {
    var mine: [Movement] = []
    var catalog: [Movement] = []

    var isEmpty: Bool { mine.isEmpty && catalog.isEmpty }

    static func fetch() async throws -> MovementPickerLibrary {
        async let catalog = APIClient.shared.fetchMovements()
        async let mine = APIClient.shared.fetchMyMovements()
        let (c, m) = try await (catalog, mine)
        return MovementPickerLibrary(mine: m.filter { $0.catalogStatus != "rejected" }, catalog: c)
    }
}

/// Sheet that lets the user pick a movement from both the catalog and their own custom movements.
/// Present as a `.sheet` and handle the result in `onSelected`.
struct MovementPickerView: View {
    var onSelected: (Movement) -> Void

    @Environment(\.dismiss) private var dismiss
    @State private var library = LoadState<MovementPickerLibrary>()
    @State private var searchText = ""
    // The add sheet, with the name it opens with: the search, from "Create <query>".
    // An item rather than a flag plus a name, so the sheet can't read a stale name.
    @State private var newMovement: NewMovementRequest?
    @State private var createdMovement: Movement?
    private let fetchLibrary: () async throws -> MovementPickerLibrary

    init(
        fetchLibrary: @escaping () async throws -> MovementPickerLibrary = MovementPickerLibrary.fetch,
        onSelected: @escaping (Movement) -> Void
    ) {
        self.fetchLibrary = fetchLibrary
        self.onSelected = onSelected
    }

    private var myMovements: [Movement] { library.value?.mine ?? [] }
    private var catalogMovements: [Movement] { library.value?.catalog ?? [] }

    private var filteredMine: [Movement] {
        searchText.isEmpty ? myMovements
            : myMovements.filter { $0.name.localizedCaseInsensitiveContains(searchText) }
    }

    private var filteredCatalog: [Movement] {
        searchText.isEmpty ? catalogMovements
            : catalogMovements.filter { $0.name.localizedCaseInsensitiveContains(searchText) }
    }

    var body: some View {
        NavigationStack {
            LoadStateView(library, failedTitle: "Couldn't Load Movements", retry: load) { _ in
                if filteredMine.isEmpty && filteredCatalog.isEmpty {
                    noMatches
                } else {
                    List {
                        if !filteredMine.isEmpty {
                            Section("My Movements") {
                                ForEach(filteredMine) { movement in
                                    pickerRow(movement)
                                }
                            }
                        }
                        if !filteredCatalog.isEmpty {
                            Section("Catalog") {
                                ForEach(filteredCatalog) { movement in
                                    pickerRow(movement)
                                }
                            }
                        }
                    }
                    .listStyle(.insetGrouped)
                }
            } empty: {
                noMatches
            }
            .navigationTitle("Select Movement")
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .searchable(text: $searchText, prompt: "Search movements")
            .toolbar {
                ToolbarItem(placement: .topBarLeading) {
                    Button("Cancel") { dismiss() }
                }
                ToolbarItem(placement: .topBarTrailing) {
                    Button { addMovement() } label: {
                        Image(systemName: "plus")
                    }
                }
            }
            .sheet(item: $newMovement, onDismiss: {
                if let movement = createdMovement {
                    onSelected(movement)
                    dismiss()
                }
            }) { request in
                AddMyMovementView(initialName: request.name) { added in
                    createdMovement = added
                    library.edit(empty: MovementPickerLibrary(), isEmpty: \.isEmpty) { $0.mine.insert(added, at: 0) }
                }
            }
            .task { await load() }
        }
    }

    @ViewBuilder
    private var noMatches: some View {
        if searchText.isEmpty {
            VStack(spacing: 16) {
                Spacer()
                Image(systemName: AppIcon.movement.systemImage)
                    .resizable().scaledToFit()
                    .frame(width: 48, height: 48)
                    .foregroundStyle(.secondary)
                Text("No Movements")
                    .font(.title3.bold())
                Button("Create a Movement") { addMovement() }
                    .buttonStyle(.borderedProminent)
                Spacer()
            }
        } else {
            ContentUnavailableView {
                Label("No Results", systemImage: "magnifyingglass")
            } description: {
                Text("No movements matching \"\(searchText)\".")
            } actions: {
                // The same quick Create as ExercisePickerView's no-results state.
                if !trimmedSearch.isEmpty {
                    Button {
                        addMovement(named: trimmedSearch)
                    } label: {
                        Label("Create \u{201C}\(trimmedSearch)\u{201D}", systemImage: "plus")
                    }
                    .buttonStyle(.borderedProminent)
                }
            }
        }
    }

    private var trimmedSearch: String {
        searchText.trimmingCharacters(in: .whitespaces)
    }

    private func addMovement(named name: String = "") {
        newMovement = NewMovementRequest(name: name)
    }

    private func pickerRow(_ movement: Movement) -> some View {
        Button {
            onSelected(movement)
            dismiss()
        } label: {
            HStack(spacing: 12) {
                movementThumbnail(movement)

                VStack(alignment: .leading, spacing: 2) {
                    Text(movement.name)
                        .foregroundStyle(.primary)
                    let subtitle = ([movement.category] + movement.muscleTargeted)
                        .filter { !$0.isEmpty }.joined(separator: " · ")
                    if !subtitle.isEmpty {
                        Text(subtitle).font(.caption).foregroundStyle(.secondary)
                    }
                }
                Spacer()
            }
        }
    }

    @ViewBuilder
    private func movementThumbnail(_ movement: Movement) -> some View {
        if movement.hasPhoto,
           let url = URL(string: AuthKit.config.apiBaseURL + "/movements/\(movement.id)/photo") {
            AsyncImage(url: url) { phase in
                switch phase {
                case .success(let image): image.resizable().scaledToFill()
                default: iconView(movement)
                }
            }
            .frame(width: 40, height: 40)
            .clipShape(RoundedRectangle(cornerRadius: 6))
        } else {
            iconView(movement).frame(width: 40)
        }
    }

    private func iconView(_ movement: Movement) -> some View {
        MovementIconView(icon: movement.icon, pose: movement.pose)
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

private struct NewMovementRequest: Identifiable {
    let id = UUID()
    let name: String
}
