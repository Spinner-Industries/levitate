import SwiftUI

/// An exercise in a list: Train's Exercises, the exercise catalog and the
/// exercise picker.
struct ExerciseRow: View {
    let exercise: Exercise
    /// The alias the search found this row through.
    var matchedAlias: String? = nil
    var showsStatus = false

    var body: some View {
        ListRow(exercise.displayName, secondary: exercise.listDetail(matchedAlias: matchedAlias)) {
            ExerciseIconView(exercise: exercise)
        } badges: {
            ExerciseWeightIcon(exercise: exercise)
            if showsStatus {
                CatalogStatusBadge(status: exercise.catalogStatus)
            }
        }
    }
}
