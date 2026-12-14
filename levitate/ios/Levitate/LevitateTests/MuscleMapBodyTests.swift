import XCTest
@testable import Levitate

/// #2262: the body shown on muscle maps, chosen in Profile.
@MainActor
final class MuscleMapBodyTests: XCTestCase {
    func testTheChoiceIsStoredByItsRawValue() {
        XCTAssertEqual(MuscleMapView.Gender(rawValue: "female"), .female)
        XCTAssertEqual(MuscleMapView.Gender(rawValue: "male"), .male)
        XCTAssertNil(MuscleMapView.Gender(rawValue: "other"))
        XCTAssertEqual(MuscleMapView.Gender.storageKey, "muscleMapBody")
    }

    func testTheDefaultIsMale() {
        let defaults = UserDefaults(suiteName: #function)!
        defaults.removePersistentDomain(forName: #function)
        XCTAssertEqual(MuscleMapView.Gender.stored(in: defaults), .male)
        defaults.set("female", forKey: MuscleMapView.Gender.storageKey)
        XCTAssertEqual(MuscleMapView.Gender.stored(in: defaults), .female)
        defaults.set("other", forKey: MuscleMapView.Gender.storageKey)
        XCTAssertEqual(MuscleMapView.Gender.stored(in: defaults), .male)
    }

    func testEachBodyOffersATitle() {
        XCTAssertEqual(MuscleMapView.Gender.allCases.map(\.title), ["Male", "Female"])
    }

    func testEachBodyKeepsItsDrawingsProportions() {
        XCTAssertEqual(MuscleMapView.Gender.male.sideAspectRatio, 727.0 / 1280.0)
        XCTAssertEqual(MuscleMapView.Gender.female.sideAspectRatio, 650.0 / 1450.0)
    }

    func testTheMapKeepsTheBodyItWasGiven() {
        XCTAssertEqual(MuscleMapView(primary: ["biceps"], secondary: [], gender: .female).gender, .female)
        XCTAssertEqual(MuscleMapView(intensities: ["biceps": 1], gender: .female).gender, .female)
        XCTAssertEqual(MuscleMapView(primary: ["biceps"], secondary: []).gender, .male)
    }
}
