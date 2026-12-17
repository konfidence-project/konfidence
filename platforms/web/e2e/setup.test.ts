import { execFile } from "node:child_process";
import path from "node:path";
import { promisify } from "node:util";

import { expect, test, type Page } from "@playwright/test";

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
async function printLink(...command: string[]): Promise<string> {
  const binary = path.resolve(requiredEnv("KONFIDENCE_BIN"));
  const config = requiredEnv("KONFIDENCE_E2E_CONFIG");
  const { stdout } = await run(binary, ["superadmin", ...command, "--config", config]);
  return stdout.trim();
}

// The colour a person sees behind the content: the nearest painted background.
async function pageColour(page: Page): Promise<string> {
  return page.locator("main").evaluate((main) => {
    for (let element: Element | null = main; element; element = element.parentElement) {
      const colour = getComputedStyle(element).backgroundColor;
      if (colour !== "rgba(0, 0, 0, 0)") return colour;
    }
    return "none";
  });
}

async function chooseInUserMenu(
  page: Page,
  role: "menuitem" | "menuitemradio",
  name: string,
): Promise<void> {
  await page.getByRole("button", { name: "User menu" }).click();
  await page.getByRole(role, { name, exact: true }).click();
  await expect(page.getByRole("menu")).toBeHidden();
}

// A device of a person that holds no passkey yet.
async function plugInDevice(page: Page): Promise<void> {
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
}

// The second flow needs the superadmin of the first one.
test.describe.configure({ mode: "serial" });

let setupLink: string;

test.beforeAll(async () => {
  setupLink = await printLink("invite");
});

test("a person sets up an installation, creates an organisation, and logs in again with the passkey", async ({
  page,
}) => {
  // Chrome checks the relying party ID against the host of publicURL, so the
  // link must name localhost, never an IP address (setup spec §10).
  const link = new URL(setupLink);
  expect(link.hostname).toBe("localhost");
  expect(link.pathname).toBe("/setup");
  expect(link.hash.length).toBeGreaterThan(1);

  await plugInDevice(page);

  await page.goto(setupLink);
  await expect(page.getByRole("heading", { level: 1, name: "Set up Konfidence" })).toBeVisible();

  await page.getByRole("textbox", { name: "Name" }).fill("Ada Lovelace");
  await page.getByRole("textbox", { name: "E-mail address" }).fill("ada@example.com");
  await page.getByRole("button", { name: "Create passkey" }).click();

  // The setup has logged the person in, so no login stands in between (D-632).
  const organisations = page.getByRole("heading", { level: 1, name: "Organisations" });
  await expect(organisations).toBeVisible();
  await expect(page).toHaveURL("/admin/organisations");
  await expect(page.getByRole("heading", { name: "Create the first organisation" })).toBeVisible();

  const lightColour = await pageColour(page);
  await chooseInUserMenu(page, "menuitemradio", "Dark");
  await expect.poll(() => pageColour(page)).not.toBe(lightColour);

  // The plan leaves open whether this is a link or a button.
  await page
    .getByRole("link", { name: "Create organisation" })
    .or(page.getByRole("button", { name: "Create organisation" }))
    .first()
    .click();
  await expect(page.getByRole("heading", { level: 1, name: "New organisation" })).toBeVisible();
  await page.getByRole("textbox", { name: "Name", exact: true }).fill("Acme Bank");
  await page.getByRole("textbox", { name: "Address", exact: true }).fill("acme-bank");
  await page.getByRole("textbox", { name: "E-mail address" }).fill("grace@acme.example");
  await page.getByRole("button", { name: "Create organisation" }).click();

  await expect(page.getByRole("heading", { level: 1, name: "Acme Bank" })).toBeVisible();
  await expect(
    page.getByRole("heading", { name: "Send this link to grace@acme.example" }),
  ).toBeVisible();
  const inviteLink = page.getByText(/\/invite#[A-Za-z0-9_-]{43}/);
  await expect(inviteLink).toBeVisible();
  expect(await inviteLink.innerText()).toContain(`${link.origin}/invite#`);

  await chooseInUserMenu(page, "menuitem", "Log out");
  await expect(page.getByRole("heading", { level: 1, name: "Log in" })).toBeVisible();

  await page.getByRole("button", { name: "Use a passkey" }).click();
  await expect(organisations).toBeVisible();
  await expect(page.getByRole("table").getByText("Acme Bank")).toBeVisible();
});

test("the only superadmin, who lost the passkey, gets back in with a link from the server", async ({
  page,
}) => {
  const resetLink = await printLink("reset", "ada@example.com");
  await plugInDevice(page);

  await page.goto(resetLink);
  await expect(page.getByRole("heading", { level: 1, name: "Create a new passkey" })).toBeVisible();
  await expect(page.getByText("For the superadmin ada@example.com.")).toBeVisible();
  await page.getByRole("button", { name: "Create passkey" }).click();

  await expect(page.getByRole("heading", { level: 1, name: "Organisations" })).toBeVisible();
  await chooseInUserMenu(page, "menuitem", "Log out");
  await page.getByRole("button", { name: "Use a passkey" }).click();
  await expect(page.getByRole("heading", { level: 1, name: "Organisations" })).toBeVisible();
});
