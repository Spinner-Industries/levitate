// How exercise names are shown (docs/catalog-standards.md, rule N2). Stored
// names carry no implement; it comes from the resistance fields and is shown in
// brackets: "Row" with dumbbells reads "Row (Dumbbell)". Bodyweight and machine
// exercises show the name alone. Mirrors ExerciseNaming in the iOS app.

const WEIGHT_LABELS = {
  cable_pulley: "Cable",
  ez_bar: "EZ Bar",
  trap_bar: "Trap Bar",
  medicine_ball: "Medicine Ball",
  smith_machine: "Smith Machine",
};
// Retired style that put the implement straight in resistance_type.
const LEGACY = { barbell: "barbell", dumbbell: "dumbbell", kettlebell: "kettlebell", cable: "cable_pulley" };

function weightLabel(weightType) {
  return WEIGHT_LABELS[weightType] ?? weightType.replace(/_/g, " ").replace(/\b\w/g, (c) => c.toUpperCase());
}

export function implementLabel(resistanceType, weightType) {
  if (resistanceType === "weight") return weightType ? weightLabel(weightType) : null;
  if (resistanceType === "band") return "Band";
  if (resistanceType && LEGACY[resistanceType]) return weightLabel(LEGACY[resistanceType]);
  return null;
}

export function exerciseDisplayName(name, resistanceType, weightType) {
  const label = implementLabel(resistanceType, weightType);
  if (!label || name.toLowerCase().includes(label.toLowerCase())) return name;
  return `${name} (${label})`;
}
