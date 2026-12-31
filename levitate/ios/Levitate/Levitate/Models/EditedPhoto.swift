import Foundation

/// The photo in an edit form: the one the API has, loaded for display, and
/// what the user did with it. Only a change is sent on save.
struct EditedPhoto {
    var data: Data?
    private(set) var loadFailed = false
    private var original: Data?

    init() {}

    var isChanged: Bool { data != original }

    mutating func finishLoad(_ result: Result<Data, Error>) {
        switch result {
        case .success(let loaded):
            original = loaded
            // A photo chosen while this one loaded stays.
            if data == nil { data = loaded }
        case .failure(let error):
            if LoadFailure.isCancellation(error) { return }
            loadFailed = true
        }
    }

    static func fetch(from url: URL, session: URLSession = .shared) async throws -> Data {
        let (data, response) = try await session.data(from: url)
        guard (response as? HTTPURLResponse)?.statusCode == 200 else { throw URLError(.badServerResponse) }
        return data
    }
}
