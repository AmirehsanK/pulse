import { defineConfig } from "@playwright/test";

export default defineConfig({
  use: { baseURL: "http://127.0.0.1:3101", channel: "chrome", actionTimeout: 5000 },
  outputDir: "../test-results/release",
  timeout: 120_000,
});
