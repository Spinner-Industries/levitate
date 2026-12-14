import { defineConfig } from "@playwright/test";
import mockAPI from "./smoke/mock-api.json";

const externalBaseURL = process.env.PLAYWRIGHT_BASE_URL;

export default defineConfig({
  testDir: "./smoke",
  fullyParallel: true,
  retries: 0,
  reporter: "line",
  use: {
    baseURL: externalBaseURL ?? "http://127.0.0.1:3000",
    trace: "retain-on-failure",
  },
  // Locally there is no Go API, so server components that render under test
  // read from smoke/mock-api.mjs instead.
  webServer: externalBaseURL
    ? undefined
    : [
        {
          command: "node smoke/mock-api.mjs",
          port: mockAPI.port,
          reuseExistingServer: false,
        },
        {
          command: "npm run start",
          url: "http://127.0.0.1:3000",
          reuseExistingServer: false,
          timeout: 60_000,
          env: {
            API_BASE_URL: `http://127.0.0.1:${mockAPI.port}`,
            APPLE_APP_IDS: "ABCDE12345.example.App,ABCDE12345.example.App.staging",
            APP_STORE_URL: "https://apps.apple.com/app/id1234567890",
          },
        },
      ],
});
