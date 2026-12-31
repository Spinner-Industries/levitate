import Foundation
import AuthKit

/// The lists behind the catalog exercise forms' resistance pickers.
struct EquipmentLists {
    var resistanceTypes: [ResistanceType]
    var weightTypes: [WeightType]
    /// The catalog's, then the user's own; machines too.
    var bandTypes: [BandType]
    var machineTypes: [MachineType]

    /// Any fetch failing fails the load, so a list that didn't load is never
    /// shown as an empty one.
    static func fetch(from client: APIClient = .shared) async throws -> EquipmentLists {
        async let resistanceTypes = client.fetchResistanceTypes()
        async let weightTypes = client.fetchWeightTypes()
        async let bandCatalog = client.fetchBandTypes()
        async let bandMine = client.fetchMyBandTypes()
        async let machineCatalog = client.fetchMachineTypes()
        async let machineMine = client.fetchMyMachineTypes()
        let (rt, wt, bc, bm, mc, mm) = try await (resistanceTypes, weightTypes, bandCatalog, bandMine, machineCatalog, machineMine)
        return EquipmentLists(resistanceTypes: rt, weightTypes: wt, bandTypes: bc + bm, machineTypes: mc + mm)
    }
}
