import SwiftUI

struct UpdateRequiredView: View {
    let appStoreURL: URL

    var body: some View {
        VStack(spacing: 24) {
            Image(systemName: "arrow.down.app.fill")
                .font(.system(size: 56))
                .foregroundStyle(.tint)
            Text("Update required")
                .font(.largeTitle.bold())
            Text("A newer version of Levitate is required to continue.")
                .multilineTextAlignment(.center)
                .foregroundStyle(.secondary)
            Link("Update on the App Store", destination: appStoreURL)
                .buttonStyle(.borderedProminent)
                .controlSize(.large)
        }
        .padding(32)
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(Color(.systemBackground).ignoresSafeArea())
    }
}
