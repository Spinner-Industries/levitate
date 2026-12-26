import AuthKit

extension APIClient {
    /// `weekStart` is a Monday, "yyyy-MM-dd".
    func fetchWeekPlanSummaries(weekStart: String) async throws -> WeekPlanSummaries {
        try await get("/week-plan?week_start=\(weekStart)")
    }
}
