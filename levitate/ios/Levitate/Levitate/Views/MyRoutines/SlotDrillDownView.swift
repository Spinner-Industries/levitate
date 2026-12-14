import SwiftUI
import AuthKit

/// The add flow (ADR 042): an "Add by" picker chooses the level — Body area,
/// Movement, Exercise (any equipment) or Exact exercise — and one searchable
/// list for it adds at that level. A movement row's arrow opens its exercises
/// and an exercise row's its equipment; picking equipment adds that exact
/// exercise. The sheet opens on the last level used. In a running workout it
/// adds to the session only (#2205): each pick is built by `session` and
/// returned at once, and nothing is saved to the workout.
struct SlotDrillDownView: View {
    @Environment(\.dismiss) private var dismiss

    let workoutId: String
    let sections: [WorkoutSection]
    /// The group being added into, whose section is fixed.
    var supersetId: String?
    var lockedSection: String?
    var lockedSectionId: String?
    var onWorkoutReplaced: (String) -> Void
    var onAdded: (WorkoutExercise) -> Void
    /// Set when adding to a running session rather than the saved workout.
    private var session: SessionAdd?

    /// What tapping a row or an equipment pick opens.
    enum Adding: Identifiable {
        case slot(MovementSlotTarget)
        case exercise(Exercise)

        var id: String {
            switch self {
            case .slot(.bodyArea(let groups)): return "area:" + groups.joined(separator: "|")
            case .slot(.movement(let id, _)): return "movement:" + id
            case .slot(.family(let id, _, _, _)): return "family:" + id
            case .exercise(let exercise): return "exercise:" + exercise.id
            }
        }
    }

    enum Step: Hashable {
        case movement(id: String, name: String)
        case family(ExerciseFamily, movementName: String)
    }

    @State private var level: SlotDrillDown.Level
    @State private var path: [Step] = []
    @State private var muscles: [Muscle] = []
    @State private var movements: [Movement] = []
    @State private var families: [ExerciseFamily] = []
    @State private var catalog: [Exercise] = []
    @State private var mine: [Exercise] = []
    @State private var isLoading = true
    @State private var selectedGroups: Set<String> = []
    @State private var chipGroups: Set<String> = []
    @State private var searchText = ""
    @State private var adding: Adding?
    /// The `body_region` tapped on the map, narrowing the Movement and Exercise lists.
    @State private var muscleRegion: String?
    @State private var showMuscleMap = false

    init(workoutId: String, sections: [WorkoutSection], supersetId: String? = nil,
         lockedSection: String? = nil, lockedSectionId: String? = nil,
         onWorkoutReplaced: @escaping (String) -> Void = { _ in },
         onAdded: @escaping (WorkoutExercise) -> Void) {
        self.workoutId = workoutId
        self.sections = sections
        self.supersetId = supersetId
        self.lockedSection = lockedSection
        self.lockedSectionId = lockedSectionId
        self.onWorkoutReplaced = onWorkoutReplaced
        self.onAdded = onAdded
        _level = State(initialValue: SlotDrillDown.initialLevel(
            stored: UserDefaults.standard.string(forKey: SlotDrillDown.lastLevelKey)))
    }

    /// Adds to a running session: the same levels, opening on the same last
    /// level, but a pick is built by `session` without the slot editor or
    /// details screen and without saving.
    init(session: SessionAdd, onAdded: @escaping (WorkoutExercise) -> Void) {
        self.init(workoutId: session.workoutId, sections: [], onAdded: onAdded)
        self.session = session
    }

    private var groups: [String] { SlotDrillDown.muscleGroups(muscles) }

    private var orderedSelection: [String] { SlotDrillDown.orderedGroups(selectedGroups, in: groups) }

    private var listedGroups: [String] { SlotDrillDown.searchGroups(groups, search: searchText) }

    private var listedMovements: [Movement] {
        SlotDrillDown.movements(
            SlotDrillDown.listedMovements(movements, muscles: muscles, groups: chipGroups, search: searchText),
            workingRegion: muscleRegion, familyCounts: SlotDrillDown.familyCounts(families))
    }

    private var listedFamilies: (withMovement: [ExerciseFamily], other: [ExerciseFamily]) {
        SlotDrillDown.familySections(families, search: searchText, movements: movements, region: muscleRegion)
    }

    var body: some View {
        // A ZStack, not a Group, so loading and the add sheet survive a level change.
        ZStack {
            if level == .exact {
                ExercisePickerView(dismissOnSelection: false, title: SlotDrillDownCopy.title,
                                   accessory: AnyView(levelPicker),
                                   onCancel: { dismiss() }) { exercise in
                    add(.exercise(exercise))
                }
            } else {
                NavigationStack(path: $path) {
                    VStack(spacing: 0) {
                        levelPicker
                        Divider()
                        levelList
                    }
                    .searchable(text: $searchText, prompt: searchPrompt)
                    .navigationTitle(SlotDrillDownCopy.title)
                    .bugReportToolbarItem()
                    .navigationBarTitleDisplayMode(.inline)
                    .navigationDestination(for: Step.self) { step in
                        switch step {
                        case .movement(let id, let name):
                            SlotDrillDownMovementStep(movementId: id, movementName: name) { add($0) }
                        case .family(let family, let movementName):
                            SlotDrillDownFamilyStep(family: family, movementName: movementName, catalog: catalog,
                                                    mine: mine) { add($0) }
                        }
                    }
                    .toolbar {
                        ToolbarItem(placement: .topBarLeading) { Button("Cancel") { dismiss() } }
                    }
                    .sheet(isPresented: $showMuscleMap) {
                        MuscleMapPickerSheet(selected: muscleRegion) { muscleRegion = $0 }
                    }
                }
            }
        }
        .task { await load() }
        .onChange(of: level) { _, newLevel in
            UserDefaults.standard.set(newLevel.rawValue, forKey: SlotDrillDown.lastLevelKey)
            searchText = ""
            path = []
        }
        .sheet(item: $adding) { item in
            switch item {
            case .slot(let target):
                MovementSlotEditorView(workoutId: workoutId, target: target, sections: sections,
                                       supersetId: supersetId, lockedSection: lockedSection,
                                       lockedSectionId: lockedSectionId, onWorkoutReplaced: replaced) { slot in
                    onAdded(slot)
                    dismiss()
                }
            case .exercise(let exercise):
                // An exact pick adds that exercise; re-picking keeps it exact.
                AddExerciseToWorkoutView(workoutId: workoutId, sections: sections, supersetId: supersetId,
                                         lockedSection: lockedSection, lockedSectionId: lockedSectionId,
                                         initialExercise: exercise,
                                         chooseEquipmentLaterByDefault: false,
                                         onWorkoutReplaced: replaced) { added in
                    onAdded(added)
                    dismiss()
                }
            }
        }
    }

    private var levelPicker: some View {
        HStack {
            Text(SlotDrillDownCopy.addBy)
            Spacer()
            Picker(SlotDrillDownCopy.addBy, selection: $level) {
                ForEach(SlotDrillDown.levels) { level in
                    Text(level.title).tag(level)
                }
            }
            .pickerStyle(.menu)
            .labelsHidden()
        }
        .padding(.horizontal)
        .padding(.vertical, 4)
    }

    private var searchPrompt: String {
        switch level {
        case .bodyArea: return SlotDrillDownCopy.searchBodyAreas
        case .movement: return SlotDrillDownCopy.searchMovements
        case .family, .exact: return SlotDrillDownCopy.searchExercises
        }
    }

    @ViewBuilder private var levelList: some View {
        switch level {
        case .bodyArea: bodyAreaList
        case .movement: movementList
        case .family, .exact: familyList
        }
    }

    private var bodyAreaList: some View {
        List {
            Section {
                if isLoading {
                    ProgressView()
                } else if listedGroups.isEmpty {
                    Text(SlotDrillDownCopy.noBodyAreas).foregroundStyle(.secondary)
                }
                ForEach(listedGroups, id: \.self) { group in
                    Button {
                        if selectedGroups.remove(group) == nil { selectedGroups.insert(group) }
                    } label: {
                        HStack {
                            Text(group).foregroundStyle(.primary)
                            Spacer()
                            if selectedGroups.contains(group) {
                                Image(systemName: "checkmark").foregroundStyle(Color.Theme.accent)
                            }
                        }
                    }
                }
                Button(SlotDrillDownCopy.addBodyArea(orderedSelection)) {
                    add(.slot(.bodyArea(orderedSelection)))
                }
                .disabled(selectedGroups.isEmpty)
            } header: {
                Text(SlotDrillDownCopy.bodyAreaHeader)
            } footer: {
                Text(SlotDrillDownCopy.bodyAreaFooter)
            }
        }
    }

    /// "By Muscle" opens the body map; a tapped muscle shows as a chip that clears it.
    private var muscleFilterSection: some View {
        Section {
            HStack {
                // The label spans the row, so a tap anywhere but the chip opens the map (#2428).
                Button { showMuscleMap = true } label: {
                    HStack {
                        Label(SlotDrillDownCopy.byMuscle, systemImage: AppIcon.muscle.systemImage)
                        Spacer(minLength: 0)
                    }
                    .contentShape(Rectangle())
                }
                .buttonStyle(.borderless)
                if let muscleRegion {
                    MuscleFilterChip(region: muscleRegion) { self.muscleRegion = nil }
                }
            }
        }
    }

    private var movementList: some View {
        List {
            muscleFilterSection
            Section {
                ScrollView(.horizontal, showsIndicators: false) {
                    HStack(spacing: 8) {
                        ForEach(groups, id: \.self) { group in
                            let isOn = chipGroups.contains(group)
                            Button(group) {
                                if chipGroups.remove(group) == nil { chipGroups.insert(group) }
                            }
                            .font(.subheadline)
                            .buttonStyle(.bordered)
                            .tint(isOn ? Color.Theme.accent : .secondary)
                            .accessibilityAddTraits(isOn ? .isSelected : [])
                        }
                    }
                }
                .listRowInsets(EdgeInsets(top: 4, leading: 16, bottom: 4, trailing: 16))
            }
            Section {
                if isLoading {
                    ProgressView()
                } else if listedMovements.isEmpty {
                    Text(chipGroups.isEmpty ? SlotDrillDownCopy.noMatchingMovements : SlotDrillDownCopy.noMovements)
                        .foregroundStyle(.secondary)
                }
                ForEach(listedMovements) { movement in
                    drillRow(accessibilityHint: SlotDrillDownCopy.showExercises,
                             onAdd: { add(.slot(.movement(id: movement.id, name: movement.name))) },
                             onOpen: { path.append(.movement(id: movement.id, name: movement.name)) }) {
                        HStack(spacing: 12) {
                            PoseFigureIcon(pose: movement.pose)
                            Text(movement.name)
                        }
                    }
                }
            } header: {
                Text(chipGroups.isEmpty && muscleRegion == nil ? SlotDrillDownCopy.allMovementsHeader
                     : SlotDrillDownCopy.movementsHeader)
            } footer: {
                Text(SlotDrillDownCopy.movementsFooter)
            }
        }
    }

    private var familyList: some View {
        let listed = listedFamilies
        return List {
            muscleFilterSection
            Section {
                if isLoading {
                    ProgressView()
                } else if listed.withMovement.isEmpty && listed.other.isEmpty {
                    Text(SlotDrillDownCopy.noFamilies).foregroundStyle(.secondary)
                }
                ForEach(listed.withMovement) { familyRow($0) }
            } header: {
                Text(SlotDrillDownCopy.exercisesHeader)
            } footer: {
                Text(SlotDrillDownCopy.familiesFooter)
            }
            if !listed.other.isEmpty {
                Section {
                    ForEach(listed.other) { familyRow($0) }
                } header: {
                    Text(SlotDrillDownCopy.otherHeader)
                } footer: {
                    Text(SlotDrillDownCopy.otherFooter)
                }
            }
        }
    }

    private func familyRow(_ family: ExerciseFamily) -> some View {
        let movementName = family.movementName ?? ""
        return drillRow(accessibilityHint: SlotDrillDownCopy.showEquipment,
                        onAdd: { add(SlotDrillDownView.adding(family, movementName: movementName,
                                                              catalog: catalog, mine: mine)) },
                        onOpen: { path.append(.family(family, movementName: movementName)) }) {
            HStack(spacing: 12) {
                PoseFigureIcon(pose: family.pose)
                VStack(alignment: .leading, spacing: 2) {
                    Text(family.name)
                    if let alias = family.matchedAlias(searchText) {
                        Text(ExerciseAliasCopy.alsoCalled(alias)).font(.caption).foregroundStyle(.secondary)
                    }
                    let subtitle = SlotDrillDown.familySubtitle(family)
                    if !subtitle.isEmpty {
                        Text(subtitle).font(.caption).foregroundStyle(.secondary)
                    }
                }
            }
        }
    }

    /// A row whose body adds at this level and whose chevron drills down:
    /// two separate hit targets.
    private func drillRow<Content: View>(accessibilityHint: String, onAdd: @escaping () -> Void,
                                       onOpen: @escaping () -> Void, @ViewBuilder label: () -> Content) -> some View {
        HStack {
            Button(action: onAdd) {
                label()
                    .foregroundStyle(.primary)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .contentShape(Rectangle())
            }
            .buttonStyle(.borderless)
            Button(action: onOpen) {
                Image(systemName: "chevron.right")
                    .font(.footnote.weight(.semibold))
                    .foregroundStyle(.tertiary)
                    .frame(minWidth: 44, minHeight: 44)
                    .contentShape(Rectangle())
            }
            .buttonStyle(.borderless)
            .accessibilityLabel(accessibilityHint)
        }
    }

    /// Opens the slot editor or details screen for `item`; in a session,
    /// adds it straight away.
    /// What adding `family` at the Exercise level opens: a family slot, or
    /// for a timed or distance family the exercise itself
    /// (`SlotDrillDown.exactExercise`).
    static func adding(_ family: ExerciseFamily, movementName: String, catalog: [Exercise], mine: [Exercise]) -> Adding {
        if let exercise = SlotDrillDown.exactExercise(for: family, catalog: catalog, mine: mine) {
            return .exercise(exercise)
        }
        return .slot(.family(id: family.id, name: family.name, movementId: family.movementId, movementName: movementName))
    }

    private func add(_ item: Adding) {
        guard let session else {
            adding = item
            return
        }
        switch item {
        case .slot(let target):
            onAdded(session.slot(target, catalog: catalog, mine: mine, movements: movements, muscles: muscles))
        case .exercise(let exercise):
            onAdded(session.exercise(exercise))
        }
        dismiss()
    }

    private func replaced(_ latest: String) {
        onWorkoutReplaced(latest)
        dismiss()
    }

    private func load() async {
        guard isLoading else { return }
        async let loadedMuscles = try? APIClient.shared.fetchMuscles()
        async let loadedMovements = try? APIClient.shared.fetchMovements()
        async let loadedFamilies = try? APIClient.shared.fetchExerciseFamilies()
        async let loadedCatalog = try? APIClient.shared.fetchExercises()
        async let loadedMine = try? APIClient.shared.fetchMyExercises()
        let (mu, mv, f, c, m) = await (loadedMuscles, loadedMovements, loadedFamilies, loadedCatalog, loadedMine)
        muscles = mu ?? []
        movements = mv ?? []
        families = f ?? []
        catalog = c ?? []
        mine = m ?? []
        isLoading = false
    }
}

/// The Movement step: add "Any <movement>", open one of its exercises, or
/// create a new exercise of the movement. The Exact level's picker has
/// always offered "+"; without it here, a workout that opens on the Movement
/// level (the sheet remembers the last level) had no way to create one.
private struct SlotDrillDownMovementStep: View {
    let movementId: String
    let movementName: String
    var onAdd: (SlotDrillDownView.Adding) -> Void

    @State private var families: [ExerciseFamily] = []
    @State private var isLoading = true
    @State private var showCreate = false
    /// The exercise saved by the create sheet, added once the sheet is down —
    /// adding dismisses this whole flow, which can't happen over a dismissing sheet.
    @State private var created: Exercise?

    var body: some View {
        List {
            Section {
                Button(SlotDrillDownCopy.addMovement(movementName)) {
                    onAdd(.slot(.movement(id: movementId, name: movementName)))
                }
            } footer: {
                Text("The trainee picks which exercise of this movement to do.")
            }
            Section(SlotDrillDownCopy.exercisesHeader) {
                if isLoading {
                    ProgressView()
                } else if families.isEmpty {
                    Text(SlotDrillDownCopy.noExercises).foregroundStyle(.secondary)
                }
                ForEach(families) { family in
                    NavigationLink(value: SlotDrillDownView.Step.family(family, movementName: movementName)) {
                        HStack(spacing: 12) {
                            PoseFigureIcon(pose: family.pose)
                            VStack(alignment: .leading, spacing: 2) {
                                Text(family.name)
                                Text(family.versions.map { MovementSlotEquipment.label($0.equipmentType.isEmpty ? "no_equipment" : $0.equipmentType) }
                                    .joined(separator: " · "))
                                    .font(.caption).foregroundStyle(.secondary)
                            }
                        }
                    }
                }
                if !isLoading {
                    Button { showCreate = true } label: {
                        Label(SlotDrillDownCopy.createExercise, systemImage: "plus")
                    }
                    .accessibilityIdentifier("createExerciseInMovement")
                }
            }
        }
        .navigationTitle(movementName)
        .bugReportToolbarItem()
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            ToolbarItem(placement: .topBarTrailing) {
                Button { showCreate = true } label: {
                    Image(systemName: "plus")
                }
                .accessibilityLabel(SlotDrillDownCopy.createExercise)
            }
        }
        .sheet(isPresented: $showCreate, onDismiss: {
            // The new exercise is added as an exact pick, as if chosen from
            // its equipment list; cancelling the sheet adds nothing. Clear it
            // first: in the editing path this step stays alive, and a stale
            // value would be re-added by a later cancelled create.
            if let created {
                self.created = nil
                onAdd(.exercise(created))
                // When the step outlives the add, list the new exercise too.
                Task { await loadFamilies() }
            }
        }) {
            AddMyExerciseView(movement: .init(id: movementId, name: movementName)) { created = $0 }
        }
        .task { await loadFamilies() }
    }

    private func loadFamilies() async {
        families = (try? await APIClient.shared.fetchExerciseFamilies(movementId: movementId)) ?? []
        isLoading = false
    }
}

/// The Exercise step: add "<Exercise> — any equipment", or pick equipment to
/// add that exact exercise (the Equipment step).
private struct SlotDrillDownFamilyStep: View {
    let family: ExerciseFamily
    let movementName: String
    let catalog: [Exercise]
    let mine: [Exercise]
    var onAdd: (SlotDrillDownView.Adding) -> Void

    var body: some View {
        List {
            PoseFigureSection(pose: family.pose, name: family.name)

            // A timed or distance exercise has no "any equipment" slot.
            if SlotDrillDown.exactExercise(for: family, catalog: catalog, mine: mine) == nil {
                Section {
                    Button(SlotDrillDownCopy.addFamily(family.name)) {
                        onAdd(.slot(.family(id: family.id, name: family.name, movementId: family.movementId,
                                            movementName: movementName)))
                    }
                } footer: {
                    Text(FamilySlotCopy.pickerFooter)
                }
            }
            Section {
                ForEach(family.versions) { version in
                    let exercise = SlotDrillDown.exercise(id: version.exerciseId, catalog: catalog, mine: mine)
                    Button {
                        if let exercise { onAdd(.exercise(exercise)) }
                    } label: {
                        HStack {
                            Text(version.equipmentType.isEmpty ? (exercise?.equipmentLabel ?? "No Equipment")
                                 : MovementSlotEquipment.label(version.equipmentType))
                                .foregroundStyle(.primary)
                            Spacer()
                            if version.isCustom {
                                Text("Yours").font(.caption).foregroundStyle(.secondary)
                            }
                        }
                    }
                    .disabled(exercise == nil)
                }
            } header: {
                Text(SlotDrillDownCopy.equipmentHeader)
            } footer: {
                Text(SlotDrillDownCopy.equipmentFooter)
            }
        }
        .navigationTitle(family.name)
        .bugReportToolbarItem()
        .navigationBarTitleDisplayMode(.inline)
    }
}
