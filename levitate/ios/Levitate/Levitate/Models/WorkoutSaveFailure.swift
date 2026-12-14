import Foundation
import AuthKit

/// The alert text when saving a workout log fails (#3104). Only a network
/// failure or a server error is worth retrying, so only those say so: a 401
/// or a rejected log fails the same way on every retry, and telling the user
/// to check their connection sends them after the wrong problem.
enum WorkoutSaveFailure {
    static let offlineMessage = "Could not save your workout. Check your connection and try again."
    static let signedOutMessage = "Your sign-in has expired, so the workout could not be saved. Sign in again, then save it."
    static let rejectedMessage = "The server could not accept this workout, so saving it again will not help. Please report the problem."
    static let serverMessage = "The server had a problem saving your workout. Try again in a moment."
    static let unreadableReplyMessage = "Your workout may have saved, but the app could not read the server's reply. Check your history before saving again."
    static let genericMessage = "Could not save your workout. Try again in a moment."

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
        if error is DecodingError {
            return unreadableReplyMessage
        }
        switch error as? APIError {
        case .httpError(401, _)?:
            return signedOutMessage
        case .httpError(let code, _)? where (500..<600).contains(code):
            return serverMessage
        case .httpError?, .conflict?:
            return rejectedMessage
        case .invalidURL?, nil:
            return genericMessage
        }
    }
}
