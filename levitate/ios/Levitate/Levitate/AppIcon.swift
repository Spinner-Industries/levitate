/// The one SF Symbol for each concept the app names, so the
/// tabs, Profile, admin, Train and the pickers draw a band, a machine or a
/// workout the same way everywhere, and no two concepts share a symbol.
///
/// Symbols, not the equipment SVGs: those are 1024-point artwork that would
/// need sizing at every label, tab item and empty state. A user-chosen movement
/// or progression icon (`MovementIcon`) is content, not a concept, and isn't here.
enum AppIcon: String, CaseIterable {
    // Tabs
    case home, train, progress, library, profile

    case workout, progression, exercise, movement, muscle
    case gym, band, machine, weightType
    case bodyweight, strength, records, reports, checkpoints
    case injuries, goals, reviewQueue, science, integrations, settings

    var systemImage: String {
        switch self {
        case .home:        "house"
        case .train:       "figure.strengthtraining.traditional"
        case .progress:    "chart.xyaxis.line"
        case .library:     "books.vertical"
        case .profile:     "person.circle"
        case .workout:     "list.bullet.clipboard"
        case .progression: "stairs"
        case .exercise:    "dumbbell"
        case .movement:    "figure.strengthtraining.functional"
        case .muscle:      "figure.arms.open"
        case .gym:         "building.2"
        case .band:        "circle.dotted"
        case .machine:     "figure.rower"
        case .weightType:  "square.stack.3d.up"
        case .bodyweight:  "scalemass"
        case .strength:    "chart.line.uptrend.xyaxis"
        case .records:     "trophy"
        case .reports:     "chart.bar.xaxis"
        case .checkpoints: "flag.checkered"
        case .injuries:    "bandage"
        case .goals:       "target"
        case .reviewQueue: "tray.full"
        case .science:     "text.book.closed"
        case .integrations: "link"
        case .settings:    "gearshape"
        }
    }
}
