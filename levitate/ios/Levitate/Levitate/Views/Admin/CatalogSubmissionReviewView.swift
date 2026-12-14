import SwiftUI
import AuthKit

// MARK: - Catalog item wrapper

enum CatalogSubmissionItem {
    case movement(Movement)
    case band(BandType)
    case machine(MachineType)

    var id: String {
        switch self {
        case .movement(let m): return m.id
        case .band(let b):     return b.id
        case .machine(let m):  return m.id
        }
    }

    var title: String {
        switch self {
        case .movement(let m): return m.name
        case .band(let b):     return "\(b.company) – \(b.color)"
        case .machine(let m):  return m.name
        }
    }
}

// MARK: - Review view

struct CatalogSubmissionReviewView: View {
    let item: CatalogSubmissionItem
    var onResolved: (() -> Void)?

    @Environment(\.dismiss) private var dismiss

    @State private var isSubmitting = false
    @State private var errorMessage: String?
    @State private var showRejectSheet = false
    @State private var rejectNote = ""

    var body: some View {
        List {
            detailSection

            if let errorMessage {
                Section {
                    Text(errorMessage)
                        .foregroundStyle(Color.Theme.danger)
                }
            }

            Section {
                Button {
                    Task { await approve() }
                } label: {
                    HStack {
                        Spacer()
                        if isSubmitting {
                            ProgressView()
                        } else {
                            Label("Approve", systemImage: "checkmark.circle.fill")
                                .foregroundStyle(Color.Theme.success)
                                .font(.body.bold())
                        }
                        Spacer()
                    }
                }
                .disabled(isSubmitting)

                Button(role: .destructive) {
                    rejectNote = ""
                    showRejectSheet = true
                } label: {
                    HStack {
                        Spacer()
                        Label("Reject", systemImage: "xmark.circle.fill")
                            .font(.body.bold())
                        Spacer()
                    }
                }
                .disabled(isSubmitting)
            }
        }
        .listStyle(.insetGrouped)
        .navigationTitle("Review Submission")
        .bugReportToolbarItem()
        .navigationBarTitleDisplayMode(.inline)
        .sheet(isPresented: $showRejectSheet) {
            rejectSheet
        }
    }

    // MARK: - Detail section

    @ViewBuilder
    private var detailSection: some View {
        switch item {
        case .movement(let m):
            movementDetail(m)
        case .band(let b):
            bandDetail(b)
        case .machine(let m):
            machineDetail(m)
        }
    }

    @ViewBuilder
    private func movementDetail(_ m: Movement) -> some View {
        Section("Movement") {
            LabeledContent("Name", value: m.name)
            LabeledContent("Category", value: m.category.capitalized)
            LabeledContent("Icon") {
                MovementIconView(icon: m.icon, size: 24)
            }
        }

        if !m.muscleLinks.isEmpty {
            Section("Muscles") {
                ForEach(m.muscleLinks, id: \.name) { link in
                    HStack {
                        Text(link.name)
                        Spacer()
                        Text(link.isPrimary ? "Primary" : "Secondary")
                            .font(.caption)
                            .foregroundStyle(.secondary)
                    }
                }
            }
        }

        if let notes = m.notes, !notes.isEmpty {
            Section("Notes") {
                Text(notes)
                    .font(.body)
            }
        }

        Section("Status") {
            LabeledContent("Catalog Status", value: m.catalogStatus.capitalized)
        }
    }

    @ViewBuilder
    private func bandDetail(_ b: BandType) -> some View {
        Section("Band Type") {
            LabeledContent("Company", value: b.company)
            LabeledContent("Color", value: b.color)
            LabeledContent("Resistance", value: b.resistanceLevel.capitalized)
            if let hex = b.swatchHex {
                LabeledContent("Swatch") {
                    HStack(spacing: 8) {
                        Circle()
                            .fill(Color(hex: hex))
                            .frame(width: 20, height: 20)
                            .overlay(Circle().stroke(Color.secondary.opacity(0.3), lineWidth: 1))
                        Text("#\(hex.uppercased())")
                            .font(.caption)
                            .foregroundStyle(.secondary)
                    }
                }
            }
        }

        Section("Status") {
            LabeledContent("Catalog Status", value: b.catalogStatus.capitalized)
        }
    }

    @ViewBuilder
    private func machineDetail(_ m: MachineType) -> some View {
        Section("Machine Type") {
            LabeledContent("Name", value: m.name)
            if let brand = m.brand {
                LabeledContent("Brand", value: brand)
            }
            if let kg = m.baseWeightKg {
                LabeledContent("Base Weight", value: "\(kg) kg")
            }
            if let url = m.imageURL {
                LabeledContent("Image URL", value: url)
            }
        }

        if let notes = m.notes, !notes.isEmpty {
            Section("Notes") {
                Text(notes)
                    .font(.body)
            }
        }

        Section("Status") {
            LabeledContent("Catalog Status", value: m.catalogStatus.capitalized)
        }
    }

    // MARK: - Reject sheet

    private var rejectSheet: some View {
        NavigationStack {
            Form {
                Section {
                    Text("Provide a reason so the submitter knows what to fix.")
                        .font(.subheadline)
                        .foregroundStyle(.secondary)
                }
                Section("Rejection Note") {
                    TextEditor(text: $rejectNote)
                        .frame(minHeight: 100)
                }
            }
            .navigationTitle("Reject Submission")
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarLeading) {
                    Button("Cancel") { showRejectSheet = false }
                }
                ToolbarItem(placement: .topBarTrailing) {
                    Button("Reject") {
                        showRejectSheet = false
                        Task { await reject() }
                    }
                    .foregroundStyle(Color.Theme.danger)
                    .disabled(rejectNote.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
                }
            }
        }
    }

    // MARK: - Actions

    private func approve() async {
        isSubmitting = true
        errorMessage = nil
        defer { isSubmitting = false }
        do {
            switch item {
            case .movement(let m):
                try await APIClient.shared.approveMovement(id: m.id)
            case .band(let b):
                try await APIClient.shared.approveBandType(id: b.id)
            case .machine(let m):
                try await APIClient.shared.approveMachineType(id: m.id)
            }
            await MainActor.run {
                onResolved?()
                dismiss()
            }
        } catch {
            await MainActor.run {
                errorMessage = "Failed to approve. Please try again."
            }
        }
    }

    private func reject() async {
        isSubmitting = true
        errorMessage = nil
        defer { isSubmitting = false }
        let note = rejectNote.trimmingCharacters(in: .whitespacesAndNewlines)
        do {
            switch item {
            case .movement(let m):
                try await APIClient.shared.rejectMovement(id: m.id, note: note)
            case .band(let b):
                try await APIClient.shared.rejectBandType(id: b.id, note: note)
            case .machine(let m):
                try await APIClient.shared.rejectMachineType(id: m.id, note: note)
            }
            await MainActor.run {
                onResolved?()
                dismiss()
            }
        } catch {
            await MainActor.run {
                errorMessage = "Failed to reject. Please try again."
            }
        }
    }
}

// MARK: - Color hex initializer

private extension Color {
    init(hex: String) {
        let cleaned = hex.trimmingCharacters(in: .alphanumerics.inverted)
        var int: UInt64 = 0
        Scanner(string: cleaned).scanHexInt64(&int)
        let r = Double((int >> 16) & 0xFF) / 255
        let g = Double((int >> 8)  & 0xFF) / 255
        let b = Double(int         & 0xFF) / 255
        self.init(red: r, green: g, blue: b)
    }
}
