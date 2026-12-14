import SwiftUI

/// The top of the Train tab when friends have sent workouts (#2567): who sent
/// what, with Accept, which copies it into the user's routines and hands the
/// copy to `onAccepted`, and Dismiss. Nothing shows when the inbox is empty.
struct ShareInboxBanner: View {
    /// The banner shows this many shares; the rest wait until one is handled.
    static let visibleLimit = 3

    @ObservedObject var model: ShareInboxModel
    let onAccepted: (Workout) -> Void

    var body: some View {
        if !model.shares.isEmpty || model.failure != nil {
            VStack(alignment: .leading, spacing: 12) {
                ForEach(model.shares.prefix(Self.visibleLimit)) { share in
                    row(share)
                }
                if model.shares.count > Self.visibleLimit {
                    Text("\(model.shares.count - Self.visibleLimit) more waiting")
                        .font(.footnote)
                        .foregroundStyle(.secondary)
                }
                if let failure = model.failure {
                    Text(failure)
                        .font(.footnote)
                        .foregroundStyle(Color.Theme.danger)
                        .accessibilityIdentifier("shareInboxError")
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(12)
            .background(Color.Theme.accent.opacity(0.08), in: RoundedRectangle(cornerRadius: 12, style: .continuous))
            .padding(.horizontal)
            .padding(.top, 8)
            // Contained, so the identifier names the banner and doesn't
            // replace its rows' and buttons' own.
            .accessibilityElement(children: .contain)
            .accessibilityIdentifier("shareInbox")
        }
    }

    private func row(_ share: WorkoutShare) -> some View {
        let key = share.id.uuidString.lowercased()
        let busy = model.busy.contains(share.id)
        return VStack(alignment: .leading, spacing: 8) {
            HStack(alignment: .top, spacing: 10) {
                ProfileAvatarView(userID: share.from.id, version: share.from.avatarUpdatedAt, size: 36)
                VStack(alignment: .leading, spacing: 2) {
                    Text(WorkoutShareRules.headline(share))
                        .font(.subheadline.weight(.semibold))
                        .accessibilityIdentifier("shareHeadline-\(key)")
                    if let message = share.message {
                        Text("\u{201C}\(message)\u{201D}")
                            .font(.footnote)
                            .foregroundStyle(.secondary)
                            .accessibilityIdentifier("shareMessage-\(key)")
                    }
                }
            }
            HStack {
                Spacer()
                Button("Dismiss") { Task { await model.dismiss(share) } }
                    .buttonStyle(.bordered)
                    .accessibilityIdentifier("dismissShare-\(key)")
                Button("Accept") {
                    Task {
                        if let workout = await model.accept(share) { onAccepted(workout) }
                    }
                }
                .buttonStyle(.borderedProminent)
                .accessibilityIdentifier("acceptShare-\(key)")
            }
            .disabled(busy)
        }
    }
}
