import SwiftUI
import AuthKit

struct CatalogReviewQueueView: View {
    @EnvironmentObject var userSession: UserSession

    @State private var selectedSegment = 0
    @State private var submissions: CatalogSubmissions?
    @State private var flags: [CatalogFlag] = []
    @State private var isLoading = false
    @State private var loadError: String?

    private var segmentTitles: [String] { ["Movements", "Machines", "Bands", "Flags"] }

    var body: some View {
        VStack(spacing: 0) {
            Picker("Segment", selection: $selectedSegment) {
                ForEach(0..<segmentTitles.count, id: \.self) { i in
                    Text(segmentTitle(i)).tag(i)
                }
            }
            .pickerStyle(.segmented)
            .padding(.horizontal)
            .padding(.vertical, 8)

            Group {
                if isLoading && submissions == nil {
                    ProgressView()
                        .frame(maxWidth: .infinity, maxHeight: .infinity)
                } else if let msg = loadError {
                    ContentUnavailableView(
                        "Couldn't Load",
                        systemImage: "exclamationmark.triangle",
                        description: Text(msg)
                    )
                } else {
                    switch selectedSegment {
                    case 0: movementsList
                    case 1: machinesList
                    case 2: bandsList
                    default: flagsList
                    }
                }
            }
        }
        .navigationTitle("Review Queue")
        .bugReportToolbarItem()
        .navigationBarTitleDisplayMode(.inline)
        .task { await load() }
        .refreshable { await load() }
    }

    // MARK: - Segment title with badge count

    private func segmentTitle(_ index: Int) -> String {
        let count: Int
        switch index {
        case 0: count = submissions?.movements.count ?? 0
        case 1: count = submissions?.machineTypes.count ?? 0
        case 2: count = submissions?.bandTypes.count ?? 0
        default: count = flags.count
        }
        guard count > 0 else { return segmentTitles[index] }
        return "\(segmentTitles[index]) (\(count))"
    }

    // MARK: - Segment lists

    private var movementsList: some View {
        let items = submissions?.movements ?? []
        return Group {
            if items.isEmpty {
                ContentUnavailableView(
                    "No Pending Movements",
                    systemImage: AppIcon.movement.systemImage,
                    description: Text("No movements are awaiting review.")
                )
            } else {
                List(items) { movement in
                    NavigationLink {
                        CatalogSubmissionReviewView(
                            item: .movement(movement),
                            onResolved: { Task { await load() } }
                        )
                    } label: {
                        VStack(alignment: .leading, spacing: 4) {
                            HStack {
                                MovementIconView(icon: movement.icon, size: 24)
                                Text(movement.name)
                                    .font(.body.bold())
                            }
                            Text(movement.category.capitalized)
                                .font(.caption)
                                .foregroundStyle(.secondary)
                            if let muscles = movement.muscleTargeted.first {
                                Text(muscles)
                                    .font(.caption)
                                    .foregroundStyle(.tertiary)
                            }
                        }
                        .padding(.vertical, 2)
                    }
                }
                .listStyle(.insetGrouped)
            }
        }
    }

    private var machinesList: some View {
        let items = submissions?.machineTypes ?? []
        return Group {
            if items.isEmpty {
                ContentUnavailableView(
                    "No Pending Machines",
                    systemImage: AppIcon.machine.systemImage,
                    description: Text("No machine types are awaiting review.")
                )
            } else {
                List(items) { machine in
                    NavigationLink {
                        CatalogSubmissionReviewView(
                            item: .machine(machine),
                            onResolved: { Task { await load() } }
                        )
                    } label: {
                        VStack(alignment: .leading, spacing: 4) {
                            Text(machine.name)
                                .font(.body.bold())
                            if let brand = machine.brand {
                                Text(brand)
                                    .font(.caption)
                                    .foregroundStyle(.secondary)
                            }
                            if let kg = machine.baseWeightKg {
                                Text("Base weight: \(kg) kg")
                                    .font(.caption)
                                    .foregroundStyle(.tertiary)
                            }
                        }
                        .padding(.vertical, 2)
                    }
                }
                .listStyle(.insetGrouped)
            }
        }
    }

    private var bandsList: some View {
        let items = submissions?.bandTypes ?? []
        return Group {
            if items.isEmpty {
                ContentUnavailableView(
                    "No Pending Bands",
                    systemImage: AppIcon.band.systemImage,
                    description: Text("No band types are awaiting review.")
                )
            } else {
                List(items) { band in
                    NavigationLink {
                        CatalogSubmissionReviewView(
                            item: .band(band),
                            onResolved: { Task { await load() } }
                        )
                    } label: {
                        HStack(spacing: 12) {
                            if let hex = band.swatchHex {
                                Circle()
                                    .fill(Color(hex: hex))
                                    .frame(width: 24, height: 24)
                                    .overlay(Circle().stroke(Color.secondary.opacity(0.3), lineWidth: 1))
                            } else {
                                Circle()
                                    .fill(Color.secondary.opacity(0.2))
                                    .frame(width: 24, height: 24)
                            }
                            VStack(alignment: .leading, spacing: 2) {
                                Text("\(band.company) – \(band.color)")
                                    .font(.body.bold())
                                Text(band.resistanceLevel.capitalized)
                                    .font(.caption)
                                    .foregroundStyle(.secondary)
                            }
                        }
                        .padding(.vertical, 2)
                    }
                }
                .listStyle(.insetGrouped)
            }
        }
    }

    private var flagsList: some View {
        Group {
            if flags.isEmpty {
                ContentUnavailableView(
                    "No Open Flags",
                    systemImage: "flag",
                    description: Text("No catalog items have been flagged.")
                )
            } else {
                List(flags) { flag in
                    VStack(alignment: .leading, spacing: 4) {
                        HStack {
                            Image(systemName: itemTypeIcon(flag.itemType))
                                .foregroundStyle(Color.Theme.warning)
                            Text(flag.itemType.replacingOccurrences(of: "_", with: " ").capitalized)
                                .font(.caption.bold())
                                .foregroundStyle(Color.Theme.warning)
                        }
                        Text(flag.reason)
                            .font(.body)
                        Text(formattedDate(flag.createdAt))
                            .font(.caption)
                            .foregroundStyle(.secondary)
                    }
                    .padding(.vertical, 2)
                }
                .listStyle(.insetGrouped)
            }
        }
    }

    // MARK: - Helpers

    private func itemTypeIcon(_ itemType: String) -> String {
        switch itemType {
        case "movement":    return AppIcon.movement.systemImage
        case "band_type":   return AppIcon.band.systemImage
        case "machine_type": return AppIcon.machine.systemImage
        default:            return "exclamationmark.triangle"
        }
    }

    private func formattedDate(_ iso: String) -> String {
        let f = ISO8601DateFormatter()
        f.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
        if let date = f.date(from: iso) {
            return DateFormatter.localizedString(from: date, dateStyle: .medium, timeStyle: .none)
        }
        f.formatOptions = [.withInternetDateTime]
        if let date = f.date(from: iso) {
            return DateFormatter.localizedString(from: date, dateStyle: .medium, timeStyle: .none)
        }
        return iso
    }

    // MARK: - Data loading

    private func load() async {
        isLoading = true
        loadError = nil
        defer { isLoading = false }
        do {
            async let subs = APIClient.shared.fetchAdminCatalogSubmissions()
            async let openFlags = APIClient.shared.fetchAdminCatalogFlags()
            submissions = try await subs
            flags = try await openFlags
            let movCount = submissions?.movements.count ?? 0
            let bandCount = submissions?.bandTypes.count ?? 0
            let machineCount = submissions?.machineTypes.count ?? 0
            let total = movCount + bandCount + machineCount + flags.count
            userSession.pendingAdminReviewCount = total
        } catch {
            loadError = "Failed to load review queue."
        }
    }
}

// MARK: - Color hex initializer (local extension)

private extension Color {
    init(hex: String) {
        let cleaned = hex.trimmingCharacters(in: .alphanumerics.inverted)
        var int: UInt64 = 0
        Scanner(string: cleaned).scanHexInt64(&int)
        let r = Double((int >> 16) & 0xFF) / 255
        let g = Double((int >> 8)  & 0xFF) / 255
        let b = Double(int         & 0xFF) / 255
        self.init(red: r, green: g, blue: b)
    }
}
