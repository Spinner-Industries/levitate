import AuthKit
import Combine
import Foundation
import UIKit

/// The Edit Public Profile form: handle with a live
/// availability check, display name, bio, avatar, and the privacy settings.
@MainActor
final class EditPublicProfileModel: ObservableObject {
    enum AvatarChange: Equatable {
        case keep
        case replace(Data)
        case remove
    }

    @Published var handle: String
    @Published var displayName: String
    @Published var bio: String
    @Published var followApproval: Bool
    @Published var activityVisibility: ActivityVisibility
    @Published var shareWorkoutsByDefault: Bool
    @Published var publicCards: Bool
    @Published var boardOptIn: Bool
    @Published var includeInGymStats: Bool
    @Published var avatarChange: AvatarChange = .keep
    @Published private(set) var availability: HandleAvailability = .idle
    @Published private(set) var isSaving = false
    @Published var errorMessage: String?

    let original: UserProfile
    private let source: PublicProfileSource

    init(profile: UserProfile, source: PublicProfileSource = PublicProfileSources.current) {
        original = profile
        self.source = source
        handle = profile.handle ?? ""
        displayName = profile.displayName ?? ""
        bio = profile.bio ?? ""
        followApproval = profile.followApproval ?? true
        activityVisibility = profile.activityVisibility.flatMap(ActivityVisibility.init(rawValue:)) ?? .followers
        shareWorkoutsByDefault = profile.shareWorkoutsByDefault ?? false
        publicCards = profile.publicCards ?? false
        boardOptIn = profile.boardOptIn ?? false
        includeInGymStats = profile.includeInGymStats ?? true
    }

    var hasAvatar: Bool {
        switch avatarChange {
        case .keep: return original.avatarUpdatedAt != nil
        case .replace: return true
        case .remove: return false
        }
    }

    /// The fields that differ from the saved profile; empty when nothing changed.
    var update: PublicProfileUpdate {
        var update = PublicProfileUpdate()
        let normalized = HandleRules.normalize(handle)
        if normalized != (original.handle ?? "") {
            update.handle = normalized
        }
        let name = displayName.trimmingCharacters(in: .whitespacesAndNewlines)
        if name != (original.displayName ?? "") {
            update.displayName = name
        }
        let trimmedBio = bio.trimmingCharacters(in: .whitespacesAndNewlines)
        if trimmedBio != (original.bio ?? "") {
            update.bio = trimmedBio
        }
        if followApproval != (original.followApproval ?? true) {
            update.followApproval = followApproval
        }
        if activityVisibility.rawValue != (original.activityVisibility ?? ActivityVisibility.followers.rawValue) {
            update.activityVisibility = activityVisibility.rawValue
        }
        if shareWorkoutsByDefault != (original.shareWorkoutsByDefault ?? false) {
            update.shareWorkoutsByDefault = shareWorkoutsByDefault
        }
        if publicCards != (original.publicCards ?? false) {
            update.publicCards = publicCards
        }
        if boardOptIn != (original.boardOptIn ?? false) {
            update.boardOptIn = boardOptIn
        }
        if includeInGymStats != (original.includeInGymStats ?? true) {
            update.includeInGymStats = includeInGymStats
        }
        return update
    }

    /// Why the form cannot be saved, or nil when it can. Only a changed handle
    /// is checked, so the privacy settings save for a user who has none.
    var validationMessage: String? {
        if update.handle != nil, let problem = HandleRules.problem(with: handle) {
            return "Handle: \(problem)"
        }
        return otherFieldsValidationMessage
    }

    /// The error shown at the bottom of the form. A handle problem is left
    /// out while the live check states it under the field, so the screen
    /// never says one error twice.
    var formMessage: String? {
        if let errorMessage { return errorMessage }
        guard !update.isEmpty else { return nil }
        if handleCheckShowsProblem {
            return otherFieldsValidationMessage
        }
        return validationMessage
    }

    /// The typed handle is one `checkHandle()` reports beside the field.
    private var handleCheckShowsProblem: Bool {
        let normalized = HandleRules.normalize(handle)
        return !normalized.isEmpty && normalized != original.handle
            && HandleRules.problem(with: handle) != nil
    }

    private var otherFieldsValidationMessage: String? {
        if displayName.trimmingCharacters(in: .whitespacesAndNewlines).count > HandleRules.displayNameMaxLength {
            return "Display name: use at most \(HandleRules.displayNameMaxLength) characters."
        }
        if bio.trimmingCharacters(in: .whitespacesAndNewlines).count > HandleRules.bioMaxLength {
            return "Bio: use at most \(HandleRules.bioMaxLength) characters."
        }
        return nil
    }

    var canSave: Bool {
        validationMessage == nil && availability != .taken && !isSaving
            && (!update.isEmpty || avatarChange != .keep)
    }

    /// Checks the typed handle. The view calls this from `.task(id: handle)`
    /// after a short pause, so a newer keystroke cancels an older check.
    func checkHandle() async {
        let normalized = HandleRules.normalize(handle)
        if normalized.isEmpty || normalized == original.handle {
            availability = .idle
            return
        }
        if let problem = HandleRules.problem(with: handle) {
            availability = .invalid(problem)
            return
        }
        availability = .checking
        do {
            let free = try await source.isHandleAvailable(normalized, ownID: original.id)
            guard !Task.isCancelled else { return }
            availability = free ? .available : .taken
        } catch {
            guard !Task.isCancelled else { return }
            availability = .unknown
        }
    }

    func setAvatar(from image: UIImage) {
        guard let jpeg = AvatarImage.jpegData(from: image) else {
            errorMessage = "That photo couldn't be used. Try another."
            return
        }
        avatarChange = .replace(jpeg)
    }

    /// Saves the changed fields, then the avatar, and returns the profile as
    /// the API now has it, or nil (with `errorMessage` set) on failure.
    func save() async -> UserProfile? {
        guard canSave else { return nil }
        isSaving = true
        defer { isSaving = false }
        errorMessage = nil
        do {
            var saved = original
            if !update.isEmpty {
                saved = try await source.update(update)
            }
            switch avatarChange {
            case .keep:
                return saved
            case .replace(let jpeg):
                try await source.uploadAvatar(jpeg: jpeg)
            case .remove:
                try await source.deleteAvatar()
            }
            return try await source.fetchOwnProfile()
        } catch APIError.conflict {
            availability = .taken
            errorMessage = HandleAvailability.taken.message
        } catch {
            errorMessage = "Your profile couldn't be saved. Try again."
        }
        return nil
    }

    /// A user who has not picked a handle is asked to before any social
    /// screen (social is for everyone).
    static func needsHandlePrompt(profile: UserProfile?) -> Bool {
        guard let profile else { return false }
        return (profile.handle ?? "").isEmpty
    }
}
