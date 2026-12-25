import SwiftUI

/// The button that logs the current set, the same in You Lead and App Leads.
struct LogSetButton: View {
    enum Kind: CaseIterable {
        case set
        /// Logs a running stopwatch's seconds.
        case time
        /// Ends a countdown before its target and logs the time done.
        case stopEarly

        var title: String {
            switch self {
            case .set: "Log Set"
            case .time: "Log Time"
            case .stopEarly: "Stop Early"
            }
        }

        var systemImage: String {
            switch self {
            case .set: "plus.circle.fill"
            case .time: "stopwatch.fill"
            case .stopEarly: "stop.circle.fill"
            }
        }
    }

    var kind: Kind = .set
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            Label(kind.title, systemImage: kind.systemImage)
                .font(.title3.bold())
                .lineLimit(1)
                .minimumScaleFactor(0.5)
                .frame(maxWidth: .infinity, minHeight: 44)
        }
        .buttonStyle(.borderedProminent)
        .controlSize(.large)
    }
}
