import { defineConfig } from "@playwright/test";
export default defineConfig({
  testDir: "tests",
  testMatch: /.*\.spec\.ts/,
  workers: 1,
  timeout: 45000,
  projects: [
    { name: "chromium", use: { browserName: "chromium" } },
    { name: "firefox", use: { browserName: "firefox" } },
    { name: "edge", use: { browserName: "chromium", channel: "msedge" } },
  ],
  use: {
    offline: true,
    viewport: { width: 1280, height: 720 },
    trace: "retain-on-failure",
  },
  reporter: "line",
});
