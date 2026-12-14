import SwiftUI

/// "View on lifefitness.com" under a machine picker or on a machine's detail
/// screen, so a user can check they picked the machine in front of them. It is a
/// link to the manufacturer's page rather than an image: manufacturer photos are
/// third-party content, and in-app media must be owner-created (media review).
struct MachineProductLink: View {
    let machine: MachineType?

    var body: some View {
        if let machine, let url = machine.productPageURL {
            Link(destination: url) {
                Label("View on \(machine.productPageHost ?? "manufacturer site")", systemImage: "arrow.up.right.square")
                    .font(.subheadline)
            }
            .accessibilityHint("Opens the manufacturer's product page in Safari")
        }
    }
}
