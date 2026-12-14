import SwiftUI
import AuthKit

struct MarketplaceWorkoutDetailView: View {
    let workout: Workout
    private let fetch: () async throws -> WorkoutDetail

    init(workout: Workout, fetch: (() async throws -> WorkoutDetail)? = nil) {
        self.workout = workout
        if let fetch {
            self.fetch = fetch
        } else {
            self.fetch = { try await APIClient.shared.fetchMarketplaceWorkoutDetail(id: workout.id) }
        }
    }

    @State private var detail = LoadState<WorkoutDetail>()
    @State private var isCloning = false
    @State private var isAdding = false
    @State private var cloneSuccess = false
    @State private var addSuccess = false
    @State private var actionError: String?

    private func exercisesBySection(_ detail: WorkoutDetail) -> [(WorkoutSection, [WorkoutExercise])] {
        let sections = WorkoutSection.ordered(detail.sections)
        let exercises = detail.exercises
        return sections.compactMap { section in
            let items = exercises.filter { $0.sectionId == section.id }
            return items.isEmpty ? nil : (section, items)
        }
    }

    var body: some View {
        LoadStateView(detail, failedTitle: "Couldn't Load Workout", retry: load) { detail in
            exerciseList(detail)
        } empty: {
            EmptyView()
        }
        .navigationTitle(workout.name)
        .bugReportToolbarItem()
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            ToolbarItem(placement: .topBarTrailing) {
                Menu {
                    Button {
                        addToLibrary()
                    } label: {
                        Label("Add to Train", systemImage: "plus.circle")
                    }
                    Button {
                        clone()
                    } label: {
                        Label("Clone to Train", systemImage: "doc.on.doc")
                    }
                } label: {
                    if isCloning || isAdding {
                        ProgressView()
                    } else {
                        Image(systemName: "ellipsis.circle")
                    }
                }
                .disabled(isCloning || isAdding)
            }
        }
        .alert("Added to Train", isPresented: $addSuccess) {
            Button("OK", role: .cancel) {}
        } message: {
            Text("\"\(workout.name)\" is now in your Professional Workouts.")
        }
        .alert("Cloned to Train", isPresented: $cloneSuccess) {
            Button("OK", role: .cancel) {}
        } message: {
            Text("A copy of \"\(workout.name)\" has been added to your routines.")
        }
        .alert("Could Not Complete Action", isPresented: Binding(
            get: { actionError != nil },
            set: { if !$0 { actionError = nil } }
        )) {
            Button("OK", role: .cancel) {}
        } message: {
            Text(actionError ?? "")
        }
        .task { await load() }
    }

    private func addToLibrary() {
        isAdding = true
        Task {
            do {
                _ = try await APIClient.shared.addToWorkoutLibrary(workoutId: workout.id)
                await MainActor.run { addSuccess = true }
            } catch APIError.conflict {
                await MainActor.run { actionError = "This workout is already in your routines." }
            } catch {
                await MainActor.run { actionError = "Failed to add workout. Please try again." }
            }
            await MainActor.run { isAdding = false }
        }
    }

    private func clone() {
        isCloning = true
        Task {
            do {
                _ = try await APIClient.shared.cloneWorkout(id: workout.id, fromMarketplace: true)
                await MainActor.run { cloneSuccess = true }
            } catch APIError.conflict(let msg) {
                await MainActor.run { actionError = msg }
            } catch {
                await MainActor.run { actionError = "Failed to clone. Please try again." }
            }
            await MainActor.run { isCloning = false }
        }
    }

    @ViewBuilder
    private func exerciseList(_ detail: WorkoutDetail) -> some View {
        List {
            Section {
                HStack {
                    Text("Price")
                    Spacer()
                    MarketplaceFreeBadge()
                }
                HStack {
                    Label(detail.defaultSessionMode == "appLeads" ? "App Leads" : "You Lead",
                          systemImage: "figure.run")
                    Spacer()
                    Text("\(detail.defaultRestDuration)s rest")
                        .foregroundStyle(.secondary)
                }
                .font(.subheadline)
                if let sportName = detail.sportName, !sportName.isEmpty {
                    Label(sportName, systemImage: "medal")
                        .font(.subheadline)
                }
                if let notes = detail.notes, !notes.isEmpty {
                    Text(notes)
                        .font(.subheadline)
                        .foregroundStyle(.secondary)
                }
            } header: {
                Text("Details")
            }

            ForEach(exercisesBySection(detail), id: \.0) { section, exercises in
                Section {
                    ForEach(exercises) { exercise in
                        exerciseRow(exercise)
                    }
                } header: {
                    HStack(spacing: 6) {
                        Text(section.name)
                        SectionSessionModeChip(mode: section.sessionMode)
                    }
                }
            }
        }
        .listStyle(.insetGrouped)
    }

    private func exerciseRow(_ exercise: WorkoutExercise) -> some View {
        VStack(alignment: .leading, spacing: 3) {
            HStack {
                Text(exercise.displayName)
                    .font(.body)
                Spacer()
                Text(exercise.exerciseTypeLabel)
                    .font(.caption)
                    .padding(.horizontal, 8)
                    .padding(.vertical, 3)
                    .background(Color.Theme.accent.opacity(0.12))
                    .foregroundStyle(Color.Theme.accent)
                    .clipShape(Capsule())
            }
            if !exercise.summaryLine.isEmpty {
                Text(exercise.summaryLine)
                    .font(.caption)
                    .foregroundStyle(.secondary)
            }
            if let notes = exercise.notes, !notes.isEmpty {
                Text(notes)
                    .font(.caption)
                    .foregroundStyle(.secondary)
                    .italic()
            }
        }
        .padding(.vertical, 2)
    }

    private func load() async {
        detail.begin()
        do {
            detail.finish(.success(try await fetch()), isEmpty: { _ in false })
        } catch {
            detail.finish(.failure(error), isEmpty: { _ in false })
        }
    }
}
