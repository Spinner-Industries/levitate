import Foundation
import Combine
import SwiftUI
import UserNotifications

/// The parts of `UNUserNotificationCenter` a rest notification uses, so tests
/// can stand in for it.
protocol RestNotificationCenter: AnyObject {
    func authorizationStatus() async -> UNAuthorizationStatus
    func requestAuthorization(options: UNAuthorizationOptions) async throws -> Bool
    func add(_ request: UNNotificationRequest) async throws
    func removePendingNotificationRequests(withIdentifiers identifiers: [String])
    func removeDeliveredNotifications(withIdentifiers identifiers: [String])
}

extension UNUserNotificationCenter: RestNotificationCenter {
    func authorizationStatus() async -> UNAuthorizationStatus {
        await notificationSettings().authorizationStatus
    }
}

/// "Rest is over" as a local notification (#2350), so a rest can run with the
/// phone in a pocket. One request at a time: a rest schedules it for its end,
/// an adjustment replaces it, and a skip or a rest that ends on screen
/// cancels it. Permission is asked the first time, after a short reason; if it
/// is refused nothing is scheduled and it is not asked again this session.
@MainActor
final class RestNotifications: ObservableObject {
    static let shared = RestNotifications()

    /// @AppStorage key for the Preferences toggle; on unless the user turns it off.
    static let enabledKey = "restNotificationsEnabled"
    static let identifier = "rest-over"

    /// True while the reason for asking is on screen.
    @Published var isExplainingPermission = false

    private let center: RestNotificationCenter
    private let now: () -> Date
    private let isUITesting: Bool
    private var declinedThisSession = false
    /// The rest end waiting on the reason's answer.
    private var pendingEndDate: Date?
    /// Bumped by every cancel, so a schedule still awaiting the center cannot
    /// add a request for a rest that has since been skipped or replaced.
    private var generation = 0

    init(center: RestNotificationCenter = UNUserNotificationCenter.current(),
         now: @escaping () -> Date = Date.init,
         arguments: [String] = ProcessInfo.processInfo.arguments) {
        self.center = center
        self.now = now
        // UI tests launch straight into a session; the system prompt would cover it.
        self.isUITesting = arguments.contains(where: { $0.hasPrefix("--ui-testing") })
    }

    /// Schedules the notification for a rest ending at `endDate`, replacing any
    /// earlier one.
    func schedule(endDate: Date, enabled: Bool) async {
        cancel()
        guard enabled, !isUITesting, !declinedThisSession, endDate > now() else { return }
        let scheduled = generation
        let status = await center.authorizationStatus()
        guard scheduled == generation else { return }
        switch status {
        case .notDetermined:
            pendingEndDate = endDate
            isExplainingPermission = true
        case .denied:
            declinedThisSession = true
        default:
            await add(endDate: endDate)
        }
    }

    /// The answer to the reason: ask the system, then schedule the rest that is
    /// waiting, if it has not ended or been cancelled meanwhile.
    func respondToReason(allow: Bool) async {
        isExplainingPermission = false
        guard allow,
              (try? await center.requestAuthorization(options: [.alert, .sound])) == true else {
            declinedThisSession = true
            pendingEndDate = nil
            return
        }
        guard let endDate = pendingEndDate, endDate > now() else { return }
        pendingEndDate = nil
        await add(endDate: endDate)
    }

    /// Whether the reason is on screen in a view that shows it only when
    /// `here`. One object serves every session screen, and a You Lead list
    /// under a section's App Leads run that presented it too would take the
    /// run's cover down with it (#2690).
    func reasonIsPresented(here: Bool) -> Binding<Bool> {
        Binding(
            get: { here && self.isExplainingPermission },
            set: { if !$0 { self.isExplainingPermission = false } }
        )
    }

    func cancel() {
        generation += 1
        pendingEndDate = nil
        center.removePendingNotificationRequests(withIdentifiers: [Self.identifier])
        center.removeDeliveredNotifications(withIdentifiers: [Self.identifier])
    }

    private func add(endDate: Date) async {
        let content = UNMutableNotificationContent()
        content.title = "Rest is over"
        content.body = "Time for your next set."
        content.sound = .default
        let trigger = UNTimeIntervalNotificationTrigger(timeInterval: endDate.timeIntervalSince(now()), repeats: false)
        try? await center.add(UNNotificationRequest(identifier: Self.identifier, content: content, trigger: trigger))
    }
}

/// When a rest's last seconds and its end are felt (#2350). Haptics play
/// under Reduce Motion, as the workout celebrations do (#2264).
enum RestHaptics {
    /// A tap on each of the last three seconds of a running rest.
    static func ticks(remaining: Int, isResting: Bool) -> Bool {
        isResting && (1...3).contains(remaining)
    }
}

extension View {
    /// The short reason shown before the system asks for notification
    /// permission, unless `presents` is false (another screen is on top).
    func restNotificationPermissionAlert(_ notifications: RestNotifications, presents: Bool = true) -> some View {
        alert("Know When Rest Is Over", isPresented: notifications.reasonIsPresented(here: presents)) {
            Button("Allow Notifications") { Task { await notifications.respondToReason(allow: true) } }
            Button("Not Now", role: .cancel) { Task { await notifications.respondToReason(allow: false) } }
        } message: {
            Text("Levitate can tell you when your rest ends, even with your phone in your pocket. Turn it off any time in Profile → Preferences.")
        }
    }
}
