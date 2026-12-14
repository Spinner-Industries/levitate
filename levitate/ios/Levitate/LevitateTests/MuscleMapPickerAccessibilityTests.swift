import XCTest
@testable import Levitate

/// #2414: each muscle's VoiceOver element on the muscle map picker sits inside
/// the muscle, so VoiceOver's activation point, and a UI test's tap on the
/// element, select it. Hamstring's used to be the gap between the legs.
@MainActor
final class MuscleMapPickerAccessibilityTests: XCTestCase {
    /// A side as the picker sheet draws it on an iPhone (about 172pt wide),
    /// and at the sheet's 420pt height cap.
    private func sizes(for gender: MuscleMapView.Gender) -> [CGSize] {
        [CGSize(width: 172, height: 172 / gender.sideAspectRatio),
         CGSize(width: 420 * gender.sideAspectRatio, height: 420)]
    }

    func testEveryMusclesActivationPointSelectsIt() throws {
        for gender in MuscleMapView.Gender.allCases {
            for side in MuscleMapPicker.Side.allCases {
                for size in sizes(for: gender) {
                    let targets = MuscleMapPicker.accessibilityTargets(gender: gender, side: side, size: size)
                    XCTAssertFalse(targets.isEmpty, "\(gender) \(side)")
                    for target in targets {
                        let region = try XCTUnwrap(target.region, "\(gender) \(side)")
                        let name = "\(gender) \(side) \(region) at \(size)"
                        let tapped = try XCTUnwrap(target.tapped, "\(name): the activation point is outside every muscle")
                        // A tap on the adductors selects the hamstring they're drawn inside.
                        XCTAssertTrue(BodyRegion.covered(by: tapped).contains(region), "\(name) selects \(tapped)")
                    }
                }
            }
        }
    }

    func testTheActivationPointIsTheElementsCentre() {
        // So a tap at the centre of the element's frame selects the muscle too.
        for gender in MuscleMapView.Gender.allCases {
            for side in MuscleMapPicker.Side.allCases {
                for target in MuscleMapPicker.accessibilityTargets(gender: gender, side: side, size: sizes(for: gender)[0]) {
                    XCTAssertEqual(target.activationPoint.x, target.frame.midX, accuracy: 0.001)
                    XCTAssertEqual(target.activationPoint.y, target.frame.midY, accuracy: 0.001)
                    XCTAssertGreaterThan(target.frame.width, 0, target.region ?? "")
                    XCTAssertGreaterThan(target.frame.height, 0, target.region ?? "")
                }
            }
        }
    }

    func testHamstringIsSelectableOnTheBackOfEitherBody() throws {
        for gender in MuscleMapView.Gender.allCases {
            let targets = MuscleMapPicker.accessibilityTargets(gender: gender, side: .back, size: sizes(for: gender)[0])
            let hamstring = try XCTUnwrap(targets.first { $0.region == "hamstring" }, "\(gender)")
            XCTAssertEqual(hamstring.tapped, "hamstring", "\(gender)")
        }
    }

    func testTheElementsScaleWithTheDrawing() {
        let full = MuscleMapPicker.accessibilityTargets(gender: .male, side: .back, size: CGSize(width: 727, height: 1280))
        let half = MuscleMapPicker.accessibilityTargets(gender: .male, side: .back, size: CGSize(width: 363.5, height: 640))
        XCTAssertEqual(full.map(\.region), half.map(\.region))
        for (full, scaled) in zip(full, half) {
            XCTAssertEqual(scaled.activationPoint.x, full.activationPoint.x / 2, accuracy: 0.001)
            XCTAssertEqual(scaled.activationPoint.y, full.activationPoint.y / 2, accuracy: 0.001)
        }
    }
}
