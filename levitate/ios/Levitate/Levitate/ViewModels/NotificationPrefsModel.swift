import Combine
import Foundation

/// Profile → Notifications (#2571): each toggle saves at once; a failure puts
/// it back and says so.
@MainActor
final class NotificationPrefsModel: ObservableObject {
    @Published private(set) var prefs: NotificationPrefs?
    @Published var errorMessage: String?

    private let source: NotificationPrefsSource

    init(source: NotificationPrefsSource = NotificationPrefsSources.current) {
        self.source = source
    }

    func load() async {
        do {
            prefs = try await source.fetch()
            errorMessage = nil
        } catch {
            errorMessage = "Notification settings couldn't be loaded."
        }
    }

    func set(_ group: NotificationPrefs.Group, _ on: Bool) async {
        guard let before = prefs else { return }
        prefs?[group] = on
        errorMessage = nil
        do {
            prefs = try await source.set(group, on)
        } catch {
            prefs = before
            errorMessage = "That didn't save. Try again."
        }
    }
}
