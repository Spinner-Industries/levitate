import SwiftUI
import AuthKit

struct MarketplaceProgressionDetailView: View {
    let progression: Progression

    @State private var showStartProgression = false

    var body: some View {
        List {
            headerSection
            weeksSection
        }
        .listStyle(.insetGrouped)
        .navigationTitle(progression.name)
        .bugReportToolbarItem()
        .navigationBarTitleDisplayMode(.inline)
        .safeAreaInset(edge: .bottom) {
            Button {
                showStartProgression = true
            } label: {
                Label("Start Program", systemImage: "play.fill")
                    .frame(maxWidth: .infinity)
            }
            .buttonStyle(.borderedProminent)
            .padding()
            .background(.bar)
        }
        .sheet(isPresented: $showStartProgression) {
            StartProgressionSheet(progression: progression) { _ in }
        }
    }

    // MARK: - Sections

    private var headerSection: some View {
        Section("Details") {
            HStack(spacing: 8) {
                Text(progression.categoryLabel)
                    .font(.caption)
                    .padding(.horizontal, 8)
                    .padding(.vertical, 2)
                    .background(Color.Theme.accent.opacity(0.1))
                    .foregroundStyle(Color.Theme.accent)
                    .clipShape(Capsule())
                Text(progression.difficulty)
                    .font(.caption)
                    .foregroundStyle(.secondary)
                Spacer()
                MarketplaceFreeBadge()
            }
            LabeledContent("Duration", value: "\(progression.totalWeeks) weeks · \(progression.workoutsPerWeek) workouts/week")
            if let goal = progression.goal, !goal.isEmpty {
                VStack(alignment: .leading, spacing: 4) {
                    Text("Goal").font(.caption).foregroundStyle(.secondary)
                    Text(goal)
                }
            }
            if let desc = progression.description, !desc.isEmpty {
                VStack(alignment: .leading, spacing: 4) {
                    Text("Description").font(.caption).foregroundStyle(.secondary)
                    Text(desc).foregroundStyle(.secondary)
                }
            }
        }
    }

    @ViewBuilder
    private var weeksSection: some View {
        let total = max(1, progression.totalWeeks)
        ForEach(1...total, id: \.self) { weekNumber in
            let entries = progression.entriesForWeek(weekNumber)
            Section {
                if entries.isEmpty {
                    Text("No workouts assigned")
                        .font(.subheadline)
                        .foregroundStyle(.secondary)
                } else {
                    ForEach(entries) { entry in
                        HStack {
                            Image(systemName: AppIcon.workout.systemImage).foregroundStyle(.secondary)
                            Text(entry.name)
                            Spacer()
                        }
                    }
                }
            } header: {
                Text("Week \(weekNumber)")
            }
        }
    }
}
