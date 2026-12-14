import SwiftUI
import AuthKit

struct WorkoutLogDetailView: View {
    let logID: String
    let title: String
    let reportContext: ContentReportContext?
    private let fetch: () async throws -> WorkoutLogDetail

    init(
        logID: String,
        title: String,
        reportContext: ContentReportContext? = nil,
        fetch: (() async throws -> WorkoutLogDetail)? = nil
    ) {
        self.logID = logID
        self.title = title
        self.reportContext = reportContext
        if let fetch {
            self.fetch = fetch
        } else {
            self.fetch = { try await APIClient.shared.fetchWorkoutLogDetail(id: logID) }
        }
    }

    @Environment(\.dismiss) private var dismiss
    @State private var detail = LoadState<WorkoutLogDetail>()

    private static let dateFormatter: DateFormatter = {
        let f = DateFormatter()
        f.dateStyle = .long
        f.timeStyle = .short
        return f
    }()

    var body: some View {
        NavigationStack {
            LoadStateView(detail, failedTitle: "Couldn't Load Workout", retry: load) { detail in
                detailContent(detail)
            } empty: {
                EmptyView()
            }
            .navigationTitle(title.isEmpty ? "Workout" : title)
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarTrailing) {
                    HStack {
                        if let reportContext {
                            ContentReportAction(context: reportContext)
                        }
                        Button("Done") { dismiss() }
                    }
                }
            }
        }
        .task { await load() }
    }

    @ViewBuilder
    private func detailContent(_ detail: WorkoutLogDetail) -> some View {
        List {
            Section("Summary") {
                if let date = detail.parsedDate {
                    LabeledContent("Date", value: Self.dateFormatter.string(from: date))
                }
                LabeledContent("Duration", value: formatDuration(detail.durationSeconds))
                LabeledContent("Mode", value: detail.sessionMode == "youLead" ? "You Lead" : "App Leads")
                if let gym = detail.gymName, !gym.isEmpty {
                    LabeledContent("Gym", value: gym)
                }
                LabeledContent("Total Sets", value: "\(detail.sets.count)")
                if let rating = detail.sessionRPE {
                    LabeledContent("Effort", value: SessionEffort.ratingLabel(rating))
                }
                if let load = detail.sessionLoad {
                    LabeledContent("Session Load", value: SessionEffort.loadLabel(load))
                }
                ForEach(ReadinessCheckIn.Question.allCases, id: \.self) { question in
                    if let rating = detail.readiness[question] {
                        LabeledContent(question.title, value: ReadinessCheckIn.ratingLabel(rating))
                    }
                }
                if let notes = detail.notes, !notes.isEmpty {
                    VStack(alignment: .leading, spacing: 4) {
                        Text("Notes").foregroundStyle(.secondary).font(.caption)
                        Text(notes)
                    }
                }
            }

            ForEach(detail.setsByMovement, id: \.0) { movementName, sets in
                Section(movementName) {
                    ForEach(Array(sets.enumerated()), id: \.offset) { index, set in
                        setRow(index: index, set: set)
                    }
                }
            }
        }
        .listStyle(.insetGrouped)
    }

    private func setRow(index: Int, set: SetLog) -> some View {
        HStack {
            Text("Set \(index + 1)")
                .font(.subheadline.bold())
                .frame(width: 52, alignment: .leading)
                .foregroundStyle(.secondary)

            if let brand = set.bandBrand, let color = set.bandColor,
               !brand.isEmpty, !color.isEmpty {
                HStack(spacing: 6) {
                    Circle()
                        .fill(bandSwatchColor(brand: brand, color: color))
                        .frame(width: 12, height: 12)
                    Text("\(brand) \(color)")
                        .font(.subheadline)
                    if let r = set.reps {
                        Text("· \(r) reps")
                            .font(.subheadline)
                            .foregroundStyle(.secondary)
                    }
                }
            } else if set.hasRecordedRightSide {
                Text(Self.unilateralDescription(set))
                    .font(.subheadline)
            } else if let d = set.durationSeconds {
                Text("\(d)s").font(.subheadline)
            } else if let dist = set.distance {
                Text("\(dist) \(set.distanceUnit ?? "m")").font(.subheadline)
            } else {
                Text(SetSummary.describe(reps: set.reps, weight: set.weight, unit: set.weightUnit))
                    .font(.subheadline)
            }

            if let side = set.sideTag {
                Text(side)
                    .font(.subheadline)
                    .foregroundStyle(.secondary)
            }

            Spacer()

            if let rir = RepsInReserve.summary(left: set.rir, right: set.rirRight) {
                Text(rir)
                    .font(.caption.bold())
                    .foregroundStyle(.secondary)
            }
        }
        .padding(.vertical, 1)
    }

    static func unilateralDescription(_ set: SetLog) -> String {
        guard set.hasRecordedRightSide else {
            return SetSummary.describe(reps: set.reps, weight: set.weight, unit: set.weightUnit)
        }
        if set.durationSeconds != nil, let dr = set.durationRight {
            let ls = set.durationSeconds.map { "\($0)s" } ?? "—"
            return "L \(ls) · R \(dr)s"
        }
        if set.distance != nil, let distR = set.distanceRight {
            let unit = set.distanceUnit ?? "m"
            let ls = set.distance.map { "\(formatWeight($0)) \(unit)" } ?? "—"
            return "L \(ls) · R \(formatWeight(distR)) \(unit)"
        }
        let lLabel = sideSummary(weight: set.weight, reps: set.reps, unit: set.weightUnit)
        // A one-side set stores 0 for every right value; SetSummary.side reads a
        // 0 weight as none, so that side shows "R 0 reps", never "R 0 @ 0 lb".
        let rLabel = sideSummary(weight: set.weightRight, reps: set.repsRight, unit: set.weightUnit)
        return "L \(lLabel) · R \(rLabel)"
    }

    private static func sideSummary(weight: Double?, reps: Int?, unit: String) -> String {
        SetSummary.side(reps: reps, weight: weight, unit: unit)
    }

    private static func formatWeight(_ w: Double) -> String {
        SetSummary.formatWeight(w)
    }

    private func formatDuration(_ seconds: Int) -> String {
        let h = seconds / 3600
        let m = (seconds % 3600) / 60
        let s = seconds % 60
        if h > 0 { return String(format: "%dh %02dm", h, m) }
        if m > 0 { return String(format: "%dm %02ds", m, s) }
        return "\(s)s"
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
