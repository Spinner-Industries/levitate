import assert from "node:assert/strict";
import test from "node:test";
import { sourceURL, youtubeSearchURL } from "./external-links.mjs";

test("builds an encoded YouTube search URL", () => {
  assert.equal(
    youtubeSearchURL("Push up & press"),
    "https://www.youtube.com/results?search_query=Push%20up%20%26%20press",
  );
});

test("allows only HTTP and HTTPS source URLs", () => {
  assert.equal(sourceURL("https://example.com/video?id=1"), "https://example.com/video?id=1");
  assert.equal(sourceURL("http://example.com/video"), "http://example.com/video");
  assert.equal(sourceURL("javascript:alert(1)"), null);
  assert.equal(sourceURL("not a URL"), null);
  assert.equal(sourceURL(null), null);
});
