import Foundation

struct ResistanceType: Identifiable, Codable, Hashable {
    let id: String
    let name: String
    let label: String
    let sortOrder: Int
    let isActive: Bool

    enum CodingKeys: String, CodingKey {
        case id, name, label
        case sortOrder = "sort_order"
        case isActive  = "is_active"
    }
}

struct WeightType: Identifiable, Codable, Hashable {
    let id: String
    let name: String
    let label: String
    let sortOrder: Int
    let isActive: Bool

    enum CodingKeys: String, CodingKey {
        case id, name, label
        case sortOrder = "sort_order"
        case isActive  = "is_active"
    }
}

struct BandType: Identifiable, Codable, Hashable {
    let id: String
    let company: String
    let color: String
    let resistanceLevel: String
    let swatchHex: String?
    let isCustom: Bool
    let catalogStatus: String
    let catalogNote: String?
    let createdBy: String?
    let createdAt: String
    let updatedAt: String

    enum CodingKeys: String, CodingKey {
        case id, company, color
        case resistanceLevel = "resistance_level"
        case swatchHex       = "swatch_hex"
        case isCustom        = "is_custom"
        case catalogStatus   = "catalog_status"
        case catalogNote     = "catalog_note"
        case createdBy       = "created_by"
        case createdAt       = "created_at"
        case updatedAt       = "updated_at"
    }
}

struct MachineType: Identifiable, Codable, Hashable {
    let id: String
    let name: String
    let brand: String?
    let baseWeightKg: Int?
    let imageURL: String?
    let notes: String?
    /// Manufacturer product page, set by admins. Absent from older API builds,
    /// so optional (synthesized decoding uses decodeIfPresent).
    let productURL: String?
    let machineCategory: String?
    let weightStackKg: Int?
    let minWeightKg: Int?
    let maxWeightKg: Int?
    let weightIncrementKg: Double?
    let isCustom: Bool
    let catalogStatus: String
    let catalogNote: String?
    let createdBy: String?
    let createdAt: String
    let updatedAt: String

    enum CodingKeys: String, CodingKey {
        case id, name, brand, notes
        case baseWeightKg      = "base_weight_kg"
        case imageURL          = "image_url"
        case productURL        = "product_url"
        case machineCategory   = "machine_category"
        case weightStackKg     = "weight_stack_kg"
        case minWeightKg       = "min_weight_kg"
        case maxWeightKg       = "max_weight_kg"
        case weightIncrementKg = "weight_increment_kg"
        case isCustom          = "is_custom"
        case catalogStatus     = "catalog_status"
        case catalogNote       = "catalog_note"
        case createdBy         = "created_by"
        case createdAt         = "created_at"
        case updatedAt         = "updated_at"
    }
}

extension MachineType {
    /// The product page as a URL, only for an absolute https link.
    var productPageURL: URL? {
        guard let raw = productURL?.trimmingCharacters(in: .whitespaces),
              let url = URL(string: raw), url.scheme == "https", url.host() != nil else { return nil }
        return url
    }

    /// "lifefitness.com" for the link label: the host without a leading "www.".
    var productPageHost: String? {
        guard let host = productPageURL?.host() else { return nil }
        return host.hasPrefix("www.") ? String(host.dropFirst(4)) : host
    }
}

struct Sport: Identifiable, Codable, Hashable {
    let id: String
    let name: String
    let label: String
    let sortOrder: Int
    let isActive: Bool

    enum CodingKeys: String, CodingKey {
        case id, name, label
        case sortOrder = "sort_order"
        case isActive  = "is_active"
    }
}

struct Equipment: Identifiable, Codable, Hashable {
    let id: String
    let name: String
    let sortOrder: Int
    let isActive: Bool

    enum CodingKeys: String, CodingKey {
        case id, name
        case sortOrder = "sort_order"
        case isActive  = "is_active"
    }
}

struct Gym: Identifiable, Codable, Hashable {
    let id: String
    let name: String
    let address: String?
    let notes: String?
	let city: String?
	let region: String?
	let country: String?
	let catalogStatus: String?
	let catalogNote: String?
    let userID: String?
    // Kept as String (like the app's other models): AuthKit decodes with a bare
    // JSONDecoder (default .deferredToDate expects a number), so a real `Date`
    // here fails to parse the API's ISO8601 timestamps and breaks gym load/create.
    let createdAt: String
    let updatedAt: String

    enum CodingKeys: String, CodingKey {
		case id, name, address, notes, city, region, country
		case catalogStatus = "catalog_status"
		case catalogNote = "catalog_note"
        case userID    = "user_id"
        case createdAt = "created_at"
        case updatedAt = "updated_at"
    }
}

struct GymCatalogEntry: Identifiable, Codable, Hashable {
	let id: String
	let name: String
	let address: String?
	let city: String?
	let region: String?
	let country: String?
	let catalogStatus: String
	let memberCount: Int
	let isMember: Bool

	enum CodingKeys: String, CodingKey {
		case id, name, address, city, region, country
		case catalogStatus = "catalog_status"
		case memberCount = "member_count"
		case isMember = "is_member"
	}
}

struct GymInventoryItem: Identifiable, Codable, Hashable {
	let id: String
	let kind: String
	let itemId: String
	let name: String
	let status: String

	enum CodingKeys: String, CodingKey {
		case id, kind, name, status
		case itemId = "item_id"
	}
}

struct GymInventory: Codable, Hashable {
	let machineTypes: [GymInventoryItem]
	let bandTypes: [GymInventoryItem]
	let equipment: [GymInventoryItem]

	enum CodingKeys: String, CodingKey {
		case machineTypes = "machine_types"
		case bandTypes = "band_types"
		case equipment
	}

	static let empty = GymInventory(machineTypes: [], bandTypes: [], equipment: [])

	init(machineTypes: [GymInventoryItem], bandTypes: [GymInventoryItem], equipment: [GymInventoryItem]) {
		self.machineTypes = machineTypes
		self.bandTypes = bandTypes
		self.equipment = equipment
	}

	// Older API builds send null for a kind with no items.
	init(from decoder: Decoder) throws {
		let c = try decoder.container(keyedBy: CodingKeys.self)
		machineTypes = try c.decodeIfPresent([GymInventoryItem].self, forKey: .machineTypes) ?? []
		bandTypes = try c.decodeIfPresent([GymInventoryItem].self, forKey: .bandTypes) ?? []
		equipment = try c.decodeIfPresent([GymInventoryItem].self, forKey: .equipment) ?? []
	}

	var approvedMachineTypeIds: Set<String> { Set(machineTypes.filter { $0.status == "approved" }.map(\.itemId)) }
	var approvedBandTypeIds: Set<String> { Set(bandTypes.filter { $0.status == "approved" }.map(\.itemId)) }
	var approvedEquipmentIds: Set<String> { Set(equipment.filter { $0.status == "approved" }.map(\.itemId)) }
	var hasRecordedInventory: Bool { !approvedMachineTypeIds.isEmpty || !approvedBandTypeIds.isEmpty || !approvedEquipmentIds.isEmpty }

	func isAvailable(machineTypeId: String?, bandTypeId: String?, equipmentId: String?) -> Bool {
		guard hasRecordedInventory else { return true }
		if let machineTypeId, !approvedMachineTypeIds.contains(machineTypeId) { return false }
		if let bandTypeId, !approvedBandTypeIds.contains(bandTypeId) { return false }
		if let equipmentId, !approvedEquipmentIds.contains(equipmentId) { return false }
		return true
	}
}
