import XCTest
import SwiftUI
@testable import Levitate

/// What You Lead and App Leads share: the rest timer's digits and ring, and
/// the Log Set button's wording and drawing.
final class SessionComponentsTests: XCTestCase {

    // MARK: - Rest timer

    func testRestDigitsReadAsMinutesAndSeconds() {
        XCTAssertEqual(RestTimer.digits(0), "0:00")
        XCTAssertEqual(RestTimer.digits(5), "0:05")
        XCTAssertEqual(RestTimer.digits(90), "1:30")
        XCTAssertEqual(RestTimer.digits(600), "10:00")
    }

    func testDigitsAreTheRestColourUntilTheSessionIsPaused() {
        XCTAssertEqual(RestTimer.digitColor(isPaused: false), Color.Theme.rest)
        XCTAssertEqual(RestTimer.digitColor(isPaused: true), Color.Theme.warning)
    }

    /// The digits and stroke keep their share of the ring at every size, and
    /// "0:00" fits inside the stroke without shrinking.
    func testDigitsFitInsideTheRingAtEverySize() {
        for size in [RestTimer.paneRingSize, RestTimer.columnRingSize, RestTimer.fullScreenRingSize] {
            // A monospaced digit is about 0.6 of its point size wide.
            let text = RestTimer.digitSize(ring: size) * 0.6 * 4
            // RestRingView pads its content by twice the stroke on each side.
            let inside = size - RestTimer.lineWidth(ring: size) * 4
            XCTAssertLessThanOrEqual(text, inside + 1, "\(size) pt ring")
        }
    }

    func testAFullScreenRestHasTheLargestRing() {
        XCTAssertGreaterThan(RestTimer.fullScreenRingSize, RestTimer.columnRingSize)
        XCTAssertGreaterThan(RestTimer.columnRingSize, RestTimer.paneRingSize)
    }

    // MARK: - Log Set

    func testLogSetWording() {
        XCTAssertEqual(LogSetButton.Kind.set.title, "Log Set")
        XCTAssertEqual(LogSetButton.Kind.time.title, "Log Time")
        XCTAssertEqual(LogSetButton.Kind.stopEarly.title, "Stop Early")
    }

    func testEachKindHasItsOwnIcon() {
        let icons = LogSetButton.Kind.allCases.map(\.systemImage)
        XCTAssertEqual(Set(icons).count, icons.count)
        for icon in icons { XCTAssertNotNil(UIImage(systemName: icon), icon) }
    }

    /// You Lead's cards are list rows, and a list restyles a `Label`: it drew
    /// the icon in the accent colour on the accent button and reserved a column
    /// for it, which truncated the title on a small phone (#255). The button
    /// must draw the same in a list as outside one, as App Leads shows it.
    @MainActor
    func testLogSetDrawsTheSameInAListAsOutsideOne() throws {
        for typeSize in [DynamicTypeSize.large, .accessibility5] {
            for kind in LogSetButton.Kind.allCases {
                let name = "\(kind.title) at \(typeSize)"
                // The card's inset and padding on each side.
                let button = LogSetButton(kind: kind) {}
                    .padding(.horizontal, 32)
                    .dynamicTypeSize(typeSize)
                let plain = try labelInk(of: button, name: "\(name), outside a list")
                let inList = try labelInk(of: List {
                    button
                        .listRowInsets(EdgeInsets())
                        .listRowSeparator(.hidden)
                        .listRowBackground(Color.black)
                }
                .listStyle(.plain)
                .scrollContentBackground(.hidden)
                .scrollIndicators(.hidden), name: "\(name), in a list")

                XCTAssertEqual(inList.minX, plain.minX, accuracy: 2, name)
                XCTAssertEqual(inList.maxX, plain.maxX, accuracy: 2, name)
                XCTAssertEqual(Double(inList.pixels), Double(plain.pixels), accuracy: Double(plain.pixels) * 0.05, name)
            }
        }
    }

    /// Draws `view` on black in a window as wide as an iPhone 13 and measures
    /// its white pixels: the button's icon and title, not its accent fill.
    @MainActor
    private func labelInk(of view: some View, name: String) throws -> (minX: CGFloat, maxX: CGFloat, pixels: Int) {
        let scene = try XCTUnwrap(UIApplication.shared.connectedScenes.compactMap { $0 as? UIWindowScene }.first)
        let window = UIWindow(windowScene: scene)
        window.frame = CGRect(x: 0, y: 0, width: 390, height: 400)
        window.overrideUserInterfaceStyle = .light
        let host = UIHostingController(rootView: ZStack {
            Color.black.ignoresSafeArea()
            view
        })
        window.rootViewController = host
        window.isHidden = false
        defer { window.isHidden = true }
        window.layoutIfNeeded()
        // A list fills in its rows on the next turn of the run loop.
        RunLoop.current.run(until: Date().addingTimeInterval(0.3))

        let format = UIGraphicsImageRendererFormat()
        // The screen's own scale, so a row's position never blurs its edges.
        format.scale = scene.screen.scale
        let image = UIGraphicsImageRenderer(bounds: window.bounds, format: format).image { _ in
            window.drawHierarchy(in: window.bounds, afterScreenUpdates: true)
        }
        let attachment = XCTAttachment(image: image)
        attachment.name = name
        attachment.lifetime = .keepAlways
        add(attachment)

        let cgImage = try XCTUnwrap(image.cgImage)
        let width = cgImage.width, height = cgImage.height
        var data = [UInt8](repeating: 0, count: width * height * 4)
        let context = try XCTUnwrap(CGContext(data: &data, width: width, height: height, bitsPerComponent: 8,
                                              bytesPerRow: width * 4, space: CGColorSpaceCreateDeviceRGB(),
                                              bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue))
        context.draw(cgImage, in: CGRect(x: 0, y: 0, width: width, height: height))
        var minX = width, maxX = -1, pixels = 0
        for y in 0..<height {
            for x in 0..<width {
                let i = (y * width + x) * 4
                guard min(data[i], data[i + 1], data[i + 2]) > 200 else { continue }
                minX = min(minX, x)
                maxX = max(maxX, x)
                pixels += 1
            }
        }
        XCTAssertGreaterThan(pixels, 0, "\(name) drew no label")
        return (CGFloat(minX) / format.scale, CGFloat(maxX) / format.scale, pixels)
    }
}
