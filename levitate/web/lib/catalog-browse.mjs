export function exerciseMatchesFilters(exercise, search, type) {
  const query = search.trim().toLowerCase();
  const matchesSearch =
    !query ||
    exercise.name.toLowerCase().includes(query) ||
    exercise.movement_name.toLowerCase().includes(query);
  return matchesSearch && (!type || exercise.exercise_type === type);
}

export function exercisePrescription(exercise) {
  if (exercise.exercise_type === "timer" && exercise.suggested_duration) {
    return `${exercise.suggested_duration} sec`;
  }
  if (exercise.exercise_type === "distance" && exercise.suggested_distance) {
    return `${exercise.suggested_distance} ${exercise.distance_unit ?? ""}`.trim();
  }
  if (exercise.suggested_sets && exercise.suggested_reps) {
    return `${exercise.suggested_sets} sets × ${exercise.suggested_reps} reps`;
  }
  return `${exercise.exercise_type.charAt(0).toUpperCase()}${exercise.exercise_type.slice(1)} exercise`;
}
