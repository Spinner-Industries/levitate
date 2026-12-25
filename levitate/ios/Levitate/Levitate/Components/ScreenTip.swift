import SwiftUI
import TipKit

/// Home's tip, on the This Week header's + button.
struct HomeThisWeekTip: Tip {
    let id: String

    init(defaults: UserDefaults = .standard) {
        id = ScreenTips.tipID(.home, in: defaults)
    }

    var title: Text { Text("Plan your week") }
    var message: Text? {
        Text("A This Week entry takes how many times a week to do a workout and, if you like, the weekdays to do it on.")
    }

    /// The user tapped + or an entry's Edit days: they don't need it.
    static func used() {
        HomeThisWeekTip().invalidate(reason: .actionPerformed)
    }
}

/// Train's tip, on the navigation bar's + button above the Workouts list.
struct TrainAddWorkoutTip: Tip {
    let id: String

    init(defaults: UserDefaults = .standard) {
        id = ScreenTips.tipID(.train, in: defaults)
    }

    var title: Text { Text("Your workouts") }
    var message: Text? {
        Text("Tap + to create a workout. Your finished sessions and activities are in History.")
    }

    /// Add Workout opened, or History was chosen.
    static func used() {
        TrainAddWorkoutTip().invalidate(reason: .actionPerformed)
    }
}

extension View {
    /// Anchors a screen's tip to this control for the visit it was given
    /// for; nil leaves the control as it is.
    @ViewBuilder
    func screenTip<T: Tip>(_ tip: T?) -> some View {
        if let tip {
            popoverTip(tip, arrowEdge: .top)
        } else {
            self
        }
    }
}
