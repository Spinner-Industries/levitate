import SwiftUI

/// The current exercise's name, the same in You Lead and App Leads.
struct ExerciseTitle: View {
    let name: String

    var body: some View {
        Text(name)
            .font(.title2.bold())
            .accessibilityIdentifier("exerciseTitle")
    }
}
