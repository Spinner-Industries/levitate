export function removeSuccessfulRows(current, selected, failedIds) {
  const succeeded = new Set(selected.filter((item) => !failedIds.has(item.id)).map((item) => item.id));
  return current.filter((row) => !succeeded.has(row.id));
}
