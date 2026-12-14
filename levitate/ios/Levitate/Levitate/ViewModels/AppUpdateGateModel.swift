import Foundation
import AuthKit
import Combine
import os

@MainActor
final class AppUpdateGateModel: ObservableObject {
    @Published private(set) var appStoreURL: URL?

    private let client: APIClient
    private let bundle: Bundle
    private let logger = Logger(subsystem: Bundle.main.bundleIdentifier ?? "Levitate", category: "AppUpdateGate")

    init(client: APIClient = .shared, bundle: Bundle = .main) {
        self.client = client
        self.bundle = bundle
    }

    func refresh() async {
        let processInfo = ProcessInfo.processInfo
        let environment = processInfo.environment
        if processInfo.arguments.contains(where: { $0.hasPrefix("--ui-testing") }),
           environment["UI_TEST_APP_CONFIG"] == nil,
           environment["UI_TEST_APP_CONFIG_FAILURE"] == nil {
            appStoreURL = nil
            return
        }

        do {
            let config = try await loadConfig()
            guard let currentVersion = bundle.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String else {
                logger.error("Missing app version; failing open")
                appStoreURL = nil
                return
            }
            guard let requiresUpdate = AppVersion.requiresUpdate(currentVersion, minimum: config.minSupportedVersion) else {
                logger.error("Invalid app version in config or bundle; failing open")
                appStoreURL = nil
                return
            }
            guard requiresUpdate else {
                appStoreURL = nil
                return
            }
            guard let url = URL(string: config.appStoreURL), url.scheme == "https" else {
                logger.error("Invalid App Store URL; failing open")
                appStoreURL = nil
                return
            }
            appStoreURL = url
        } catch {
            logger.error("App config failed; failing open: \(error.localizedDescription, privacy: .public)")
            appStoreURL = nil
        }
    }

    private func loadConfig() async throws -> AppConfig {
        let environment = ProcessInfo.processInfo.environment
        if environment["UI_TEST_APP_CONFIG_FAILURE"] == "1" {
            throw URLError(.cannotConnectToHost)
        }
        if let json = environment["UI_TEST_APP_CONFIG"] {
            return try JSONDecoder().decode(AppConfig.self, from: Data(json.utf8))
        }
        return try await client.fetchAppConfig()
    }
}
