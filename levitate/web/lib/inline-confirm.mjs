// A bulk confirm is keyed by the exact set of rows it will act on, and the
// prompt only renders under the key of the current selection. Changing the
// selection after clicking Delete hides the prompt instead of leaving a
// Confirm button that acts on rows the admin has since unticked.
export function selectionKey(ids) {
  return `selection:${[...ids].sort().join(",")}`;
}
