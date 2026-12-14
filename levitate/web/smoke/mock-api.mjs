// A stand-in for the Go API in the local smoke run, which has no backend:
// playwright.config.ts starts it and points the web server's API_BASE_URL at
// it. It answers only the GET routes in mock-api.json, which server components
// read while rendering under test, and 404s the rest, as callers of an
// unreachable API already expect to fail.
//
// The post ids are the staging seed's (seed.PublicPostPro and
// seed.PrivatePostBasic), so the same spec runs against staging.

import { readFileSync } from "node:fs";
import { createServer } from "node:http";

const { port, routes } = JSON.parse(readFileSync(new URL("./mock-api.json", import.meta.url), "utf8"));

createServer((req, res) => {
  const body = req.method === "GET" ? routes[new URL(req.url, "http://mock").pathname] : undefined;
  if (!body) {
    res.writeHead(404, { "Content-Type": "text/plain" }).end("not found\n");
    return;
  }
  res.writeHead(200, { "Content-Type": "application/json" }).end(JSON.stringify(body));
}).listen(port, "127.0.0.1");
