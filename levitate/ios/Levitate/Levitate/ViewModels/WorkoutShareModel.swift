import Combine
import Foundation

/// The finish screen's 'Share to Followers' (#2558): the toggle, which starts
/// from the user's Share Workouts by Default, an optional caption, and posting
/// the session's logs when the user taps Done.
@MainActor
final class WorkoutShareModel: ObservableObject {
    static let captionMaxLength = 500

    @Published var isOn = false
    @Published var caption = ""
    @Published private(set) var isPosting = false
    /// Why the last share didn't go through; Done stays put so the user can
    /// fix the caption, try again, or turn sharing off.
    @Published private(set) var failure: String?
    /// Logs already posted, so trying again doesn't post them twice.
    private var posted: Set<String> = []
    private var appliedDefault = false

    private let source: WorkoutShareSource

    init(source: WorkoutShareSource = WorkoutShareSources.current) {
        self.source = source
    }

    /// Sets the toggle from the user's default, once: the screen calls this
    /// when it appears, and a later appearance keeps what the user chose.
    func applyDefault(_ on: Bool) {
        guard !appliedDefault else { return }
        appliedDefault = true
        isOn = on
    }

    /// The caption to send: trimmed, nil when empty.
    var trimmedCaption: String? {
        let text = caption.trimmingCharacters(in: .whitespacesAndNewlines)
        return text.isEmpty ? nil : text
    }

    var captionTooLong: Bool { (trimmedCaption?.count ?? 0) > Self.captionMaxLength }

    /// Posts each of `logIDs` when sharing is on. True when the screen may
    /// finish: sharing is off, or every log is posted.
    func finish(logIDs: [String]) async -> Bool {
        guard isOn, !logIDs.isEmpty else { return true }
        guard !isPosting else { return false }
        if captionTooLong {
            failure = "Use at most \(Self.captionMaxLength) characters in the caption."
            return false
        }
        isPosting = true
        defer { isPosting = false }
        failure = nil
        for id in logIDs where !posted.contains(id) {
            do {
                _ = try await source.share(logID: id, caption: trimmedCaption, isPrivate: false)
                posted.insert(id)
            } catch {
                failure = "Couldn't share: \(CommentRules.failureMessage(for: error))"
                return false
            }
        }
        return true
    }

    /// The post behind the share card's link (#2568), made when the user taps
    /// Share: posted to followers, with the caption, when sharing is on —
    /// so Done doesn't post it again — and otherwise a private post only the
    /// link reaches. Nil when it didn't go through, with `failure` saying why;
    /// the card is then shared without the link.
    func linkPost(logID: String) async -> ActivityPost? {
        let toFollowers = isOn
        if toFollowers && captionTooLong {
            failure = "Use at most \(Self.captionMaxLength) characters in the caption."
            return nil
        }
        failure = nil
        do {
            let post = try await source.share(logID: logID, caption: toFollowers ? trimmedCaption : nil,
                                              isPrivate: !toFollowers)
            if toFollowers { posted.insert(logID) }
            return post
        } catch {
            failure = "Couldn't add the link: \(CommentRules.failureMessage(for: error))"
            return nil
        }
    }
}
