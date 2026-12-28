import SwiftUI
import AuthKit

/// What a screen's load has produced. Keeping `empty` and `failed`
/// apart is the point: a network failure must not read as "nothing here yet".
enum LoadState<Value> {
    case loading
    case empty
    case loaded(Value)
    case failed(Error)

    init() { self = .loading }

    var value: Value? {
        if case .loaded(let value) = self { return value }
        return nil
    }

    var isLoading: Bool {
        if case .loading = self { return true }
        return false
    }

    /// Starts a load. Content already on screen stays put, so a refresh
    /// doesn't flash a spinner over the list.
    mutating func begin() {
        if case .loaded = self { return }
        self = .loading
    }

    /// Edits loaded content in place, for an optimistic change or its
    /// rollback. Does nothing while there is no content.
    mutating func update(_ edit: (inout Value) -> Void) {
        guard case .loaded(var value) = self else { return }
        edit(&value)
        self = .loaded(value)
    }

    /// Settles a load. A cancelled load (the screen went away, a refresh was
    /// released) is not a failure, so it leaves the state as it was.
    mutating func finish(_ result: Result<Value, Error>, isEmpty: (Value) -> Bool) {
        switch result {
        case .success(let value):
            self = isEmpty(value) ? .empty : .loaded(value)
        case .failure(let error):
            if LoadFailure.isCancellation(error) { return }
            self = .failed(error)
        }
    }
}

extension LoadState {
    /// Edits loaded or empty content, then settles on whichever of the two it
    /// now is: adding to an empty list shows the list, deleting the last row
    /// shows the empty state. Does nothing while loading or failed.
    mutating func edit(empty: @autoclosure () -> Value, isEmpty: (Value) -> Bool, _ change: (inout Value) -> Void) {
        var value: Value
        switch self {
        case .loaded(let loaded): value = loaded
        case .empty: value = empty()
        case .loading, .failed: return
        }
        change(&value)
        self = isEmpty(value) ? .empty : .loaded(value)
    }
}

extension LoadState where Value: RangeReplaceableCollection {
    mutating func edit(_ change: (inout Value) -> Void) {
        edit(empty: Value(), isEmpty: \.isEmpty, change)
    }
}

extension LoadState where Value: Collection {
    mutating func finish(_ result: Result<Value, Error>) {
        finish(result, isEmpty: \.isEmpty)
    }
}

/// The user-facing text for a failed load or action. Raw `APIError` bodies
/// are server JSON, so only a 409's message (written for people) is shown.
enum LoadFailure {
    static let offlineMessage = "Check your connection and try again."
    static let genericMessage = "Something went wrong. Try again in a moment."

    static func message(for error: Error) -> String {
        if let urlError = error as? URLError {
            switch urlError.code {
            case .notConnectedToInternet, .networkConnectionLost, .timedOut,
                 .cannotConnectToHost, .cannotFindHost, .dataNotAllowed:
                return offlineMessage
            default:
                return genericMessage
            }
        }
        if case .conflict(let message)? = error as? APIError, !message.isEmpty {
            return message
        }
        return genericMessage
    }

    static func isCancellation(_ error: Error) -> Bool {
        error is CancellationError || (error as? URLError)?.code == .cancelled
    }
}

/// Renders a `LoadState`: a spinner while loading, the caller's empty view,
/// the caller's content, or a failure with Retry.
struct LoadStateView<Value, Content: View, Empty: View>: View {
    let state: LoadState<Value>
    let failedTitle: String
    let retry: () async -> Void
    let content: (Value) -> Content
    let empty: () -> Empty

    init(
        _ state: LoadState<Value>,
        failedTitle: String = "Couldn't Load",
        retry: @escaping () async -> Void,
        @ViewBuilder content: @escaping (Value) -> Content,
        @ViewBuilder empty: @escaping () -> Empty
    ) {
        self.state = state
        self.failedTitle = failedTitle
        self.retry = retry
        self.content = content
        self.empty = empty
    }

    var body: some View {
        switch state {
        case .loading:
            ProgressView().frame(maxWidth: .infinity, maxHeight: .infinity)
        case .empty:
            empty()
        case .loaded(let value):
            content(value)
        case .failed(let error):
            ContentUnavailableView {
                Label(failedTitle, systemImage: "exclamationmark.triangle")
            } description: {
                Text(LoadFailure.message(for: error))
            } actions: {
                Button("Retry") {
                    Task { await retry() }
                }
                .buttonStyle(.borderedProminent)
                .accessibilityIdentifier("loadStateRetry")
            }
        }
    }
}

/// Deletes rows one at a time so a list removes only what the API actually
/// deleted. Returns those ids and the first error, for an `errorAlert`.
enum ListDeletion {
    static func run<Item: Identifiable>(
        _ items: [Item],
        delete: (Item) async throws -> Void
    ) async -> (deleted: Set<Item.ID>, error: Error?) {
        var deleted: Set<Item.ID> = []
        var firstError: Error?
        for item in items {
            do {
                try await delete(item)
                deleted.insert(item.id)
            } catch {
                if firstError == nil { firstError = error }
            }
        }
        return (deleted, firstError)
    }
}

/// Deletes a detail screen's item. `onDeleted` (tell the list, close the
/// screen) runs only once the API has deleted it; otherwise the error is
/// returned, for an `errorAlert`.
enum ItemDeletion {
    static func run(delete: () async throws -> Void, onDeleted: () -> Void) async -> Error? {
        do {
            try await delete()
        } catch {
            return error
        }
        onDeleted()
        return nil
    }
}

/// An alert for a one-off action (delete, submit) that failed. Set `error`
/// to show it; dismissing clears it.
private struct ErrorAlert: ViewModifier {
    let title: String
    @Binding var error: Error?

    func body(content: Content) -> some View {
        content.alert(title, isPresented: Binding(
            get: { error != nil },
            set: { if !$0 { error = nil } }
        )) {
            Button("OK", role: .cancel) {}
        } message: {
            Text(error.map(LoadFailure.message(for:)) ?? "")
        }
    }
}

extension View {
    func errorAlert(_ title: String, error: Binding<Error?>) -> some View {
        modifier(ErrorAlert(title: title, error: error))
    }
}
