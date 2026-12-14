import SwiftUI
import AuthKit

struct UserReportReviewView: View {
    @State private var reports: [UserReport] = []
    @State private var blockedAccounts: [BlockedAccount] = []
    @State private var isLoading = false
    @State private var loadError: String?

    var body: some View {
        Group {
            if isLoading && reports.isEmpty {
                ProgressView()
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
            } else if let loadError {
                ContentUnavailableView {
                    Label("Couldn't Load Reports", systemImage: "exclamationmark.triangle")
                } description: {
                    Text(loadError)
                } actions: {
                    Button("Retry") { Task { await load() } }
                }
            } else if reports.isEmpty && repeatedlyBlocked.isEmpty {
                ContentUnavailableView(
                    "No Open Reports",
                    systemImage: "person.crop.circle.badge.checkmark",
                    description: Text("There are no open user reports to review.")
                )
            } else {
                List {
                    Section("Open Reports") {
                        if reports.isEmpty {
                            Text("No open reports")
                                .foregroundStyle(.secondary)
                        }
                        ForEach(reports) { report in
                            NavigationLink {
                                UserReportDetailView(
                                    report: report,
                                    blocks: blockedAccounts.first { $0.userId == report.reportedUserId }?.blocks ?? []
                                ) { resolvedID in
                                    reports.removeAll { $0.id == resolvedID }
                                }
                            } label: {
                                UserReportRow(report: report)
                            }
                        }
                    }
                    // A block is not a report: these are listed for the admin to
                    // look at, not acted on (#3403).
                    if !repeatedlyBlocked.isEmpty {
                        Section("Blocked by More Than One Person") {
                            ForEach(repeatedlyBlocked) { account in
                                BlockedAccountRow(account: account)
                            }
                        }
                    }
                }
            }
        }
        .navigationTitle("User Reports")
        .bugReportToolbarItem()
        .navigationBarTitleDisplayMode(.inline)
        .task { await load() }
        .refreshable { await load() }
    }

    private var repeatedlyBlocked: [BlockedAccount] {
        blockedAccounts.filter { $0.blockCount > 1 }
    }

    private func load() async {
        isLoading = true
        loadError = nil
        defer { isLoading = false }
        do {
            reports = try await APIClient.shared.fetchAdminUserReports()
        } catch {
            loadError = "Failed to load user reports."
        }
        // The blocks are context beside the reports; the queue still loads
        // without them.
        blockedAccounts = (try? await APIClient.shared.fetchAdminBlockedAccounts()) ?? []
    }
}

private struct UserReportRow: View {
    let report: UserReport

    var body: some View {
        VStack(alignment: .leading, spacing: 5) {
            Text("\(report.reporterUserId) → \(report.reportedUserId)")
                .font(.subheadline.monospaced())
                .lineLimit(1)
            Text(report.reason)
                .font(.body)
                .lineLimit(2)
            if let surface = report.surface {
                Text("Reported: \(reportSurfaceTitle(surface))")
                    .font(.caption)
                    .foregroundStyle(.secondary)
            }
            Text("Relationship: \(report.coachClientRelationshipId ?? "None")")
                .font(.caption.monospaced())
                .foregroundStyle(.secondary)
                .lineLimit(1)
            HStack(spacing: 8) {
                Text(formattedReportDate(report.createdAt))
                    .foregroundStyle(.secondary)
                if let waiting = reportWaitingText(report.createdAt) {
                    Text(waiting)
                        .foregroundStyle(reportIsOverdue(report.createdAt) ? Color.Theme.danger : .secondary)
                }
                if let count = report.reportedUserBlockCount, count > 0 {
                    Text(blockCountText(count))
                        .foregroundStyle(.secondary)
                }
            }
            .font(.caption)
        }
        .padding(.vertical, 2)
    }
}

private struct BlockedAccountRow: View {
    let account: BlockedAccount

    var body: some View {
        VStack(alignment: .leading, spacing: 5) {
            Text(account.userId)
                .font(.subheadline.monospaced())
                .lineLimit(1)
            Text(blockCountText(account.blockCount))
                .font(.body)
            if let latest = account.blocks.first {
                Text("Last blocked \(formattedReportDate(latest.createdAt))")
                    .font(.caption)
                    .foregroundStyle(.secondary)
            }
        }
        .padding(.vertical, 2)
    }
}

private struct UserReportDetailView: View {
    let report: UserReport
    /// The blocks against the reported account, newest first.
    let blocks: [BlockedAccount.Block]
    let onResolved: (String) -> Void

    @Environment(\.dismiss) private var dismiss
    @State private var isWorking = false
    @State private var errorMessage: String?
    @State private var showBlockConfirmation = false
    @State private var showRemoveConfirmation = false
    @State private var showSuspendConfirmation = false
    @State private var showRemovePhotoConfirmation = false
    @State private var showClearBioConfirmation = false

    private var isPostReport: Bool { report.contentType == "post" }
    private var reportedUUID: UUID? { UUID(uuidString: report.reportedUserId) }

    var body: some View {
        List {
            Section("People") {
                LabeledContent("Reporter", value: report.reporterUserId)
                LabeledContent("Reported User", value: report.reportedUserId)
            }

            Section("Report") {
                LabeledContent("Created", value: formattedReportDate(report.createdAt))
                if let waiting = reportWaitingText(report.createdAt) {
                    LabeledContent("Waiting", value: waiting)
                }
                if let surface = report.surface {
                    LabeledContent("Reported", value: reportSurfaceTitle(surface))
                }
                LabeledContent("Relationship", value: report.coachClientRelationshipId ?? "None")
                if let contentType = report.contentType, let contentId = report.contentId {
                    LabeledContent("Content Type", value: contentType)
                    LabeledContent("Content ID", value: contentId)
                }
                if let contentText = report.contentText {
                    VStack(alignment: .leading, spacing: 4) {
                        Text(isPostReport ? "Post Caption" : "Comment")
                            .font(.caption)
                            .foregroundStyle(.secondary)
                        Text(contentText)
                    }
                    .padding(.vertical, 2)
                }
                VStack(alignment: .leading, spacing: 4) {
                    Text("Reason")
                        .font(.caption)
                        .foregroundStyle(.secondary)
                    Text(report.reason)
                }
                .padding(.vertical, 2)
            }

            Section("Reported Profile") {
                HStack(spacing: 12) {
                    if let reportedUUID {
                        ProfileAvatarView(userID: reportedUUID, version: report.reportedAvatarUpdatedAt, size: 56)
                    }
                    Text(report.reportedAvatarUpdatedAt == nil ? "No profile photo" : "Profile photo")
                        .foregroundStyle(.secondary)
                }
                .accessibilityElement(children: .combine)
                VStack(alignment: .leading, spacing: 4) {
                    Text("Bio")
                        .font(.caption)
                        .foregroundStyle(.secondary)
                    Text(report.reportedBio.flatMap { $0.isEmpty ? nil : $0 } ?? "No bio")
                        .accessibilityIdentifier("reportedBio")
                }
                .padding(.vertical, 2)
            }

            if !blocks.isEmpty {
                Section(blockCountText(blocks.count)) {
                    ForEach(blocks) { block in
                        LabeledContent(block.blockerUserId, value: formattedReportDate(block.createdAt))
                            .font(.caption.monospaced())
                    }
                }
            }

            if let errorMessage {
                Section {
                    Text(errorMessage)
                        .foregroundStyle(Color.Theme.danger)
                }
            }

            Section("Actions") {
                Button {
                    Task { await resolve(action: "none") }
                } label: {
                    Label("No Action", systemImage: "checkmark.circle")
                }
                .disabled(isWorking)

                Button(role: .destructive) {
                    showBlockConfirmation = true
                } label: {
                    Label("Block Reported User", systemImage: "hand.raised")
                }
                .disabled(isWorking)

                Button(role: .destructive) {
                    showSuspendConfirmation = true
                } label: {
                    Label("Suspend Reported User", systemImage: "person.crop.circle.badge.xmark")
                }
                .disabled(isWorking)

                if report.contentId != nil {
                    Button(role: .destructive) {
                        showRemoveConfirmation = true
                    } label: {
                        Label(isPostReport ? "Remove Post" : "Remove Reported Content", systemImage: "trash")
                    }
                    .disabled(isWorking)
                }

                if report.reportedAvatarUpdatedAt != nil {
                    Button(role: .destructive) {
                        showRemovePhotoConfirmation = true
                    } label: {
                        Label("Remove Profile Photo", systemImage: "person.crop.circle.badge.minus")
                    }
                    .disabled(isWorking)
                }

                if report.reportedBio?.isEmpty == false {
                    Button(role: .destructive) {
                        showClearBioConfirmation = true
                    } label: {
                        Label("Clear Bio", systemImage: "text.badge.xmark")
                    }
                    .disabled(isWorking)
                }
            }
        }
        .navigationTitle("Report Detail")
        .bugReportToolbarItem()
        .navigationBarTitleDisplayMode(.inline)
        .confirmationDialog(
            "Block reported user?",
            isPresented: $showBlockConfirmation,
            titleVisibility: .visible
        ) {
            Button("Block", role: .destructive) {
                Task { await resolve(action: "block") }
            }
            Button("Cancel", role: .cancel) {}
        } message: {
            Text("This resolves the report, ends any relationship between these users, and prevents future invitations in either direction.")
        }
        .confirmationDialog(
            isPostReport ? "Remove reported post?" : "Remove reported content?",
            isPresented: $showRemoveConfirmation,
            titleVisibility: .visible
        ) {
            Button(isPostReport ? "Remove Post" : "Remove Content", role: .destructive) {
                Task { await resolve(action: "remove_content") }
            }
            Button("Cancel", role: .cancel) {}
        } message: {
            Text(isPostReport
                 ? "This takes the post down for everyone and resolves the report. The author's logged workout stays."
                 : "This permanently deletes the reported item and resolves the report.")
        }
        .confirmationDialog(
            "Remove profile photo?",
            isPresented: $showRemovePhotoConfirmation,
            titleVisibility: .visible
        ) {
            Button("Remove Photo", role: .destructive) {
                Task { await resolve(action: "remove_photo") }
            }
            Button("Cancel", role: .cancel) {}
        } message: {
            Text("This deletes the reported user's profile photo and resolves the report. They can set a new one.")
        }
        .confirmationDialog(
            "Clear bio?",
            isPresented: $showClearBioConfirmation,
            titleVisibility: .visible
        ) {
            Button("Clear Bio", role: .destructive) {
                Task { await resolve(action: "clear_bio") }
            }
            Button("Cancel", role: .cancel) {}
        } message: {
            Text("This clears the reported user's bio and resolves the report. They can write a new one.")
        }
        .confirmationDialog(
            "Suspend reported user?",
            isPresented: $showSuspendConfirmation,
            titleVisibility: .visible
        ) {
            Button("Suspend User", role: .destructive) {
                Task { await resolve(action: "suspend_user") }
            }
            Button("Cancel", role: .cancel) {}
        } message: {
            Text("This suspends the account and immediately ends all of the reported user's active coaching relationships.")
        }
    }

    private func resolve(action: String) async {
        isWorking = true
        errorMessage = nil
        do {
            _ = try await APIClient.shared.resolveAdminUserReport(id: report.id, action: action)
            await MainActor.run {
                onResolved(report.id)
                dismiss()
            }
        } catch {
            await MainActor.run {
                errorMessage = "Could not resolve report. Please try again."
                isWorking = false
            }
        }
    }
}

/// The admin's word for where a report was made (#3404).
func reportSurfaceTitle(_ surface: String) -> String {
    switch surface {
    case "profile": return "Profile"
    case "photo": return "Profile Photo"
    case "post": return "Post"
    case "comment": return "Comment"
    case "coaching": return "Coaching"
    default: return surface.capitalized
    }
}

func formattedReportDate(_ value: String) -> String {
    guard let date = parsedReportDate(value) else { return value }
    return DateFormatter.localizedString(from: date, dateStyle: .medium, timeStyle: .short)
}

/// How long an open report has waited (#3403): minutes under an hour, hours
/// under a day, then days and hours. Nil when the date doesn't parse.
func reportWaitingText(_ createdAt: String, now: Date = Date()) -> String? {
    guard let date = parsedReportDate(createdAt) else { return nil }
    let minutes = max(0, Int(now.timeIntervalSince(date) / 60))
    if minutes < 60 { return "Waiting \(minutes)m" }
    let hours = minutes / 60
    if hours < 24 { return "Waiting \(hours)h" }
    return "Waiting \(hours / 24)d \(hours % 24)h"
}

/// Past the 24 hours the App Review notes promise a review within.
func reportIsOverdue(_ createdAt: String, now: Date = Date()) -> Bool {
    guard let date = parsedReportDate(createdAt) else { return false }
    return now.timeIntervalSince(date) > 24 * 60 * 60
}

func blockCountText(_ count: Int) -> String {
    count == 1 ? "Blocked by 1 person" : "Blocked by \(count) people"
}

private func parsedReportDate(_ value: String) -> Date? {
    let formatter = ISO8601DateFormatter()
    formatter.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
    if let date = formatter.date(from: value) { return date }
    formatter.formatOptions = [.withInternetDateTime]
    return formatter.date(from: value)
}
