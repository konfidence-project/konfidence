import { execFile } from "node:child_process";
import path from "node:path";
import { promisify } from "node:util";

import { expect, test } from "@playwright/test";

const run = promisify(execFile);

// task web:e2e sets both variables. The config path is relative to platforms/web,
// where Playwright runs.
function requiredEnv(name: string): string {
  const value = process.env[name];
  if (!value) {
    throw new Error(`${name} is not set; run the flow through task web:e2e`);
  }
  return value;
}

// The link is the only line on stdout (commands spec §5).
async function inviteSuperadmin(): Promise<string> {
  const binary = path.resolve(requiredEnv("KONFIDENCE_BIN"));
  const config = requiredEnv("KONFIDENCE_E2E_CONFIG");
  const { stdout } = await run(binary, ["superadmin", "invite", "--config", config]);
  return stdout.trim();
}

let setupLink: string;

test.beforeAll(async () => {
  setupLink = await inviteSuperadmin();
});

test("a person sets up an installation in a real browser", async ({ page }) => {
  // Chrome checks the relying party ID against the host of publicURL, so the
  // link must name localhost, never an IP address (setup spec §10).
  const link = new URL(setupLink);
  expect(link.hostname).toBe("localhost");
  expect(link.pathname).toBe("/setup");
  expect(link.hash.length).toBeGreaterThan(1);

  const cdp = await page.context().newCDPSession(page);
  await cdp.send("WebAuthn.enable");
  await cdp.send("WebAuthn.addVirtualAuthenticator", {
    options: {
      protocol: "ctap2",
      transport: "internal",
      hasResidentKey: true,
      hasUserVerification: true,
      isUserVerified: true,
      automaticPresenceSimulation: true,
    },
  });

  await page.goto(setupLink);
  await expect(page.getByRole("heading", { level: 1, name: "Set up Konfidence" })).toBeVisible();

  await page.getByRole("textbox", { name: "Name" }).fill("Ada Lovelace");
  await page.getByRole("textbox", { name: "E-mail address" }).fill("ada@example.com");
  await page.getByRole("button", { name: "Create passkey" }).click();

  await expect(page.getByRole("heading", { level: 1, name: "Konfidence is set up" })).toBeVisible();
});
