import Foundation

struct AppConfig: Decodable {
    let minSupportedVersion: String
    let latestVersion: String
    let appStoreURL: String
    let flags: [String: Bool]

    enum CodingKeys: String, CodingKey {
        case minSupportedVersion = "min_supported_version"
        case latestVersion = "latest_version"
        case appStoreURL = "app_store_url"
        case flags
    }
}

enum AppVersion {
    static func `is`(_ version: String, below minimum: String) -> Bool {
        requiresUpdate(version, minimum: minimum) ?? false
    }

    static func requiresUpdate(_ version: String, minimum: String) -> Bool? {
        guard let versionParts = components(version), let minimumParts = components(minimum) else {
            return nil
        }
        for index in 0..<3 where versionParts[index] != minimumParts[index] {
            return versionParts[index] < minimumParts[index]
        }
        return false
    }

    private static func components(_ version: String) -> [Int]? {
        let rawParts = version.split(separator: ".", omittingEmptySubsequences: false)
        guard (1...3).contains(rawParts.count) else { return nil }
        var parts = rawParts.compactMap { Int($0) }
        guard parts.count == rawParts.count, parts.allSatisfy({ $0 >= 0 }) else { return nil }
        parts.append(contentsOf: repeatElement(0, count: 3 - parts.count))
        return parts
    }
}
