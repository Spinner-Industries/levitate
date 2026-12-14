import SwiftUI

/// The first-run flow after Terms (ADR 057, #2365): a welcome, then units,
/// experience, focus and a starter program (#2366). Every step has Skip, which
/// ends the flow just as finishing does, so it never shows again.
struct OnboardingView: View {
    let starter: StarterProgramService
    let onFinish: (OnboardingAnswers) async -> Void

    @StateObject private var model: OnboardingModel
    @StateObject private var starterModel = StarterProgramModel()
    @State private var isFinishing = false
    @State private var startingProgression: Progression?
    @State private var didEnroll = false
    @State private var starterError: String?
    @AppStorage("weightUnit") private var weightUnit = "lb"
    @AppStorage(MuscleMapView.Gender.storageKey) private var muscleMapBody: MuscleMapView.Gender = .male

    init(profile: UserProfile, starter: StarterProgramService = .live,
         onFinish: @escaping (OnboardingAnswers) async -> Void) {
        self.starter = starter
        self.onFinish = onFinish
        _model = StateObject(wrappedValue: OnboardingModel(profile: profile))
    }

    var body: some View {
        NavigationStack {
            VStack(spacing: 0) {
                content
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
                primaryButton
                    .padding(Theme.Spacing.xLarge)
            }
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                if !model.isFirstStep {
                    ToolbarItem(placement: .topBarLeading) {
                        Button("Back") { model.back() }
                            .disabled(isFinishing)
                    }
                }
                ToolbarItem(placement: .topBarTrailing) {
                    Button("Skip") { finish(finished: false) }
                        .disabled(isFinishing)
                }
            }
        }
        .interactiveDismissDisabled()
        .sheet(item: $startingProgression, onDismiss: {
            if didEnroll { finish(finished: true) }
        }) { progression in
            StartProgressionSheet(
                progression: progression,
                enroll: starter.enroll,
                scheduleFirstWeek: { enrollment, start in
                    try await starter.scheduleWeek(
                        enrollment.id, 1,
                        StarterPrograms.weekOneAssignments(for: progression, startingOn: start)
                    )
                },
                onEnrolled: { _ in didEnroll = true }
            )
        }
    }

    @ViewBuilder
    private var content: some View {
        switch model.step {
        case .welcome:
            welcome
        case .units:
            Form {
                header("Units", systemImage: AppIcon.bodyweight.systemImage,
                       detail: "You can change these later in Profile.")
                Section("Weight") {
                    Picker("Weight Units", selection: $weightUnit) {
                        Text("lb").tag("lb")
                        Text("kg").tag("kg")
                    }
                    .pickerStyle(.segmented)
                }
                Section("Body Shown on Muscle Maps") {
                    Picker("Body Shown on Muscle Maps", selection: $muscleMapBody) {
                        ForEach(MuscleMapView.Gender.allCases, id: \.self) { body in
                            Text(body.title).tag(body)
                        }
                    }
                    .pickerStyle(.segmented)
                }
            }
        case .experience:
            Form {
                header("Experience", systemImage: "calendar",
                       detail: "Adaptive workouts change your loads more cautiously in your first year of training.")
                Section {
                    choiceRow("I know when I started", isSelected: model.knowsTrainingStart) {
                        model.knowsTrainingStart = true
                    }
                    choiceRow("I'm new to lifting", isSelected: !model.knowsTrainingStart) {
                        model.knowsTrainingStart = false
                    }
                    if model.knowsTrainingStart {
                        DatePicker("Started resistance training", selection: $model.trainingStart,
                                   in: ...Date(), displayedComponents: .date)
                    }
                }
            }
        case .focus:
            Form {
                header("Focus", systemImage: AppIcon.goals.systemImage,
                       detail: "What do you most want from training?")
                Section {
                    ForEach(TrainingFocus.allCases, id: \.self) { focus in
                        choiceRow(focus.title, detail: focus.detail, isSelected: model.focus == focus) {
                            model.focus = focus
                        }
                    }
                }
            }
        case .starter:
            starterList
                .task(id: model.focus) { await loadStarter() }
        }
    }

    private var starterList: some View {
        List {
            header("Starter Program", systemImage: AppIcon.progression.systemImage,
                   detail: "Pick a program and its first week goes on your calendar, or build your own.")
            if let starterError {
                Text(starterError)
                    .foregroundStyle(Color.Theme.danger)
            }
            switch starterModel.state {
            case .loading:
                ProgressView()
                    .frame(maxWidth: .infinity)
            case .empty:
                Text("The Library has no programs yet. Build your own from Home.")
                    .foregroundStyle(.secondary)
            case .failed(let error):
                Section {
                    Text(LoadFailure.message(for: error))
                        .foregroundStyle(.secondary)
                    Button("Retry") { Task { await loadStarter() } }
                }
            case .loaded(.progressions(let progressions)):
                Section(model.focus == nil ? "Programs" : "Programs for \(model.focus?.title ?? "")") {
                    ForEach(progressions) { progression in
                        Button { startingProgression = progression } label: {
                            ProgressionMarketRow(progression: progression)
                                .foregroundStyle(.primary)
                        }
                        .disabled(isFinishing)
                        .cardListRow()
                    }
                }
            case .loaded(.workouts(let workouts)):
                Section("Workouts to start with") {
                    ForEach(workouts) { workout in
                        Button { add(workout) } label: {
                            WorkoutMarketRow(workout: workout)
                                .foregroundStyle(.primary)
                        }
                        .disabled(isFinishing)
                        .cardListRow()
                    }
                }
            }
        }
    }

    private func loadStarter() async {
        await starterModel.load(
            focus: model.focus,
            fetchProgressions: starter.fetchProgressions,
            fetchWorkouts: starter.fetchWorkouts
        )
    }

    /// Adds a fallback workout to this week, then ends onboarding.
    private func add(_ workout: Workout) {
        isFinishing = true
        starterError = nil
        Task {
            do {
                try await starter.addWorkout(workout)
                await onFinish(model.answers(finished: true))
            } catch {
                starterError = "Could not add \(workout.name). Please try again."
            }
            isFinishing = false
        }
    }

    private var welcome: some View {
        VStack(spacing: Theme.Spacing.xLarge) {
            Spacer()
            Image(systemName: AppIcon.train.systemImage)
                .font(.system(size: 52))
                .foregroundStyle(Color.Theme.accent)
            Text("Welcome to Levitate")
                .font(.largeTitle.bold())
                .multilineTextAlignment(.center)
            Text("A few quick questions so your workouts fit you, then a program to start with.")
                .multilineTextAlignment(.center)
                .foregroundStyle(.secondary)
            Spacer()
        }
        .padding(32)
    }

    private func header(_ title: String, systemImage: String, detail: String) -> some View {
        Section {
            VStack(spacing: Theme.Spacing.small) {
                Image(systemName: systemImage)
                    .font(.largeTitle)
                    .foregroundStyle(Color.Theme.accent)
                Text(title)
                    .font(.title2.bold())
                    .accessibilityAddTraits(.isHeader)
                Text(detail)
                    .font(.subheadline)
                    .foregroundStyle(.secondary)
                    .multilineTextAlignment(.center)
            }
            .frame(maxWidth: .infinity)
            .listRowBackground(Color.clear)
        }
    }

    /// One selectable row, its own button so UI tests and VoiceOver reach it by title.
    private func choiceRow(_ title: String, detail: String? = nil, isSelected: Bool,
                           action: @escaping () -> Void) -> some View {
        Button(action: action) {
            HStack {
                VStack(alignment: .leading, spacing: Theme.Spacing.xSmall) {
                    Text(title)
                        .foregroundStyle(.primary)
                    if let detail {
                        Text(detail)
                            .font(.footnote)
                            .foregroundStyle(.secondary)
                    }
                }
                Spacer()
                if isSelected {
                    Image(systemName: "checkmark")
                        .foregroundStyle(Color.Theme.accent)
                }
            }
        }
        .accessibilityLabel(title)
        .accessibilityHint(detail ?? "")
        .accessibilityAddTraits(isSelected ? .isSelected : [])
    }

    private var primaryButton: some View {
        Button {
            if model.isLastStep {
                finish(finished: true)
            } else {
                model.advance()
            }
        } label: {
            Text(primaryTitle)
                .frame(maxWidth: .infinity)
        }
        .buttonStyle(.borderedProminent)
        .controlSize(.large)
        .disabled(isFinishing)
    }

    private var primaryTitle: String {
        switch model.step {
        case .welcome: return "Get Started"
        case .starter: return "I'll Build My Own"
        default: return "Continue"
        }
    }

    private func finish(finished: Bool) {
        isFinishing = true
        let answers = model.answers(finished: finished)
        Task {
            await onFinish(answers)
            isFinishing = false
        }
    }
}
