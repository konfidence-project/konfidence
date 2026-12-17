import { defineConfig, devices } from "@playwright/test";

const baseURL = process.env.KONFIDENCE_E2E_PUBLIC_URL;
if (!baseURL) {
  throw new Error("KONFIDENCE_E2E_PUBLIC_URL is not set, run the tests through task web:e2e");
}

export default defineConfig({
  testDir: "e2e",
  testMatch: "**/*.test.ts",
  fullyParallel: false,
  use: { baseURL },
  projects: [{ name: "chromium", use: { ...devices["Desktop Chrome"] } }],
  webServer: {
    command: `${process.env.KONFIDENCE_BIN} run all --config e2e/konfidence.e2e.yaml`,
    url: `${baseURL}/`,
    reuseExistingServer: false,
    timeout: 60_000,
  },
});
