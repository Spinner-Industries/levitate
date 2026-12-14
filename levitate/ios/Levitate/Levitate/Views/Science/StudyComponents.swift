import SwiftUI

/// The study design as a pill, tinted by how strong that design's evidence is.
struct StudyTypeBadge: View {
    let study: Study

    var body: some View {
        if let label = study.typeLabel, let level = study.evidence {
            PillBadge(text: label, color: level.color)
                // Shrinks rather than breaking "Meta-analysis" mid-word (#2148).
                .lineLimit(1)
                .minimumScaleFactor(0.7)
                .accessibilityLabel("\(label), \(level.label.lowercased()) evidence")
                .accessibilityHint(level.explanation)
        }
    }
}

extension EvidenceLevel {
    var color: Color {
        switch self {
        case .strongest: return Color.Theme.success
        case .strong: return Color.Theme.accent
        case .moderate: return Color.Theme.warning
        case .weakest: return .secondary
        }
    }
}

/// A study in a list: what it found first, then where it came from.
struct StudyRow: View {
    let study: Study
    var showsPopulation = true

    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    /// Accessibility sizes leave the source a word beside the badge, and the
    /// badge itself breaks mid-word, so the source wraps below the badge
    /// instead of truncating beside it (#2148).
    static func sourceStacksBelowBadge(at size: DynamicTypeSize) -> Bool {
        size.isAccessibilitySize
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            if Self.sourceStacksBelowBadge(at: dynamicTypeSize) {
                VStack(alignment: .leading, spacing: 4) {
                    StudyTypeBadge(study: study)
                    Text(study.source)
                        .font(.caption)
                        .foregroundStyle(.secondary)
                        .fixedSize(horizontal: false, vertical: true)
                }
            } else {
                HStack(spacing: 6) {
                    StudyTypeBadge(study: study)
                    Text(study.source)
                        .font(.caption)
                        .foregroundStyle(.secondary)
                        .lineLimit(1)
                }
            }
            Text(study.takeaway)
                .font(.subheadline.weight(.semibold))
                .foregroundStyle(.primary)
            Text(study.title)
                .font(.caption)
                .foregroundStyle(.secondary)
                .lineLimit(2)
            if showsPopulation, !study.population.isEmpty {
                Text("Studied: \(study.population)")
                    .font(.caption2)
                    .foregroundStyle(.secondary)
            }
        }
        .padding(.vertical, 2)
        .accessibilityElement(children: .combine)
    }
}

struct ScienceDisclaimer: View {
    var body: some View {
        Label(Study.disclaimer, systemImage: "info.circle")
            .font(.footnote)
            .foregroundStyle(.secondary)
    }
}

/// What the study-type badges mean, so a beginner can weigh a finding.
struct EvidenceGuide: View {
    var body: some View {
        DisclosureGroup("How strong is each kind of study?") {
            VStack(alignment: .leading, spacing: 10) {
                ForEach(EvidenceLevel.allCases, id: \.self) { level in
                    VStack(alignment: .leading, spacing: 4) {
                        PillBadge(text: level.label, color: level.color)
                        Text(level.explanation)
                            .font(.footnote)
                            .foregroundStyle(.secondary)
                    }
                }
                Text("A single study is one piece of evidence. Look for findings that hold up across several.")
                    .font(.footnote)
                    .foregroundStyle(.secondary)
            }
            .padding(.top, 8)
        }
        .font(.subheadline)
    }
}
