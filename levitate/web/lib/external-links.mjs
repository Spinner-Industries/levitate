export function youtubeSearchURL(name) {
  return `https://www.youtube.com/results?search_query=${encodeURIComponent(name)}`;
}

export function sourceURL(value) {
  try {
    const url = new URL(value ?? "");
    return ["https:", "http:"].includes(url.protocol) ? url.href : null;
  } catch {
    return null;
  }
}
