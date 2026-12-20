import Foundation

/// Something done outside a workout: a ride, a day of climbing. Entered here
/// (`source` "manual") or imported from another service, which `externalURL`
/// links back to. `localDate` is the day the user did it, which the week
/// counts it in. History shows activities beside logged workouts but marks
/// them apart, so one is never mistaken for a logged session.
struct Activity: Identifiable, Codable, Equatable {
    let id: String
    let sport: String
    let name: String
    let startedAt: String
    let localDate: String
    let durationSeconds: Int?
    let movingSeconds: Int?
    let distanceMeters: Double?
    let elevationGainMeters: Double?
    let notes: String?
    let source: String
    let externalID: String?
    let externalURL: String?
    /// A day of climbing's routes, in order. Optional so an activity cached
    /// before climbs came with it still reads; `climbList` is never nil.
    var climbs: [ActivityClimb]?

    enum CodingKeys: String, CodingKey {
        case id, sport, name, notes, source, climbs
        case startedAt = "started_at"
        case localDate = "local_date"
        case durationSeconds = "duration_seconds"
        case movingSeconds = "moving_seconds"
        case distanceMeters = "distance_meters"
        case elevationGainMeters = "elevation_gain_meters"
        case externalID = "external_id"
        case externalURL = "external_url"
    }

    var startedDate: Date? { ServerDate.parse(startedAt) }

    var isManual: Bool { source == "manual" }

    var climbList: [ActivityClimb] { climbs ?? [] }

    /// The activity at its source, when it has a web link there.
    var sourceURL: URL? {
        guard let externalURL, let url = URL(string: externalURL),
              let scheme = url.scheme?.lowercased(), scheme == "https" || scheme == "http" else { return nil }
        return url
    }

    /// The link back to the activity at its source, worded as Strava's brand
    /// guidelines ask ("View on Strava"); nil when there is no web link.
    var sourceLinkTitle: String? {
        guard sourceURL != nil, let sourceName else { return nil }
        return "View on \(sourceName)"
    }

    /// "Strava", "Wahoo", "Mountain Project"; nil for a manual activity.
    var sourceName: String? {
        switch source {
        case "strava": "Strava"
        case "wahoo": "Wahoo"
        case "mountain_project": "Mountain Project"
        default: nil
        }
    }
}

/// A manual activity to create: the body of `POST /activities`. `id` is sent
/// as `client_id`, which makes the create idempotent: when the offline queue
/// retries one whose reply was lost, the API answers the activity it already
/// made instead of making a second. A client never sends a source (it is
/// always manual).
struct ActivityDraft: Identifiable, Equatable, Encodable {
    let id: UUID
    let sport: String
    let name: String
    let localDate: String
    let startedAt: Date
    let durationSeconds: Int?
    let distanceMeters: Double?
    let notes: String?

    init(id: UUID = UUID(), sport: String, name: String, localDate: String, startedAt: Date,
         durationSeconds: Int?, distanceMeters: Double?, notes: String?) {
        self.id = id
        self.sport = sport
        self.name = name
        self.localDate = localDate
        self.startedAt = startedAt
        self.durationSeconds = durationSeconds
        self.distanceMeters = distanceMeters
        self.notes = notes
    }

    private enum CodingKeys: String, CodingKey {
        case sport, name, notes
        case clientID = "client_id"
        case localDate = "local_date"
        case startedAt = "started_at"
        case durationSeconds = "duration_seconds"
        case distanceMeters = "distance_meters"
    }

    private static let timestamp: ISO8601DateFormatter = {
        let f = ISO8601DateFormatter()
        f.formatOptions = [.withInternetDateTime]
        return f
    }()

    func encode(to encoder: Encoder) throws {
        var c = encoder.container(keyedBy: CodingKeys.self)
        try c.encode(id.uuidString.lowercased(), forKey: .clientID)
        try c.encode(sport, forKey: .sport)
        try c.encode(name, forKey: .name)
        try c.encode(localDate, forKey: .localDate)
        try c.encode(Self.timestamp.string(from: startedAt), forKey: .startedAt)
        try c.encodeIfPresent(durationSeconds, forKey: .durationSeconds)
        try c.encodeIfPresent(distanceMeters, forKey: .distanceMeters)
        try c.encodeIfPresent(notes, forKey: .notes)
    }

    /// The draft as the queue keeps it on disk, id included.
    struct Stored: Codable {
        let id: UUID
        let sport: String
        let name: String
        let localDate: String
        let startedAt: Date
        let durationSeconds: Int?
        let distanceMeters: Double?
        let notes: String?
    }

    var stored: Stored {
        Stored(id: id, sport: sport, name: name, localDate: localDate, startedAt: startedAt,
               durationSeconds: durationSeconds, distanceMeters: distanceMeters, notes: notes)
    }

    init(_ stored: Stored) {
        self.init(id: stored.id, sport: stored.sport, name: stored.name, localDate: stored.localDate,
                  startedAt: stored.startedAt, durationSeconds: stored.durationSeconds,
                  distanceMeters: stored.distanceMeters, notes: stored.notes)
    }
}

/// The body of `PATCH /activities/{id}`: what an edit may change. A nil
/// duration is left out, so the stored one is kept.
struct ActivityPatch: Encodable, Equatable {
    let name: String
    let notes: String
    let sport: String
    let durationSeconds: Int?

    enum CodingKeys: String, CodingKey {
        case name, notes, sport
        case durationSeconds = "duration_seconds"
    }
}

/// The SF Symbol for each sport in the sports list, and its label.
enum SportIcon {
    static let fallback = "figure.mixed.cardio"

    private static let symbols: [String: String] = [
        "cycling": "figure.outdoor.cycle",
        "running": "figure.run",
        "swimming": "figure.pool.swim",
        "climbing": "figure.climbing",
        "rowing": "figure.rower",
        "triathlon": "figure.open.water.swim",
        "powerlifting": "figure.strengthtraining.traditional",
        "weightlifting": "figure.strengthtraining.functional",
        "crossfit": "figure.cross.training",
        "yoga": "figure.yoga",
        "pilates": "figure.pilates",
        "martial_arts": "figure.martial.arts",
        "football": "figure.american.football",
        "basketball": "figure.basketball",
        "soccer": "figure.soccer",
        "tennis": "figure.tennis",
        "golf": "figure.golf",
        "skiing": "figure.skiing.downhill",
        "snowboarding": "figure.snowboarding",
        "surfing": "figure.surfing",
    ]

    static var known: [String] { symbols.keys.sorted() }

    static func systemImage(for sport: String) -> String {
        symbols[sport] ?? fallback
    }

    /// The sport's label from the sports list, else its name in words.
    static func label(for sport: String, sports: [Sport]) -> String {
        if let found = sports.first(where: { $0.name == sport }) { return found.label }
        let words = sport.replacingOccurrences(of: "_", with: " ")
        return words.prefix(1).uppercased() + words.dropFirst()
    }
}

enum ActivityFormat {
    /// A history row's last line: "Cycling · outside a workout", naming the
    /// source of an imported one ("· from Wahoo"), or saying a queued one is
    /// waiting to send.
    static func historyCaption(sportLabel: String, sourceName: String?, waiting: Bool = false) -> String {
        var caption = "\(sportLabel) · outside a workout"
        if let sourceName { caption += " · from \(sourceName)" }
        if waiting { caption += " · waiting to send" }
        return caption
    }

    /// "45 min", "1 h", "1 h 5 min", rounded to the minute; nil for none.
    static func duration(_ seconds: Int?) -> String? {
        guard let seconds else { return nil }
        let minutes = Int((Double(seconds) / 60).rounded())
        let h = minutes / 60, m = minutes % 60
        if h == 0 { return "\(m) min" }
        return m == 0 ? "\(h) h" : "\(h) h \(m) min"
    }

    /// "800 m", "25 km", "12.5 km"; nil for none.
    static func distance(_ meters: Double?) -> String? {
        guard let meters else { return nil }
        if meters < 1000 { return "\(Int(meters.rounded())) m" }
        let km = (meters / 100).rounded() / 10
        return km == km.rounded() ? "\(Int(km)) km" : "\(km) km"
    }

    static let dayFormatter: DateFormatter = {
        let f = DateFormatter()
        f.calendar = Calendar(identifier: .gregorian)
        f.locale = Locale(identifier: "en_US_POSIX")
        f.timeZone = .current
        f.dateFormat = "yyyy-MM-dd"
        return f
    }()

    /// A "YYYY-MM-DD" day as a date at its noon, for showing it.
    static func day(_ localDate: String) -> Date? {
        dayFormatter.date(from: localDate).map { $0.addingTimeInterval(12 * 3600) }
    }
}

/// The add and edit form. Its text fields are checked as the API would, so
/// a mistake is said here rather than refused by the server.
struct ActivityForm: Equatable {
    struct Invalid: Error, Equatable {
        let message: String
    }

    var sport = ""
    var name = ""
    var date = Date()
    var minutes = ""
    var kilometres = ""
    var notes = ""

    init() {}

    init(activity: Activity) {
        sport = activity.sport
        name = activity.name
        date = ActivityFormat.day(activity.localDate) ?? activity.startedDate ?? Date()
        minutes = activity.durationSeconds.map { String(Int((Double($0) / 60).rounded())) } ?? ""
        kilometres = activity.distanceMeters.map { meters in
            let km = (meters / 10).rounded() / 100
            return km == km.rounded() ? String(Int(km)) : String(km)
        } ?? ""
        notes = activity.notes ?? ""
    }

    private func checked() -> Result<(name: String, seconds: Int?, meters: Double?), Invalid> {
        let name = name.trimmingCharacters(in: .whitespacesAndNewlines)
        if sport.isEmpty { return .failure(Invalid(message: "Choose a sport.")) }
        if name.isEmpty { return .failure(Invalid(message: "Give it a name.")) }
        let minutesText = minutes.trimmingCharacters(in: .whitespaces)
        var seconds: Int?
        if !minutesText.isEmpty {
            guard minutesText.allSatisfy(\.isASCII), minutesText.allSatisfy(\.isNumber), let m = Int(minutesText) else {
                return .failure(Invalid(message: "Enter the minutes as a whole number."))
            }
            seconds = m * 60
        }
        let kmText = kilometres.trimmingCharacters(in: .whitespaces).replacingOccurrences(of: ",", with: ".")
        var meters: Double?
        if !kmText.isEmpty {
            guard let km = Double(kmText), km >= 0, km.isFinite else {
                return .failure(Invalid(message: "Enter the distance in kilometres."))
            }
            meters = (km * 1000).rounded()
        }
        return .success((name, seconds, meters))
    }

    /// A new manual activity on the form's day.
    func draft() -> Result<ActivityDraft, Invalid> {
        checked().map { checked in
            let trimmedNotes = notes.trimmingCharacters(in: .whitespacesAndNewlines)
            return ActivityDraft(sport: sport, name: checked.name, localDate: ActivityFormat.dayFormatter.string(from: date),
                                 startedAt: date, durationSeconds: checked.seconds, distanceMeters: checked.meters,
                                 notes: trimmedNotes.isEmpty ? nil : trimmedNotes)
        }
    }

    /// An edit: the fields `PATCH /activities/{id}` takes. The date and
    /// distance cannot change.
    func patch() -> Result<ActivityPatch, Invalid> {
        checked().map { ActivityPatch(name: $0.name, notes: notes, sport: sport, durationSeconds: $0.seconds) }
    }
}

/// One row of history: a logged workout, an activity, or a manual activity
/// still waiting in the offline queue.
enum HistoryItem: Identifiable {
    case log(WorkoutLogSummary)
    case activity(Activity)
    case queued(ActivityDraft)

    var id: String {
        switch self {
        case .log(let log): "log:\(log.id)"
        case .activity(let activity): "activity:\(activity.id)"
        case .queued(let draft): "queued:\(draft.id)"
        }
    }

    var date: Date {
        switch self {
        case .log(let log): log.parsedDate ?? .distantPast
        case .activity(let activity): activity.startedDate ?? ActivityFormat.day(activity.localDate) ?? .distantPast
        case .queued(let draft): draft.startedAt
        }
    }

    /// Whether the row was done outside a workout, and so is no logged session.
    var isOutsideWorkout: Bool {
        if case .log = self { return false }
        return true
    }

    /// Workouts, activities and queued activities together, newest first.
    static func merge(logs: [WorkoutLogSummary], activities: [Activity], queued: [ActivityDraft]) -> [HistoryItem] {
        let items = logs.map(HistoryItem.log) + activities.map(HistoryItem.activity) + queued.map(HistoryItem.queued)
        return items.sorted { a, b in
            a.date == b.date ? a.id < b.id : a.date > b.date
        }
    }
}
