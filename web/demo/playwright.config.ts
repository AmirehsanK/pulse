import { defineConfig } from "@playwright/test";

// Only run explicitly against an empty, disposable Compose project.
export default defineConfig({
  use: { baseURL: "http://127.0.0.1:3100", channel: "chrome" },
  outputDir: "../test-results/demo",
  timeout: 90_000,
});
