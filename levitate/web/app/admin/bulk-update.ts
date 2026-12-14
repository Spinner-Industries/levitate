export async function runBulkUpdate<T, U>(
  items: T[],
  update: (item: T) => Promise<U>,
  batchSize = 10
): Promise<{ updated: U[]; failed: number }> {
  const updated: U[] = [];
  let failed = 0;
  for (let index = 0; index < items.length; index += batchSize) {
    const results = await Promise.allSettled(items.slice(index, index + batchSize).map(update));
    for (const result of results) {
      if (result.status === "fulfilled") updated.push(result.value);
      else failed += 1;
    }
  }
  return { updated, failed };
}
