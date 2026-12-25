import Foundation

/// The logging field holding the keyboard in a workout session. The
/// screen owns one as its `@FocusState`, so a single keyboard Done button can put
/// the keyboard away whichever card's field is up, and the screen knows which
/// card to bring into view.
struct SetInputFocus: Hashable {
    enum Field: Hashable {
        case reps, repsRight, weight, weightRight, duration, durationRight, distance, distanceRight, note
    }

    let exerciseID: String
    let field: Field
    /// Set when the field is in a logged set's inline editor, so it
    /// doesn't share its focus value with the logging row's field.
    var setID: UUID? = nil

    /// Whether this field, once it has the keyboard, scrolls its card so the Log Set
    /// button under the inputs stays above the keyboard too. Not the session note:
    /// it sits below Log Set, and the system already keeps a focused field in view.
    /// Not a logged set's editor either, which sits above the inputs and keeps its
    /// Save and Cancel above its own fields.
    var keepsLogSetInView: Bool {
        field != .note && setID == nil
    }

    /// The list row to scroll, bottom edge to the keyboard, so Log Set sits above it;
    /// nil to leave the scroll to the system. The list scrolls to row IDs only (the
    /// workout list's `"card-…"` and `"ss-…"`), not to a button inside a card. A
    /// superset or choice group is one row of stacked cards, so its bottom is the
    /// focused card's only for the last card shown (`shownMemberIDs`, in order; a
    /// choice group shows just its pick). Scrolling an earlier member's group would
    /// push the field being typed into off the top.
    func listRowToScroll(supersetID: String?, shownMemberIDs: [String]) -> String? {
        guard keepsLogSetInView else { return nil }
        guard let supersetID else { return "card-\(exerciseID)" }
        return shownMemberIDs.last == exerciseID ? "ss-\(supersetID)" : nil
    }
}
