import AuthKit
import Foundation

extension APIClient {

    // MARK: - Reference types

    func fetchResistanceTypes() async throws -> [ResistanceType] {
        try await get("/resistance-types")
    }

    func fetchWeightTypes() async throws -> [WeightType] {
        try await get("/weight-types")
    }

    func fetchSports() async throws -> [Sport] {
        try await get("/sports")
    }

    /// Bodyweight equipment catalog (TRX, rings, etc.).
    func fetchEquipment() async throws -> [Equipment] {
        try await get("/equipment")
    }

    // MARK: - Admin weight types

    func adminFetchWeightTypes() async throws -> [WeightType] {
        try await get("/admin/weight-types")
    }

    func adminCreateWeightType(name: String, label: String, sortOrder: Int) async throws -> WeightType {
        struct Body: Encodable {
            let name: String
            let label: String
            let sort_order: Int
        }
        return try await post("/admin/weight-types", body: Body(name: name, label: label, sort_order: sortOrder))
    }

    func adminUpdateWeightType(id: String, name: String, label: String, sortOrder: Int, isActive: Bool) async throws -> WeightType {
        struct Body: Encodable {
            let name: String
            let label: String
            let sort_order: Int
            let is_active: Bool
        }
        return try await put("/admin/weight-types/\(id)", body: Body(name: name, label: label, sort_order: sortOrder, is_active: isActive))
    }

    func adminDeleteWeightType(id: String) async throws {
        try await delete("/admin/weight-types/\(id)")
    }

    // MARK: - Band types

    func fetchBandTypes() async throws -> [BandType] {
        try await get("/band-types")
    }

    func fetchMyBandTypes() async throws -> [BandType] {
        try await get("/my-band-types")
    }

    func createMyBandType(
        company: String,
        color: String,
        resistanceLevel: String,
        swatchHex: String?
    ) async throws -> BandType {
        struct Body: Encodable {
            let company: String
            let color: String
            let resistance_level: String
            let swatch_hex: String?
        }
        return try await post("/my-band-types", body: Body(
            company: company,
            color: color,
            resistance_level: resistanceLevel,
            swatch_hex: swatchHex
        ))
    }

    func updateMyBandType(
        id: String,
        company: String,
        color: String,
        resistanceLevel: String,
        swatchHex: String?
    ) async throws -> BandType {
        struct Body: Encodable {
            let company: String
            let color: String
            let resistance_level: String
            let swatch_hex: String?
        }
        return try await put("/my-band-types/\(id)", body: Body(
            company: company,
            color: color,
            resistance_level: resistanceLevel,
            swatch_hex: swatchHex
        ))
    }

    func deleteMyBandType(id: String) async throws {
        try await delete("/my-band-types/\(id)")
    }

    @discardableResult
    func submitMyBandType(id: String) async throws -> BandType {
        struct Empty: Encodable {}
        return try await put("/my-band-types/\(id)/submit", body: Empty())
    }

    @discardableResult
    func flagBandType(id: String, reason: String) async throws -> CatalogFlag {
        struct Body: Encodable { let reason: String }
        return try await post("/band-types/\(id)/flag", body: Body(reason: reason))
    }


    func adminFetchCatalogBandTypes() async throws -> [BandType] {
        try await get("/admin/band-types")
    }

    @discardableResult
    func adminSoftDeleteBandType(id: String) async throws -> BandType {
        struct Empty: Encodable {}
        return try await put("/admin/band-types/\(id)/soft-delete", body: Empty())
    }

    func adminCreateBandType(
        company: String,
        color: String,
        resistanceLevel: String,
        swatchHex: String?
    ) async throws -> BandType {
        struct Body: Encodable {
            let company: String
            let color: String
            let resistance_level: String
            let swatch_hex: String?
        }
        return try await post("/admin/band-types", body: Body(
            company: company,
            color: color,
            resistance_level: resistanceLevel,
            swatch_hex: swatchHex
        ))
    }

    func adminUpdateBandType(
        id: String,
        company: String,
        color: String,
        resistanceLevel: String,
        swatchHex: String?
    ) async throws -> BandType {
        struct Body: Encodable {
            let company: String
            let color: String
            let resistance_level: String
            let swatch_hex: String?
        }
        return try await put("/admin/band-types/\(id)", body: Body(
            company: company,
            color: color,
            resistance_level: resistanceLevel,
            swatch_hex: swatchHex
        ))
    }

    // MARK: - Machine types

    func fetchMachineTypes() async throws -> [MachineType] {
        try await get("/machine-types")
    }

    func adminFetchCatalogMachineTypes() async throws -> [MachineType] {
        try await get("/admin/machine-types")
    }

    func adminCreateMachineType(
        name: String,
        brand: String?,
        baseWeightKg: Int?,
        notes: String?,
        machineCategory: String? = nil,
        weightStackKg: Int? = nil,
        minWeightKg: Int? = nil,
        maxWeightKg: Int? = nil,
        weightIncrementKg: Double? = nil
    ) async throws -> MachineType {
        struct Body: Encodable {
            let name: String
            let brand: String?
            let base_weight_kg: Int?
            let notes: String?
            let machine_category: String?
            let weight_stack_kg: Int?
            let min_weight_kg: Int?
            let max_weight_kg: Int?
            let weight_increment_kg: Double?
        }
        return try await post("/admin/machine-types", body: Body(
            name: name,
            brand: brand,
            base_weight_kg: baseWeightKg,
            notes: notes,
            machine_category: machineCategory,
            weight_stack_kg: weightStackKg,
            min_weight_kg: minWeightKg,
            max_weight_kg: maxWeightKg,
            weight_increment_kg: weightIncrementKg
        ))
    }

    func adminUpdateMachineType(
        id: String,
        name: String,
        brand: String?,
        baseWeightKg: Int?,
        notes: String?,
        machineCategory: String? = nil,
        weightStackKg: Int? = nil,
        minWeightKg: Int? = nil,
        maxWeightKg: Int? = nil,
        weightIncrementKg: Double? = nil
    ) async throws -> MachineType {
        struct Body: Encodable {
            let name: String
            let brand: String?
            let base_weight_kg: Int?
            let notes: String?
            let machine_category: String?
            let weight_stack_kg: Int?
            let min_weight_kg: Int?
            let max_weight_kg: Int?
            let weight_increment_kg: Double?
        }
        return try await put("/admin/machine-types/\(id)", body: Body(
            name: name,
            brand: brand,
            base_weight_kg: baseWeightKg,
            notes: notes,
            machine_category: machineCategory,
            weight_stack_kg: weightStackKg,
            min_weight_kg: minWeightKg,
            max_weight_kg: maxWeightKg,
            weight_increment_kg: weightIncrementKg
        ))
    }

    @discardableResult
    func adminSoftDeleteMachineType(id: String) async throws -> MachineType {
        struct Empty: Encodable {}
        return try await put("/admin/machine-types/\(id)/soft-delete", body: Empty())
    }

    func fetchMyMachineTypes() async throws -> [MachineType] {
        try await get("/my-machine-types")
    }

    func createMyMachineType(
        name: String,
        brand: String?,
        baseWeightKg: Int?,
        imageURL: String?,
        notes: String?,
        machineCategory: String? = nil,
        weightStackKg: Int? = nil,
        minWeightKg: Int? = nil,
        maxWeightKg: Int? = nil,
        weightIncrementKg: Double? = nil
    ) async throws -> MachineType {
        struct Body: Encodable {
            let name: String
            let brand: String?
            let base_weight_kg: Int?
            let image_url: String?
            let notes: String?
            let machine_category: String?
            let weight_stack_kg: Int?
            let min_weight_kg: Int?
            let max_weight_kg: Int?
            let weight_increment_kg: Double?
        }
        return try await post("/my-machine-types", body: Body(
            name: name,
            brand: brand,
            base_weight_kg: baseWeightKg,
            image_url: imageURL,
            notes: notes,
            machine_category: machineCategory,
            weight_stack_kg: weightStackKg,
            min_weight_kg: minWeightKg,
            max_weight_kg: maxWeightKg,
            weight_increment_kg: weightIncrementKg
        ))
    }

    func updateMyMachineType(
        id: String,
        name: String,
        brand: String?,
        baseWeightKg: Int?,
        imageURL: String?,
        notes: String?,
        machineCategory: String? = nil,
        weightStackKg: Int? = nil,
        minWeightKg: Int? = nil,
        maxWeightKg: Int? = nil,
        weightIncrementKg: Double? = nil
    ) async throws -> MachineType {
        struct Body: Encodable {
            let name: String
            let brand: String?
            let base_weight_kg: Int?
            let image_url: String?
            let notes: String?
            let machine_category: String?
            let weight_stack_kg: Int?
            let min_weight_kg: Int?
            let max_weight_kg: Int?
            let weight_increment_kg: Double?
        }
        return try await put("/my-machine-types/\(id)", body: Body(
            name: name,
            brand: brand,
            base_weight_kg: baseWeightKg,
            image_url: imageURL,
            notes: notes,
            machine_category: machineCategory,
            weight_stack_kg: weightStackKg,
            min_weight_kg: minWeightKg,
            max_weight_kg: maxWeightKg,
            weight_increment_kg: weightIncrementKg
        ))
    }

    func deleteMyMachineType(id: String) async throws {
        try await delete("/my-machine-types/\(id)")
    }

    @discardableResult
    func submitMyMachineType(id: String) async throws -> MachineType {
        struct Empty: Encodable {}
        return try await put("/my-machine-types/\(id)/submit", body: Empty())
    }

    @discardableResult
    func flagMachineType(id: String, reason: String) async throws -> CatalogFlag {
        struct Body: Encodable { let reason: String }
        return try await post("/machine-types/\(id)/flag", body: Body(reason: reason))
    }


    // MARK: - Gyms

    func fetchGyms() async throws -> [Gym] {
        try await get("/gyms")
    }

    func fetchMyGyms() async throws -> [Gym] {
        try await get("/my-gyms")
    }

	func fetchGymCatalog(query: String = "", latitude: Double? = nil, longitude: Double? = nil) async throws -> [GymCatalogEntry] {
		var components = URLComponents()
		components.queryItems = [URLQueryItem(name: "q", value: query)]
		if let latitude, let longitude {
			components.queryItems?.append(URLQueryItem(name: "near", value: "\(latitude),\(longitude)"))
		}
		return try await get("/gym-catalog?\(components.percentEncodedQuery ?? "")")
	}

	func joinGym(id: String, notes: String? = nil) async throws -> Gym {
		struct Body: Encodable { let gym_id: String; let notes: String? }
		return try await post("/my-gyms", body: Body(gym_id: id, notes: notes))
	}

	@discardableResult
	func submitGym(id: String) async throws -> Gym {
		struct Empty: Encodable {}
		return try await put("/my-gyms/\(id)/submit", body: Empty())
	}

    func createGym(name: String, address: String?, notes: String?) async throws -> Gym {
        struct Body: Encodable {
            let name: String
            let address: String?
            let notes: String?
        }
        return try await post("/my-gyms", body: Body(name: name, address: address, notes: notes))
    }

    func updateGym(id: String, name: String, address: String?, notes: String?) async throws -> Gym {
        struct Body: Encodable {
            let name: String
            let address: String?
            let notes: String?
        }
        return try await put("/my-gyms/\(id)", body: Body(name: name, address: address, notes: notes))
    }

    func deleteGym(id: String) async throws {
        try await delete("/my-gyms/\(id)")
    }

	func fetchGymInventory(gymId: String) async throws -> GymInventory {
		try await get("/gyms/\(gymId)/inventory")
	}

	func fetchGymStats(gymId: String) async throws -> GymStats {
		try await get("/gyms/\(gymId)/stats")
	}

	func suggestGymInventory(gymId: String, kind: String, itemId: String) async throws -> GymInventoryItem {
		struct Body: Encodable { let kind: String; let item_id: String }
		return try await post("/gyms/\(gymId)/inventory", body: Body(kind: kind, item_id: itemId))
	}
}
