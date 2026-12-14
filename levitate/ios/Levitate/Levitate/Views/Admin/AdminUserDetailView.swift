import SwiftUI

/// One user's account and an entitlement editor: the effective tier per axis
/// with Save or Remove for the admin grant. No feature waits on a grant
/// (ADR 069). Purchases and invites are never edited here.
struct AdminUserDetailView: View {
    let userID: String
    let source: AdminUserSource
    /// Called with the updated list row after every change, so the Users list
    /// shows the new tiers without reloading.
    var onChange: (AdminUser) -> Void = { _ in }

    @State private var detail: AdminUserDetail?
    @State private var isWorking = false
    @State private var errorMessage: String?

    var body: some View {
        Group {
            if let detail {
                Form {
                    Section("Account") {
                        LabeledContent("Name", value: detail.user.name.isEmpty ? "No name" : detail.user.name)
                        LabeledContent("Email", value: detail.user.email.isEmpty ? "No email" : detail.user.email)
                        LabeledContent("Role", value: detail.user.role.rawValue)
                        LabeledContent("Status", value: detail.user.suspendedAt == nil ? "Active" : "Suspended")
                        if detail.user.suspendedAt != nil, let reason = detail.user.suspensionReason {
                            LabeledContent("Reason", value: reason)
                        }
                    }
                    if detail.user.role == .admin {
                        Section {
                            Text("Admins hold the top tier on every axis regardless of grants.")
                                .font(.footnote)
                                .foregroundStyle(.secondary)
                        }
                    }
                    ForEach(EntitlementAxis.all) { axis in
                        EntitlementEditorSection(
                            axis: axis,
                            effective: detail.effective(axis.id),
                            grant: detail.adminGrant(axis.id),
                            isWorking: isWorking,
                            save: { tier, expiresAt in
                                await run { try await source.setEntitlements(id: userID, grants: [
                                    AdminEntitlementGrant(axis: axis.id, tier: tier, expiresAt: expiresAt),
                                ]) }
                            },
                            remove: { await run { try await source.removeEntitlement(id: userID, axis: axis.id) } }
                        )
                        // Re-keying on the grant resets the editor to what the API holds.
                        .id("\(axis.id)-\(detail.adminGrant(axis.id).map { "\($0.tier)-\($0.expiresAt ?? "")" } ?? "none")")
                    }
                }
            } else if errorMessage == nil {
                ProgressView()
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
            } else {
                ContentUnavailableView("User Unavailable", systemImage: "person.crop.circle.badge.exclamationmark")
            }
        }
        .navigationTitle(detail.map { $0.user.name.isEmpty ? "User" : $0.user.name } ?? "User")
        .bugReportToolbarItem()
        .navigationBarTitleDisplayMode(.inline)
        .task { await load() }
        .alert("Action Failed", isPresented: Binding(
            get: { errorMessage != nil && detail != nil },
            set: { if !$0 { errorMessage = nil } }
        )) {
            Button("OK", role: .cancel) {}
        } message: {
            Text(errorMessage ?? "")
        }
    }

    private func load() async {
        do {
            detail = try await source.fetchUser(id: userID)
        } catch is CancellationError {
        } catch {
            errorMessage = "The user could not be loaded."
        }
    }

    private func run(_ action: () async throws -> AdminUserDetail) async {
        isWorking = true
        defer { isWorking = false }
        do {
            let updated = try await action()
            detail = updated
            onChange(updated.user)
        } catch {
            errorMessage = "The entitlement could not be updated."
        }
    }
}

/// One axis: its effective tier and source, a tier picker, an optional expiry,
/// and Save and Remove for the admin-sourced grant.
private struct EntitlementEditorSection: View {
    let axis: EntitlementAxis
    let effective: AdminEntitlement?
    let grant: AdminEntitlement?
    let isWorking: Bool
    let save: (_ tier: String, _ expiresAt: String?) async -> Void
    let remove: () async -> Void

    @State private var tier: String
    @State private var expires: Bool
    @State private var expiryDay: Date

    init(axis: EntitlementAxis, effective: AdminEntitlement?, grant: AdminEntitlement?, isWorking: Bool,
         save: @escaping (_ tier: String, _ expiresAt: String?) async -> Void, remove: @escaping () async -> Void) {
        self.axis = axis
        self.effective = effective
        self.grant = grant
        self.isWorking = isWorking
        self.save = save
        self.remove = remove
        _tier = State(initialValue: grant?.tier ?? axis.tiers[0])
        _expires = State(initialValue: grant?.expiresAt != nil)
        let inAMonth = Calendar.current.date(byAdding: .day, value: 30, to: .now) ?? .now
        _expiryDay = State(initialValue: grant?.expiresAt.flatMap { AdminEntitlementGrant.day(of: $0) } ?? inAMonth)
    }

    private var expiresAt: String? {
        expires ? AdminEntitlementGrant.expiry(endOf: expiryDay) : nil
    }

    private var unchanged: Bool {
        grant != nil && grant?.tier == tier && grant?.expiresAt == expiresAt
    }

    private var effectiveText: String {
        guard let effective else { return "None" }
        let until = effective.expiresAt.map { " · until \($0.prefix(10))" } ?? ""
        return "\(effective.tier) · \(effective.source)\(until)"
    }

    var body: some View {
        Section(axis.label) {
            LabeledContent("Current", value: effectiveText)
                .accessibilityIdentifier("entitlement-effective-\(axis.id)")
            Picker("Tier", selection: $tier) {
                ForEach(axis.tiers, id: \.self) { Text($0).tag($0) }
            }
            .pickerStyle(.segmented)
            .accessibilityIdentifier("entitlement-tier-\(axis.id)")
            Toggle("Expires", isOn: $expires)
                .accessibilityIdentifier("entitlement-expires-\(axis.id)")
            if expires {
                DatePicker("Expiry", selection: $expiryDay, in: Date.now..., displayedComponents: .date)
            }
            Button("Save") { Task { await save(tier, expiresAt) } }
                .disabled(isWorking || unchanged)
                .accessibilityIdentifier("entitlement-save-\(axis.id)")
            Button("Remove", role: .destructive) { Task { await remove() } }
                .disabled(isWorking || grant == nil)
                .accessibilityIdentifier("entitlement-remove-\(axis.id)")
        }
    }
}
