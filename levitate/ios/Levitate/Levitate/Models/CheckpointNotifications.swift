import Foundation
import UserNotifications

/// Schedules and clears a checkpoint's local reminders (see
/// `CheckpointNotificationPlan`). Permission is asked for the first time a
/// checkpoint is scheduled; if it is refused, Home still shows the reminder.
enum CheckpointNotifications {
    static func schedule(_ checkpoint: AMRAPCheckpoint) async {
        let center = UNUserNotificationCenter.current()
        guard (try? await center.requestAuthorization(options: [.alert, .sound])) == true else { return }
        center.removePendingNotificationRequests(withIdentifiers: CheckpointNotificationPlan.identifiers(for: checkpoint.id))
        for item in CheckpointNotificationPlan.items(for: checkpoint) {
            let content = UNMutableNotificationContent()
            content.title = item.title
            content.body = item.body
            content.sound = .default
            let components = Calendar.current.dateComponents([.year, .month, .day, .hour, .minute], from: item.date)
            let trigger = UNCalendarNotificationTrigger(dateMatching: components, repeats: false)
            try? await center.add(UNNotificationRequest(identifier: item.identifier, content: content, trigger: trigger))
        }
    }

    static func clear(checkpointID: String) {
        UNUserNotificationCenter.current()
            .removePendingNotificationRequests(withIdentifiers: CheckpointNotificationPlan.identifiers(for: checkpointID))
    }
}
