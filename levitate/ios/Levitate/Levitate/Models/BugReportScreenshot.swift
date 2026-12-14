import UIKit

/// The screenshot a bug report carries: a JPEG with its long edge at most
/// 1280 px, at quality 0.6, and dropped rather than sent if it is still over
/// 400 KB (ADR 045).
enum BugReportScreenshot {
    static let maxLongEdge: CGFloat = 1280
    static let quality: CGFloat = 0.6
    static let maxBytes = 400 * 1024

    /// Draws `window` as it is on screen.
    static func capture(_ window: UIWindow) -> UIImage {
        UIGraphicsImageRenderer(bounds: window.bounds).image { _ in
            window.drawHierarchy(in: window.bounds, afterScreenUpdates: false)
        }
    }

    /// `image` as the report's JPEG, or nil if it cannot be made small enough.
    static func encode(_ image: UIImage, maxBytes: Int = maxBytes) -> Data? {
        let pixelSize = CGSize(width: image.size.width * image.scale, height: image.size.height * image.scale)
        let longEdge = max(pixelSize.width, pixelSize.height)
        guard longEdge > 0 else { return nil }
        let ratio = min(1, maxLongEdge / longEdge)
        let target = CGSize(width: (pixelSize.width * ratio).rounded(), height: (pixelSize.height * ratio).rounded())

        let format = UIGraphicsImageRendererFormat()
        format.scale = 1
        format.opaque = true
        let resized = UIGraphicsImageRenderer(size: target, format: format).image { _ in
            image.draw(in: CGRect(origin: .zero, size: target))
        }
        guard let data = resized.jpegData(compressionQuality: quality), data.count <= maxBytes else { return nil }
        return data
    }
}
