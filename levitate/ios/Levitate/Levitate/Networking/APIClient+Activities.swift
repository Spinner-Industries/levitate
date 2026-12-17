import AuthKit
import Foundation

extension APIClient {
    /// The caller's newest activities, newest first.
    func fetchActivities(limit: Int = 100) async throws -> [Activity] {
        try await get("/activities?limit=\(limit)")
    }

    func fetchActivity(id: String) async throws -> Activity {
        try await get("/activities/\(id)")
    }

    /// `POST /activities`: a manual activity. Offline, use `ActivityQueue`.
    func createActivity(_ draft: ActivityDraft) async throws -> Activity {
        try await post("/activities", body: draft)
    }

    /// `PATCH /activities/{id}`: name, notes, duration and sport.
    func updateActivity(id: String, _ patch: ActivityPatch) async throws -> Activity {
        let data = try await sendRaw("PATCH", "/activities/\(id)", contentType: "application/json",
                                     body: JSONEncoder().encode(patch))
        return try JSONDecoder().decode(Activity.self, from: data)
    }

    func deleteActivity(id: String) async throws {
        try await delete("/activities/\(id)")
    }
}
