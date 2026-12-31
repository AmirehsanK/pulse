import { defineConfig } from "@playwright/test";

const baseURL = "http://127.0.0.1:3130";

export default defineConfig({
  testDir: "./tests",
  use: { baseURL, colorScheme: "light" },
  snapshotPathTemplate: "{testDir}/screenshots/{platform}/{arg}{ext}",
  webServer: {
    command: "npm start -- --port 3130",
    url: baseURL,
    timeout: 30_000,
  },
});
