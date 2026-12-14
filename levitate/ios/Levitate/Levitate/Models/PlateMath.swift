import Foundation

/// The plate calculator for bar exercises (#2359): which plates go on each side
/// for a target weight, or the closest weight the bar and plates can make.
enum PlateMath {
    static let barWeightTypes: Set<String> = ["barbell", "ez_bar", "ezBar", "trap_bar", "landmine"]

    static let barKeyPrefix = "plateBarWeight."
    static let platesKeyPrefix = "plateSet."

    struct Load: Equatable {
        /// Heaviest first.
        let perSide: [Double]
        let total: Double
        let isExact: Bool
    }

    static func applies(to weightType: String?) -> Bool {
        weightType.map(barWeightTypes.contains) ?? false
    }

    /// A landmine bar is loaded at one end only.
    static func loadedSides(weightType: String?) -> Int {
        weightType == "landmine" ? 1 : 2
    }

    static func defaultBar(unit: String) -> Double { unit == "kg" ? 20 : 45 }

    static func defaultPlates(unit: String) -> [Double] {
        unit == "kg" ? [25, 20, 15, 10, 5, 2.5, 1.25] : [45, 35, 25, 10, 5, 2.5]
    }

    /// Plates offered in Profile → Equipment, each switched on or off.
    static func plateChoices(unit: String) -> [Double] {
        unit == "kg" ? [25, 20, 15, 10, 5, 2.5, 2, 1.5, 1.25, 1, 0.5] : [55, 45, 35, 25, 15, 10, 5, 2.5, 1.25]
    }

    /// The bar weight saved for `unit`; zero means none saved.
    static func bar(stored: Double, unit: String) -> Double {
        stored > 0 ? stored : defaultBar(unit: unit)
    }

    /// The plate set saved as "45,25,10"; empty means none saved.
    static func plates(stored: String, unit: String) -> [Double] {
        let parsed = stored.split(separator: ",").compactMap { Double($0) }.filter { $0 > 0 }
        return parsed.isEmpty ? defaultPlates(unit: unit) : parsed.sorted(by: >)
    }

    static func storedPlates(_ plates: [Double]) -> String {
        plates.sorted(by: >).map(SetQuickFill.format).joined(separator: ",")
    }

    /// The fewest plates per side, heaviest plates first on a tie, that load the
    /// bar to `target`; when no combination makes it exactly, the closest total,
    /// the lighter one when two are equally close. Each plate size is assumed
    /// to come in as many pairs as needed.
    static func load(target: Double, bar: Double, plates: [Double], sides: Int = 2) -> Load {
        let hundredths = plates.map { Int(($0 * 100).rounded()) }.filter { $0 > 0 }
        let emptyBar = Load(perSide: [], total: bar, isExact: abs(target - bar) < 0.001)
        guard target > bar, !hundredths.isEmpty else { return emptyBar }

        // Count in the plates' common step so the search stays small.
        let step = hundredths.reduce(0, gcd)
        let units = Array(Set(hundredths.map { $0 / step })).sorted(by: >)
        let perSideTarget = (target - bar) * 100 / Double(sides) / Double(step)
        let limit = Int(perSideTarget.rounded(.up)) + units[0]

        var best: [[Int]?] = Array(repeating: nil, count: limit + 1)
        best[0] = []
        for amount in 1...limit {
            for plate in units where plate <= amount {
                guard let previous = best[amount - plate] else { continue }
                let candidate = (previous + [plate]).sorted(by: >)
                if let current = best[amount], !isBetter(candidate, than: current) { continue }
                best[amount] = candidate
            }
        }

        var chosen = 0
        for amount in 0...limit where best[amount] != nil {
            if abs(Double(amount) - perSideTarget) < abs(Double(chosen) - perSideTarget) { chosen = amount }
        }
        let perSide = (best[chosen] ?? []).map { Double($0 * step) / 100 }
        let total = bar + perSide.reduce(0, +) * Double(sides)
        return Load(perSide: perSide, total: total, isExact: abs(total - target) < 0.001)
    }

    private static func isBetter(_ a: [Int], than b: [Int]) -> Bool {
        if a.count != b.count { return a.count < b.count }
        return a.lexicographicallyPrecedes(b, by: >)
    }

    private static func gcd(_ a: Int, _ b: Int) -> Int {
        b == 0 ? a : gcd(b, a % b)
    }
}
