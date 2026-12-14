import AuthKit
import Foundation
import SwiftUI
import UIKit

struct AuthenticatedAsyncImage<Content: View, Placeholder: View>: View {
    let url: URL
    @ViewBuilder let content: (Image) -> Content
    @ViewBuilder let placeholder: () -> Placeholder

    @State private var image: Image?

    var body: some View {
        Group {
            if let image {
                content(image)
            } else {
                placeholder()
            }
        }
        .task(id: url) {
            var request = URLRequest(url: url)
            if let token = await MainActor.run(body: { AuthManager.shared.currentJWT }) {
                request.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
            }
            guard let (data, response) = try? await URLSession.shared.data(for: request),
                  let http = response as? HTTPURLResponse,
                  (200..<300).contains(http.statusCode),
                  let uiImage = UIImage(data: data) else { return }
            image = Image(uiImage: uiImage)
        }
    }
}
