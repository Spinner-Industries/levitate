import SwiftUI
import AuthKit

/// An activity's row in history: its sport icon, name, date, duration and
/// distance, and for a day of climbing its climbs and hardest send, marked as
/// done outside a workout and, imported, with where from. A queued one (made
/// offline) says it is waiting to send.
struct ActivityHistoryRow: View {
    let sport: String
    let name: String
    let date: Date?
    let durationSeconds: Int?
    let distanceMeters: Double?
    let sports: [Sport]
    var waiting = false
    /// "4 climbs · hardest 5.12a, V4", for a day of climbing with climbs.
    var climbsSummary: String?
    /// "Wahoo", "Strava": where an imported activity came from.
    var sourceName: String?

    private var sportLabel: String { SportIcon.label(for: sport, sports: sports) }

    var body: some View {
        HStack(alignment: .top, spacing: 12) {
            Image(systemName: SportIcon.systemImage(for: sport))
                .font(.title3)
                .foregroundStyle(Color.Theme.accent)
                .frame(width: 28)
                .accessibilityLabel(sportLabel)
            VStack(alignment: .leading, spacing: 5) {
                HStack {
                    Text(name)
                        .font(.body.weight(.semibold))
                    Spacer()
                    if let date {
                        Text(date, format: .dateTime.month(.abbreviated).day().year())
                            .font(.caption)
                            .foregroundStyle(.secondary)
                    }
                }
                HStack(spacing: 12) {
                    if let duration = ActivityFormat.duration(durationSeconds) {
                        Label(duration, systemImage: "clock")
                    }
                    if let distance = ActivityFormat.distance(distanceMeters) {
                        Label(distance, systemImage: "point.topleft.down.to.point.bottomright.curvepath")
                    }
                }
                .font(.caption)
                .foregroundStyle(.secondary)
                if let climbsSummary {
                    Label(climbsSummary, systemImage: "figure.climbing")
                        .font(.caption)
                        .foregroundStyle(.secondary)
                }
                Text(ActivityFormat.historyCaption(sportLabel: sportLabel, sourceName: sourceName, waiting: waiting))
                    .font(.caption2)
                    .foregroundStyle(.tertiary)
            }
        }
        .padding(.vertical, 2)
        .accessibilityElement(children: .combine)
    }
}

/// An activity: what it was, its notes, and a link to it at its source. It
/// can be edited (name, sport, duration, notes) or deleted.
struct ActivityDetailView: View {
    @State private var activity: Activity
    let sports: [Sport]
    let onChanged: () -> Void

    @Environment(\.dismiss) private var dismiss
    @State private var showEdit = false
    @State private var confirmDelete = false
    @State private var isDeleting = false
    @State private var actionError: Error?

    init(activity: Activity, sports: [Sport], onChanged: @escaping () -> Void) {
        self._activity = State(initialValue: activity)
        self.sports = sports
        self.onChanged = onChanged
    }

    var body: some View {
        NavigationStack {
            List {
                Section {
                    Label(SportIcon.label(for: activity.sport, sports: sports),
                          systemImage: SportIcon.systemImage(for: activity.sport))
                        .accessibilityIdentifier("activityDetailSport")
                    if let day = ActivityFormat.day(activity.localDate) {
                        LabeledContent("Date") {
                            Text(day, format: .dateTime.weekday(.wide).month(.abbreviated).day().year())
                        }
                    }
                    if let duration = ActivityFormat.duration(activity.durationSeconds) {
                        LabeledContent("Duration", value: duration)
                            .accessibilityIdentifier("activityDetailDuration")
                    } else if !activity.climbList.isEmpty {
                        // An import has no duration; Edit sets one.
                        LabeledContent("Duration", value: "Not set")
                            .accessibilityIdentifier("activityDetailDuration")
                    }
                    if let moving = ActivityFormat.duration(activity.movingSeconds) {
                        LabeledContent("Moving Time", value: moving)
                    }
                    if let distance = ActivityFormat.distance(activity.distanceMeters) {
                        LabeledContent("Distance", value: distance)
                    }
                    if let elevation = activity.elevationGainMeters {
                        LabeledContent("Elevation Gain", value: "\(Int(elevation.rounded())) m")
                    }
                } footer: {
                    Text(activity.sourceName.map { "Done outside a workout, from \($0)." }
                         ?? "Done outside a workout, so it counts in your week but is not a logged session.")
                }
                if !activity.climbList.isEmpty {
                    Section {
                        ForEach(activity.climbList) { climb in
                            ClimbRow(climb: climb)
                        }
                    } header: {
                        Text(ClimbFormat.summary(activity.climbList) ?? "Climbs")
                    } footer: {
                        Text("Climbs are imported from Mountain Project on the website; import a newer export there to add more.")
                    }
                }
                if let notes = activity.notes, !notes.isEmpty {
                    Section("Notes") {
                        Text(notes)
                    }
                }
                if let url = activity.sourceURL, let title = activity.sourceLinkTitle {
                    Section {
                        // Worded and set in bold as Strava's brand guidelines ask.
                        Link(destination: url) {
                            Label(title, systemImage: "arrow.up.right.square")
                                .bold()
                        }
                        .accessibilityIdentifier("activitySourceLink")
                    } footer: {
                        if activity.source == "strava" {
                            Image("PoweredByStrava")
                                .resizable()
                                .scaledToFit()
                                .frame(height: 15)
                                .accessibilityLabel("Powered by Strava")
                        }
                    }
                }
                Section {
                    Button(role: .destructive) {
                        confirmDelete = true
                    } label: {
                        Label("Delete Activity", systemImage: "trash")
                    }
                    .disabled(isDeleting)
                    .accessibilityIdentifier("activityDeleteButton")
                }
            }
            .navigationTitle(activity.name)
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarLeading) {
                    Button("Done") { dismiss() }
                }
                ToolbarItem(placement: .topBarTrailing) {
                    Button("Edit") { showEdit = true }
                        .accessibilityIdentifier("activityEditButton")
                }
            }
            .sheet(isPresented: $showEdit) {
                ActivityEditorSheet(activity: activity, sports: sports) { result in
                    if case .updated(let updated) = result { activity = updated }
                    onChanged()
                }
            }
            .confirmationDialog("Delete this activity?", isPresented: $confirmDelete, titleVisibility: .visible) {
                Button("Delete", role: .destructive) { delete() }
            } message: {
                Text(activity.isManual ? "This cannot be undone." : "It will not be imported again.")
            }
            .errorAlert("Couldn't Delete", error: $actionError)
        }
    }

    private func delete() {
        isDeleting = true
        Task {
            do {
                try await APIClient.shared.deleteActivity(id: activity.id)
                onChanged()
                dismiss()
            } catch {
                actionError = error
                isDeleting = false
            }
        }
    }
}

/// One climb on the activity screen: its route, linked to the route's page
/// as its own element, then grade, type, style and pitches, and its notes.
private struct ClimbRow: View {
    let climb: ActivityClimb

    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            if let url = climb.routeURL {
                Link(destination: url) {
                    Label(climb.routeName, systemImage: "arrow.up.right.square")
                        .font(.body.weight(.semibold))
                }
                .accessibilityIdentifier("activityClimbLink")
            } else {
                Text(climb.routeName)
                    .font(.body.weight(.semibold))
            }
            Text(ClimbFormat.line(climb))
                .font(.subheadline)
                .foregroundStyle(.secondary)
                .accessibilityIdentifier("activityClimbLine")
            if let notes = climb.notes, !notes.isEmpty {
                Text(notes)
                    .font(.caption)
                    .foregroundStyle(.secondary)
            }
        }
        .padding(.vertical, 2)
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("activityClimbRow")
    }
}

/// Adds a manual activity (`activity` nil) or edits one. A new one goes
/// through `ActivityQueue`, so made offline it waits there and is sent once.
/// An edit can change what the API lets it: sport, name, duration and notes.
struct ActivityEditorSheet: View {
    enum Outcome {
        case created
        /// Made offline: it waits in the queue.
        case queued
        case updated(Activity)
    }

    let activity: Activity?
    let onSaved: (Outcome) -> Void

    @Environment(\.dismiss) private var dismiss
    @State private var form: ActivityForm
    @State private var sports: [Sport]
    @State private var isSaving = false
    @State private var errorMessage: String?

    init(activity: Activity?, sports: [Sport], onSaved: @escaping (Outcome) -> Void) {
        self.activity = activity
        self.onSaved = onSaved
        self._form = State(initialValue: activity.map(ActivityForm.init(activity:)) ?? ActivityForm())
        self._sports = State(initialValue: sports)
    }

    private struct SportChoice: Identifiable {
        let name: String
        let label: String
        var id: String { name }
    }

    /// The sports list, else every sport with an icon, so an activity can be
    /// added offline.
    private var sportChoices: [SportChoice] {
        if !sports.isEmpty { return sports.filter(\.isActive).map { SportChoice(name: $0.name, label: $0.label) } }
        return SportIcon.known.map { SportChoice(name: $0, label: SportIcon.label(for: $0, sports: [])) }
    }

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    Picker("Sport", selection: $form.sport) {
                        Text("Choose…").tag("")
                        ForEach(sportChoices) { sport in
                            Label(sport.label, systemImage: SportIcon.systemImage(for: sport.name)).tag(sport.name)
                        }
                    }
                    .accessibilityIdentifier("activitySportPicker")
                    TextField("Name", text: $form.name)
                        .accessibilityIdentifier("activityNameField")
                    DatePicker("Date", selection: $form.date, in: ...Date(), displayedComponents: .date)
                        .disabled(activity != nil)
                }
                Section {
                    HStack {
                        TextField("Duration", text: $form.minutes)
                            .keyboardType(.numberPad)
                            .accessibilityIdentifier("activityMinutesField")
                        Text("min").foregroundStyle(.secondary)
                    }
                    HStack {
                        TextField("Distance (optional)", text: $form.kilometres)
                            .keyboardType(.decimalPad)
                            .disabled(activity != nil)
                            .accessibilityIdentifier("activityDistanceField")
                        Text("km").foregroundStyle(.secondary)
                    }
                } footer: {
                    if activity != nil {
                        Text("The date and distance can't be changed. Delete the activity and add it again instead.")
                    }
                }
                Section("Notes") {
                    TextField("Notes (optional)", text: $form.notes, axis: .vertical)
                        .lineLimit(2...5)
                }
                if let errorMessage {
                    Section { Text(errorMessage).foregroundStyle(Color.Theme.danger) }
                }
            }
            .navigationTitle(activity == nil ? "Add Activity" : "Edit Activity")
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarLeading) {
                    Button("Cancel") { dismiss() }
                }
                ToolbarItem(placement: .topBarTrailing) {
                    Button("Save") { save() }
                        .disabled(isSaving)
                        .accessibilityIdentifier("activitySaveButton")
                }
            }
            .task {
                guard sports.isEmpty, let loaded = try? await APIClient.shared.fetchSports() else { return }
                sports = loaded
            }
        }
    }

    private func save() {
        errorMessage = nil
        if let activity {
            switch form.patch() {
            case .failure(let invalid):
                errorMessage = invalid.message
            case .success(let patch):
                isSaving = true
                Task {
                    do {
                        let updated = try await APIClient.shared.updateActivity(id: activity.id, patch)
                        onSaved(.updated(updated))
                        dismiss()
                    } catch {
                        errorMessage = LoadFailure.message(for: error)
                        isSaving = false
                    }
                }
            }
            return
        }
        switch form.draft() {
        case .failure(let invalid):
            errorMessage = invalid.message
        case .success(let draft):
            isSaving = true
            Task {
                switch await ActivityQueue.shared.submit(draft) {
                case .sent:
                    onSaved(.created)
                    dismiss()
                case .queued:
                    onSaved(.queued)
                    dismiss()
                case .rejected(let message):
                    errorMessage = message.isEmpty ? LoadFailure.genericMessage : message
                    isSaving = false
                }
            }
        }
    }
}
