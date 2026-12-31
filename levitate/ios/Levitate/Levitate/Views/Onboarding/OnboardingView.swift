import SwiftUI

/// The first-run flow after Terms: three welcome cards, then units,
/// experience, focus and a starter program. Every step has Skip, which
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
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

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
                        Button("Back") { back() }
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
            welcomeCards
        case .units:
            Form {
                header("Units", systemImage: AppIcon.bodyweight.systemImage,
                       detail: "You can change these later in Profile → Settings.")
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

    /// The welcome step's cards, paged by a swipe or by Next and Back. The
    /// page dots sit outside the cards' scrolling, above the primary button.
    private var welcomeCards: some View {
        VStack(spacing: Theme.Spacing.medium) {
            TabView(selection: $model.welcomeCard) {
                ForEach(OnboardingModel.WelcomeCard.allCases, id: \.self) { card in
                    welcomeCard(card)
                        .tag(card)
                }
            }
            .tabViewStyle(.page(indexDisplayMode: .never))
            welcomePageDots
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("onboardingWelcomeCards")
    }

    private func welcomeCard(_ card: OnboardingModel.WelcomeCard) -> some View {
        ScrollView {
            VStack(spacing: Theme.Spacing.xLarge) {
                WelcomeCardPicture(card: card)
                    .accessibilitySortPriority(1)
                VStack(spacing: Theme.Spacing.small) {
                    Text(card.title)
                        .font(.title.bold())
                        .multilineTextAlignment(.center)
                        .accessibilityAddTraits(.isHeader)
                        .accessibilitySortPriority(3)
                    Text(card.sentence)
                        .multilineTextAlignment(.center)
                        .foregroundStyle(.secondary)
                        .accessibilitySortPriority(2)
                }
                .fixedSize(horizontal: false, vertical: true)
            }
            .padding(Theme.Spacing.xLarge)
            .accessibilityElement(children: .contain)
            .accessibilityIdentifier(card.identifier)
        }
    }

    /// Drawn rather than the page style's own indicator, which is white and
    /// lost on a light background. VoiceOver reads the page and changes it
    /// with the adjustable swipe.
    private var welcomePageDots: some View {
        let cards = OnboardingModel.WelcomeCard.allCases
        return HStack(spacing: Theme.Spacing.small) {
            ForEach(cards, id: \.self) { card in
                Circle()
                    .fill(card == model.welcomeCard ? Color.Theme.accent : Color.secondary.opacity(0.4))
                    .frame(width: 8, height: 8)
            }
        }
        .accessibilityElement()
        .accessibilityLabel("Welcome cards")
        .accessibilityValue("Page \(model.welcomeCard.rawValue + 1) of \(cards.count)")
        .accessibilityAdjustableAction { direction in
            switch direction {
            case .increment:
                if let next = OnboardingModel.WelcomeCard(rawValue: model.welcomeCard.rawValue + 1) {
                    changeCard { model.welcomeCard = next }
                }
            case .decrement:
                if let previous = OnboardingModel.WelcomeCard(rawValue: model.welcomeCard.rawValue - 1) {
                    changeCard { model.welcomeCard = previous }
                }
            @unknown default:
                break
            }
        }
        .accessibilityIdentifier("welcomeCardsPageDots")
    }

    /// Slides to the new card, or changes it in place with Reduce Motion on.
    private func changeCard(_ change: () -> Void) {
        if reduceMotion {
            var transaction = Transaction()
            transaction.disablesAnimations = true
            withTransaction(transaction, change)
        } else {
            withAnimation { change() }
        }
    }

    private var isOnLastWelcomeCard: Bool {
        model.welcomeCard == OnboardingModel.WelcomeCard.allCases.last
    }

    private func advance() {
        if model.step == .welcome && !isOnLastWelcomeCard {
            changeCard { model.advance() }
        } else {
            model.advance()
        }
    }

    private func back() {
        if model.step == .welcome {
            changeCard { model.back() }
        } else {
            model.back()
        }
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
                advance()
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
        case .welcome: return isOnLastWelcomeCard ? "Get Started" : "Next"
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
