/// An exercise taken off a workout's list before the API has confirmed its
/// delete, kept so a failure can put it back where it was.
struct WorkoutExerciseRemoval {
    private let exercise: WorkoutExercise
    private let followingIDs: Set<String>

    /// Takes the exercise off `exercises`; nil when it isn't there.
    init?(of id: String, from exercises: inout [WorkoutExercise]) {
        guard let index = exercises.firstIndex(where: { $0.id == id }) else { return nil }
        followingIDs = Set(exercises[(index + 1)...].map(\.id))
        exercise = exercises.remove(at: index)
    }

    /// Puts the exercise back ahead of those that followed it, unless a
    /// reload already has. Not by index: others may have gone meanwhile.
    func undo(in exercises: inout [WorkoutExercise]) {
        guard !exercises.contains(where: { $0.id == exercise.id }) else { return }
        let index = exercises.firstIndex { followingIDs.contains($0.id) } ?? exercises.endIndex
        exercises.insert(exercise, at: index)
    }
}
