import Foundation

struct CatalogSubmissions: Decodable {
    let movements: [Movement]
    let bandTypes: [BandType]
    let machineTypes: [MachineType]

    enum CodingKeys: String, CodingKey {
        case movements
        case bandTypes    = "band_types"
        case machineTypes = "machine_types"
    }
}
