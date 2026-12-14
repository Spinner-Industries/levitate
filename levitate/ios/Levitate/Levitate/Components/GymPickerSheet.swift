import SwiftUI
import AuthKit
import CoreLocation

enum GymPickerSelection {
    static func select(_ entry: GymCatalogEntry, join: (String) async throws -> Void) async throws -> String {
        if !entry.isMember { try await join(entry.id) }
        return entry.id
    }
}

struct GymAvailabilityBadge: View {
	let gymName: String
	var body: some View {
		Text("Not at \(gymName)")
			.font(.caption2)
			.foregroundStyle(.secondary)
			.padding(.horizontal, 7)
			.padding(.vertical, 3)
			.background(Color.secondary.opacity(0.12), in: Capsule())
	}
}

struct GymPickerSheet: View {
    @Binding var selectedGymId: String?
    @Environment(\.dismiss) private var dismiss
    @State private var myGyms = LoadState<[Gym]>()
    @State private var catalog = LoadState<[GymCatalogEntry]>()
    @State private var query = ""
    @State private var errorMessage: String?
    private let fetchMyGyms: () async throws -> [Gym]
    /// Nil searches the catalog API near the user's location.
    private let searchCatalog: ((_ query: String) async throws -> [GymCatalogEntry])?

    init(
        selectedGymId: Binding<String?>,
        fetchMyGyms: @escaping () async throws -> [Gym] = { try await APIClient.shared.fetchMyGyms() },
        searchCatalog: ((_ query: String) async throws -> [GymCatalogEntry])? = nil
    ) {
        self._selectedGymId = selectedGymId
        self.fetchMyGyms = fetchMyGyms
        self.searchCatalog = searchCatalog
    }

    var body: some View {
        NavigationStack {
            List {
                Section("My gyms") {
                    Button("No gym") { finish(nil) }
                    LoadStateView(myGyms, failedTitle: "Couldn't Load Your Gyms", retry: loadMine) { gyms in
                        ForEach(gyms) { gym in
                            Button { finish(gym.id) } label: { gymLabel(gym.name, detail: gym.address, selected: selectedGymId == gym.id) }
                        }
                    } empty: {
                        EmptyView()
                    }
                }
                Section("Find a gym") {
                    LoadStateView(catalog, failedTitle: "Couldn't Search Gyms", retry: search) { gyms in
                        ForEach(gyms) { gym in
                            Button { Task { await selectCatalog(gym) } } label: {
                                gymLabel(gym.name, detail: [gym.city, gym.region, gym.country].compactMap { $0 }.joined(separator: ", "), selected: selectedGymId == gym.id)
                            }
                        }
                    } empty: {
                        if !query.isEmpty { Text("No gyms found").foregroundStyle(.secondary) }
                    }
                }
                if let errorMessage { Text(errorMessage).foregroundStyle(Color.Theme.danger) }
            }
            .searchable(text: $query, prompt: "Search name or city")
            .navigationTitle("Select Gym")
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .toolbar { ToolbarItem(placement: .topBarTrailing) { Button("Done") { dismiss() }.fontWeight(.semibold) } }
        }
        .presentationDetents([.medium, .large])
        .task { await loadMine(); await search() }
        .task(id: query) { try? await Task.sleep(for: .milliseconds(250)); if !Task.isCancelled { await search() } }
    }

    private func gymLabel(_ name: String, detail: String?, selected: Bool) -> some View {
        HStack { VStack(alignment: .leading) { Text(name).foregroundStyle(.primary); if let detail, !detail.isEmpty { Text(detail).font(.caption).foregroundStyle(.secondary) } }; Spacer(); if selected { Image(systemName: "checkmark.circle.fill") } }
    }

    private func loadMine() async {
        myGyms.begin()
        do {
            myGyms.finish(.success(try await fetchMyGyms()))
        } catch {
            myGyms.finish(.failure(error))
        }
    }

    private func search() async {
        catalog.begin()
        do {
            if let searchCatalog {
                catalog.finish(.success(try await searchCatalog(query)))
            } else {
                let coordinate = authorizedCoordinate()
                catalog.finish(.success(try await APIClient.shared.fetchGymCatalog(query: query, latitude: coordinate?.latitude, longitude: coordinate?.longitude)))
            }
        } catch {
            catalog.finish(.failure(error))
        }
    }

    private func selectCatalog(_ gym: GymCatalogEntry) async {
        do {
            let id = try await GymPickerSelection.select(gym) { id in _ = try await APIClient.shared.joinGym(id: id) }
            finish(id)
        } catch { errorMessage = "Could not add this gym." }
    }

    private func finish(_ id: String?) {
        selectedGymId = id
        if let id { UserDefaults.standard.set(id, forKey: "lastGymId") } else { UserDefaults.standard.removeObject(forKey: "lastGymId") }
        dismiss()
    }

    private func authorizedCoordinate() -> CLLocationCoordinate2D? {
        let manager = CLLocationManager()
        let status = manager.authorizationStatus
        guard status == .authorizedAlways || status == .authorizedWhenInUse else { return nil }
        return manager.location?.coordinate
    }
}
