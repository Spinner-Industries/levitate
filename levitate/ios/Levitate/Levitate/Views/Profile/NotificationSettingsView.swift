import SwiftUI
import UIKit
import UserNotifications

/// Profile → Notifications (#2571): a toggle per kind of push, every kind
/// for everyone (ADR 069).
struct NotificationSettingsView: View {
    @StateObject private var model = NotificationPrefsModel()
    @State private var systemDenied = false

    private var groups: [NotificationPrefs.Group] { NotificationPrefs.Group.allCases }

    var body: some View {
        List {
            if let prefs = model.prefs {
                Section {
                    ForEach(groups) { group in
                        Toggle(group.title, isOn: Binding(
                            get: { model.prefs?[group] ?? prefs[group] },
                            set: { on in Task { await model.set(group, on) } }
                        ))
                        .accessibilityIdentifier("notificationPref-\(group.rawValue)")
                    }
                } footer: {
                    if systemDenied {
                        Text("Notifications are off for Levitate in Settings, so none of these arrive until you turn them on there.")
                    } else {
                        Text("Choose which pushes Levitate sends you.")
                    }
                }
                if systemDenied {
                    Section {
                        Button("Open Settings") {
                            if let url = URL(string: UIApplication.openNotificationSettingsURLString) {
                                UIApplication.shared.open(url)
                            }
                        }
                    }
                }
            } else if model.errorMessage == nil {
                ProgressView()
            }
            if let errorMessage = model.errorMessage {
                Section {
                    Text(errorMessage)
                        .font(.caption)
                        .foregroundStyle(Color.Theme.danger)
                        .accessibilityIdentifier("notificationPrefsError")
                    if model.prefs == nil {
                        Button("Try Again") { Task { await model.load() } }
                    }
                }
            }
        }
        .navigationTitle("Notifications")
        .bugReportToolbarItem()
        .navigationBarTitleDisplayMode(.inline)
        .task {
            await model.load()
            if !SocialUITestStub.isEnabled {
                systemDenied = await UNUserNotificationCenter.current().authorizationStatus() == .denied
            }
        }
    }
}
