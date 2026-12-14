import SwiftUI

struct BandDefinition {
    let name: String
    let difficulty: String
    let swatchColor: Color
}

let therabandBands: [BandDefinition] = [
    BandDefinition(name: "Tan",    difficulty: "Extra Thin",    swatchColor: Color(red: 0.80, green: 0.69, blue: 0.52)),
    BandDefinition(name: "Yellow", difficulty: "Thin",          swatchColor: Color.yellow),
    BandDefinition(name: "Red",    difficulty: "Medium",        swatchColor: Color.red),
    BandDefinition(name: "Green",  difficulty: "Heavy",         swatchColor: Color(red: 0.18, green: 0.65, blue: 0.18)),
    BandDefinition(name: "Blue",   difficulty: "Extra Heavy",   swatchColor: Color.blue),
    BandDefinition(name: "Black",  difficulty: "Special Heavy", swatchColor: Color(white: 0.15)),
    BandDefinition(name: "Silver", difficulty: "Super Heavy",   swatchColor: Color(white: 0.60)),
    BandDefinition(name: "Gold",   difficulty: "Max",           swatchColor: Color(red: 0.83, green: 0.68, blue: 0.21)),
]

let rogueBands: [BandDefinition] = [
    BandDefinition(name: "Red",    difficulty: "¼\" · 5–35 lbs",    swatchColor: Color.red),
    BandDefinition(name: "Black",  difficulty: "⅜\" · 10–35 lbs",   swatchColor: Color(white: 0.15)),
    BandDefinition(name: "Purple", difficulty: "½\" · 25–65 lbs",   swatchColor: Color.purple),
    BandDefinition(name: "Green",  difficulty: "⅝\" · 35–85 lbs",   swatchColor: Color(red: 0.18, green: 0.65, blue: 0.18)),
    BandDefinition(name: "Blue",   difficulty: "¾\" · 45–120 lbs",  swatchColor: Color.blue),
    BandDefinition(name: "Orange", difficulty: "1⅛\" · 60–150 lbs", swatchColor: Color.orange),
]

func bandsForBrand(_ brand: String) -> [BandDefinition] {
    brand.caseInsensitiveCompare("Theraband") == .orderedSame ? therabandBands : rogueBands
}

func bandSwatchColor(brand: String, color: String) -> Color {
    bandsForBrand(brand).first(where: { $0.name == color })?.swatchColor ?? Color.gray
}
