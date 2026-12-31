import SwiftUI
import AuthKit

struct GymManagementView: View {
    @EnvironmentObject var userSession: UserSession
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    @State private var gyms = LoadState<[Gym]>()
    @State private var showAdd = false
    @State private var editing: Gym?
    @State private var gymToLeave: Gym?
    @State private var leaveError: Error?
    @State private var showsStatsNotice = false
    @State private var showsPublicProfile = false
    private let fetchGyms: () async throws -> [Gym]
    private let fetchStats: (String) async throws -> GymStats

    init(
        fetchGyms: @escaping () async throws -> [Gym] = { try await APIClient.shared.fetchMyGyms() },
        fetchStats: @escaping (String) async throws -> GymStats = { try await APIClient.shared.fetchGymStats(gymId: $0) }
    ) {
        self.fetchGyms = fetchGyms
        self.fetchStats = fetchStats
    }

    var body: some View {
        LoadStateView(gyms, failedTitle: "Couldn't Load Gyms", retry: load) { gyms in
            List { if showsStatsNotice && userSession.profile != nil { statsNotice }; Section { ForEach(gyms) { gym in Button { editing = gym } label: { GymRow(gym: gym) }.buttonStyle(.plain)
                // No destructive role: that animates the row away before the confirmation is answered.
                .swipeActions(edge: .trailing, allowsFullSwipe: false) { Button { gymToLeave = gym } label: { Label("Leave Gym", systemImage: "rectangle.portrait.and.arrow.right") }.tint(Color.Theme.danger) }
            } } footer: { Text("Personal notes stay private and are never shown in the public gym catalog.") } }
        } empty: {
            ContentUnavailableView("No Gyms", systemImage: AppIcon.gym.systemImage, description: Text("Tap + to find or add your first gym."))
        }
        .navigationTitle("My Gyms")
        .bugReportToolbarItem()
        .navigationBarTitleDisplayMode(.inline)
        .toolbar { ToolbarItem(placement: .topBarTrailing) { Button { showAdd = true } label: { Image(systemName: "plus") } } }
        .sheet(isPresented: $showAdd) { AddGymSheet { _ in Task { await load() } } }
        .sheet(item: $editing) { gym in GymNotesSheet(gym: gym, fetchStats: fetchStats) { _ in Task { await load() } } }
        .navigationDestination(isPresented: $showsPublicProfile) {
            if let profile = userSession.profile { EditPublicProfileView(profile: profile) }
        }
        // An alert, not a confirmationDialog: on iOS 26 the dialog opens as a popover from the swipe action
        // and drops its Cancel button, leaving tap-outside as the only way back.
        .alert(
            GymLeave.title(for: gymToLeave),
            isPresented: Binding(get: { gymToLeave != nil }, set: { if !$0 { gymToLeave = nil } }),
            presenting: gymToLeave
        ) { gym in
            Button("Leave Gym", role: .destructive) { leave(gym) }
            Button("Cancel", role: .cancel) { gymToLeave = nil }
        } message: { gym in
            Text(GymLeave.message(for: gym))
        }
        .errorAlert("Couldn't Leave Gym", error: $leaveError)
        .task { await load() }
        .refreshable { await load() }
    }

    private func load() async {
        gyms.begin()
        do { gyms.finish(.success(try await fetchGyms())) } catch { gyms.finish(.failure(error)) }
        if let userID = userSession.profile?.id, GymStatsNotice.shouldShow(gyms: gyms.value ?? [], userID: userID) {
            GymStatsNotice.markSeen(for: userID)
            showsStatsNotice = true
        }
    }

    private var statsNotice: some View {
        let actions = dynamicTypeSize.isAccessibilitySize
            ? AnyLayout(VStackLayout(alignment: .leading, spacing: 8))
            : AnyLayout(HStackLayout())
        return Section {
            VStack(alignment: .leading, spacing: 10) {
                Text(GymStatsNotice.message)
                    .font(.subheadline)
                    .fixedSize(horizontal: false, vertical: true)
                    .accessibilityIdentifier("gymStatsNotice")
                // Styled, so each is its own target and not the whole row.
                actions {
                    Button("Got It") { showsStatsNotice = false }
                        .buttonStyle(.borderedProminent)
                        .accessibilityIdentifier("gymStatsNoticeGotIt")
                    Button("Open Public Profile") {
                        showsStatsNotice = false
                        showsPublicProfile = true
                    }
                    .buttonStyle(.bordered)
                    .accessibilityIdentifier("gymStatsNoticeOpenProfile")
                }
                .controlSize(.small)
            }
        }
    }

    /// The row goes only once the API has removed it; a failure leaves the row.
    private func leave(_ gym: Gym) {
        gymToLeave = nil
        Task {
            let result = await ListDeletion.run([gym]) { try await APIClient.shared.deleteGym(id: $0.id) }
            gyms.edit { $0.removeAll { result.deleted.contains($0.id) } }
            leaveError = result.error
        }
    }
}

enum GymLeave {
    static func title(for gym: Gym?) -> String { "Leave \"\(gym?.name ?? "")\"?" }

    /// Leaving a private or rejected gym deletes it outright (`GymStore.Delete`): only its creator can be a member.
    static func message(for gym: Gym) -> String {
        switch gym.catalogStatus {
        case "private", "rejected": return "This gym is private, so leaving deletes it along with your notes. This can't be undone."
        default: return "It will be removed from My Gyms, along with your private notes for it."
        }
    }
}

private struct GymRow: View {
    let gym: Gym
    var body: some View {
        HStack { Image(systemName: AppIcon.gym.systemImage).foregroundStyle(.secondary).frame(width: 32); VStack(alignment: .leading, spacing: 3) { Text(gym.name); if let address = gym.address, !address.isEmpty { Text(address).font(.caption).foregroundStyle(.secondary) }; if let notes = gym.notes, !notes.isEmpty { Text("Private note: \(notes)").font(.caption).foregroundStyle(.secondary) }; status } ; Spacer() }
    }
    @ViewBuilder private var status: some View {
        switch gym.catalogStatus {
        case "private": PillBadge(text: "Private", color: .secondary)
        case "pending": PillBadge(text: "In review", color: Color.Theme.warning)
        case "rejected": VStack(alignment: .leading) { Text("Rejected").font(.caption2).foregroundStyle(Color.Theme.danger); if let note = gym.catalogNote { Text(note).font(.caption2).foregroundStyle(.secondary) } }
        default: EmptyView()
        }
    }
}

private struct GymNotesSheet: View {
    let gym: Gym
    let fetchStats: (String) async throws -> GymStats
    let onSaved: (Gym) -> Void
    @Environment(\.dismiss) private var dismiss
    @State private var notes: String
	@State private var inventory = GymInventory.empty
	@State private var machines: [MachineType] = []
	@State private var bands: [BandType] = []
	@State private var equipment: [Equipment] = []
	@State private var inventoryError: String?
	@State private var isSuggesting = false
	@State private var saveError: Error?
	@State private var stats = LoadState<GymStats>()
    init(gym: Gym, fetchStats: @escaping (String) async throws -> GymStats, onSaved: @escaping (Gym) -> Void) { self.gym = gym; self.fetchStats = fetchStats; self.onSaved = onSaved; _notes = State(initialValue: gym.notes ?? "") }
    var body: some View {
		NavigationStack {
			Form {
				Section("Personal notes") { TextField("Locker, access details, reminders", text: $notes, axis: .vertical).accessibilityIdentifier("gymNotesField"); Text("Only you can see these notes.").font(.caption).foregroundStyle(.secondary) }
				if GymStats.isShown(for: gym) { GymStatsSection(stats: stats, retry: loadStats) }
				inventorySection("Machines", items: inventory.machineTypes)
				inventorySection("Bands", items: inventory.bandTypes)
				inventorySection("Equipment", items: inventory.equipment)
				Section("Suggest inventory") {
					Menu("Suggest a machine") { ForEach(machines.filter { !inventory.machineTypes.map(\.itemId).contains($0.id) }) { item in Button([item.brand, item.name].compactMap { $0 }.joined(separator: " ")) { suggest(kind: "machine_type", itemId: item.id) } } }
					Menu("Suggest a band") { ForEach(bands.filter { !inventory.bandTypes.map(\.itemId).contains($0.id) }) { item in Button("\(item.company) \(item.color) (\(item.resistanceLevel))") { suggest(kind: "band_type", itemId: item.id) } } }
					Menu("Suggest equipment") { ForEach(equipment.filter { !inventory.equipment.map(\.itemId).contains($0.id) }) { item in Button(item.name) { suggest(kind: "equipment", itemId: item.id) } } }
					if isSuggesting { ProgressView() }
					if let inventoryError { Text(inventoryError).font(.caption).foregroundStyle(Color.Theme.danger) }
				}
			}
			.navigationTitle(gym.name)
			.bugReportToolbarItem()
			.toolbar { ToolbarItem(placement: .cancellationAction) { Button("Cancel") { dismiss() } }; ToolbarItem(placement: .confirmationAction) { Button("Save") { save() } } }
			.errorAlert("Couldn't Save Gym", error: $saveError)
			.task { await loadInventory() }
			.task { if GymStats.isShown(for: gym) { await loadStats() } }
		}
	}

	@ViewBuilder private func inventorySection(_ title: String, items: [GymInventoryItem]) -> some View {
		if !items.isEmpty {
			Section(title) { ForEach(items) { item in HStack { Text(item.name); Spacer(); if item.status == "pending" { PillBadge(text: "In review", color: Color.Theme.warning) } } } }
		}
	}

	private func loadInventory() async {
		do {
			async let inventoryRequest = APIClient.shared.fetchGymInventory(gymId: gym.id)
			async let machineRequest = APIClient.shared.fetchMachineTypes()
			async let bandRequest = APIClient.shared.fetchBandTypes()
			async let equipmentRequest = APIClient.shared.fetchEquipment()
			(inventory, machines, bands, equipment) = try await (inventoryRequest, machineRequest, bandRequest, equipmentRequest)
		} catch { inventoryError = "Could not load gym inventory." }
	}

	private func loadStats() async {
		stats.begin()
		do { stats.finish(.success(try await fetchStats(gym.id)), isEmpty: \.isInsufficient) } catch { stats.finish(.failure(error), isEmpty: \.isInsufficient) }
	}

	private func save() {
		Task {
			do {
				let saved = try await APIClient.shared.updateGym(id: gym.id, name: gym.name, address: gym.address, notes: notes.isEmpty ? nil : notes)
				onSaved(saved)
				dismiss()
			} catch {
				saveError = error
			}
		}
	}

	private func suggest(kind: String, itemId: String) {
		isSuggesting = true; inventoryError = nil
		Task {
			do { _ = try await APIClient.shared.suggestGymInventory(gymId: gym.id, kind: kind, itemId: itemId); inventory = try await APIClient.shared.fetchGymInventory(gymId: gym.id) }
			catch { inventoryError = "Could not submit that suggestion." }
			isSuggesting = false
		}
	}
}

private struct AddGymSheet: View {
    let onSaved: (Gym) -> Void
    @Environment(\.dismiss) private var dismiss
    @State private var query = ""
    @State private var results: [GymCatalogEntry] = []
    @State private var address = ""
    @State private var notes = ""
    @State private var submitPublic = false
    @State private var isLoading = false
    @State private var errorMessage: String?

    var body: some View {
        NavigationStack { Form {
            Section("Search the public catalog first") { TextField("Gym name or city", text: $query); if isLoading { ProgressView() }; ForEach(results) { gym in Button { join(gym) } label: { VStack(alignment: .leading) { Text(gym.name); Text([gym.city, gym.region, gym.country].compactMap { $0 }.joined(separator: ", ")).font(.caption).foregroundStyle(.secondary) } } } }
            if !query.trimmingCharacters(in: .whitespaces).isEmpty && !isLoading && results.isEmpty { Section("Create a private gym") { TextField("Address (optional)", text: $address); TextField("Personal notes (optional)", text: $notes, axis: .vertical); Text("Personal notes stay private.").font(.caption).foregroundStyle(.secondary); Toggle("Submit to public list", isOn: $submitPublic); if submitPublic { Text("Other Levitate users will be able to find this gym once it's reviewed. Don't submit your home.").font(.caption).foregroundStyle(.secondary) }; Button("Create gym") { create() } } }
            if let errorMessage { Text(errorMessage).foregroundStyle(Color.Theme.danger) }
        }.navigationTitle("Add a Gym").bugReportToolbarItem().toolbar { ToolbarItem(placement: .cancellationAction) { Button("Cancel") { dismiss() } } } }
        .task(id: query) { try? await Task.sleep(for: .milliseconds(250)); if !Task.isCancelled { await search() } }
    }

    private func search() async {
        guard !query.trimmingCharacters(in: .whitespaces).isEmpty else { results = []; return }
        isLoading = true; defer { isLoading = false }
        do {
            results = try await APIClient.shared.fetchGymCatalog(query: query)
            errorMessage = nil
        } catch {
            // A newer keystroke cancelled this search; that one reports.
            guard !LoadFailure.isCancellation(error) else { return }
            results = []
            errorMessage = "Could not search the gym catalog. \(LoadFailure.message(for: error))"
        }
    }
    private func join(_ entry: GymCatalogEntry) { Task { do { let gym = try await APIClient.shared.joinGym(id: entry.id, notes: notes.isEmpty ? nil : notes); onSaved(gym); dismiss() } catch { errorMessage = "Could not add this gym." } } }
    private func create() { Task { do { let gym = try await APIClient.shared.createGym(name: query.trimmingCharacters(in: .whitespaces), address: address.isEmpty ? nil : address, notes: notes.isEmpty ? nil : notes); let saved = submitPublic ? try await APIClient.shared.submitGym(id: gym.id) : gym; onSaved(saved); dismiss() } catch { errorMessage = "Could not create this gym." } } }
}
