import { execFile } from "node:child_process";
import { createHmac, randomUUID } from "node:crypto";
import path from "node:path";
import { promisify } from "node:util";

import { expect, test, type Browser, type Locator, type Page } from "@playwright/test";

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

// A base32 key without padding, as the authenticator step shows it (issuer spec §5.3).
function decodeBase32(key: string): Buffer {
  const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567";
  let bits = 0;
  let value = 0;
  const bytes: number[] = [];
  for (const character of key.toUpperCase()) {
    const index = alphabet.indexOf(character);
    if (index < 0) throw new Error(`the key holds a character outside base32: ${character}`);
    value = (value << 5) | index;
    bits += 5;
    if (bits >= 8) {
      bytes.push((value >>> (bits - 8)) & 0xff);
      bits -= 8;
    }
  }
  return Buffer.from(bytes);
}

// The 30-second step of RFC 6238 that holds the current time.
function currentStep(): number {
  return Math.floor(Date.now() / 30_000);
}

// What an authenticator app shows for a step: RFC 6238 with HMAC-SHA-1 and 6 digits
// (issuer spec §5).
function oneTimeCode(key: string, step: number): string {
  const counter = Buffer.alloc(8);
  counter.writeBigUInt64BE(BigInt(step));
  const mac = createHmac("sha1", decodeBase32(key)).update(counter).digest();
  const offset = mac[mac.length - 1] & 0x0f;
  const number = mac.readUInt32BE(offset) & 0x7fffffff;
  return String(number % 1_000_000).padStart(6, "0");
}

// The invite page of web §9c with a password: the person chooses it, adds the
// authenticator app from the key on the page, and saves the recovery codes.
async function joinWithPassword(
  page: Page,
  name: string,
  password: string,
): Promise<{ key: string; enrolledStep: number }> {
  await page.getByRole("textbox", { name: "Name" }).fill(name);
  await page.getByRole("button", { name: "Use a password instead" }).click();

  await expect(page.getByRole("heading", { name: "Choose a password" })).toBeVisible();
  await page.getByLabel("Password", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Continue" }).click();

  // The person types the key into the app, so the code comes from the key on the page.
  await expect(page.getByRole("heading", { name: "Add an authenticator app" })).toBeVisible();
  await expect(page.getByText("Cannot scan it? Enter this key:")).toBeVisible();
  const shownKey = await page.getByText(/^[A-Z2-7]{4}(?:[\s-]?[A-Z2-7]{4}){7}$/).innerText();
  const key = shownKey.replace(/[\s-]/g, "");
  expect(key).toHaveLength(32);
  const enrolledStep = currentStep();
  await page
    .getByRole("textbox", { name: "Code", exact: true })
    .fill(oneTimeCode(key, enrolledStep));
  await page.getByRole("button", { name: "Continue" }).click();

  await expect(page.getByRole("heading", { name: "Save your recovery codes" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Copy codes" })).toBeVisible();
  await page.getByRole("button", { name: "I saved the codes" }).click();
  return { key, enrolledStep };
}

// A browser of its own, which outlives one test: the Administrator of the invite flow
// stays logged in for the projects flow.
async function newBrowserPage(browser: Browser): Promise<Page> {
  const context = await browser.newContext({ baseURL: test.info().project.use.baseURL });
  return context.newPage();
}

// The pages that create landscapes and landscape groups do not exist yet, so the
// Administrator calls the API with the session of their browser (web §11).
async function callAPI(page: Page, method: "GET" | "POST", path: string, data?: object) {
  const response = await page.request.fetch(`/api/v1alpha1/${path}`, { method, data });
  expect(response.ok(), `${method} ${path}: ${await response.text()}`).toBe(true);
  return response.json();
}

// A landscape group with the landscapes that its selector finds.
async function addLandscapeGroup(page: Page, name: string, landscapes: string[]): Promise<void> {
  const { organisations } = await callAPI(page, "GET", "members:myOrganisations");
  const organisation = `organisations/${organisations[0].id}`;
  const labels = { env: name };
  for (const landscape of landscapes) {
    await callAPI(page, "POST", `${organisation}/landscapes`, {
      landscape: { name: landscape, connectionMode: "CONNECTION_MODE_ONLINE", labels },
      requestId: randomUUID(),
    });
  }
  await callAPI(page, "POST", `${organisation}/landscapeGroups`, {
    landscapeGroup: { name, selector: labels },
    requestId: randomUUID(),
  });
}

// A ring as a screen reader reads it: its landscapes, its state, and its order (web §9m).
function ring(page: Page, description: string): Locator {
  return page
    .getByLabel(description, { exact: true })
    .or(page.getByText(description, { exact: true }))
    .first();
}

// React Aria hides the input of a radio or a checkbox, so a person clicks its visible label.
async function pick(within: Page | Locator, role: "radio" | "checkbox", name: string | RegExp) {
  const page = "page" in within ? within.page() : within;
  await within
    .locator("label")
    .filter({ has: page.getByRole(role, { name }) })
    .click();
}

// The second flow needs the superadmin of the first one, and the invite flow its link.
test.describe.configure({ mode: "serial" });

let setupLink: string;
let inviteLinkOfGrace: string;
let pageOfGrace: Page;
let pageOfAlan: Page;
let overviewURL: string;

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
  inviteLinkOfGrace =
    (await inviteLink.innerText()).match(/\S*\/invite#[A-Za-z0-9_-]{43}/)?.[0] ?? "";

  await chooseInUserMenu(page, "menuitem", "Log out");

  // The login page offers the passkey in the autofill at once (D-686). The virtual
  // authenticator answers that request without a person, so the login needs no button.
  await expect(organisations).toBeVisible();
  await expect(page.getByRole("table").getByText("Acme Bank")).toBeVisible();
});

test("the invited administrator chooses a password and an authenticator app, lands on the screen that creates the first project, and logs in again with password and code", async ({
  browser,
}) => {
  // A fresh browser: the session of the superadmin stays in the first flow.
  const page = await newBrowserPage(browser);
  pageOfGrace = page;
  await page.goto(inviteLinkOfGrace);
  await expect(page.getByRole("heading", { level: 1, name: "Join Acme Bank" })).toBeVisible();
  await expect(
    page.getByText("You become its administrator and log in with grace@acme.example."),
  ).toBeVisible();
  const password = "compiler cobol nanosecond wire";
  const { key, enrolledStep } = await joinWithPassword(page, "Grace Hopper", password);

  // The person is logged in from the moment the codes show (D-676). The organisation
  // holds no project yet, and an Administrator may create one (web §9d).
  const firstProject = page.getByRole("heading", {
    name: "Create the first project of Acme Bank",
  });
  await expect(firstProject).toBeVisible();
  await expect(page).toHaveURL("/acme-bank");

  await chooseInUserMenu(page, "menuitem", "Log out");
  await expect(page.getByRole("heading", { level: 1, name: "Log in" })).toBeVisible();

  await page.getByRole("textbox", { name: "E-mail address" }).fill("grace@acme.example");
  await page.getByRole("button", { name: "Continue" }).click();
  await page.getByLabel("Password", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Log in", exact: true }).click();

  // Each code works once, so the login takes the next step after the one of the setup.
  await expect(page.getByRole("heading", { name: "Enter your code" })).toBeVisible();
  const loginStep = Math.max(enrolledStep + 1, currentStep());
  await page.getByRole("textbox", { name: "Code", exact: true }).fill(oneTimeCode(key, loginStep));
  await page.getByRole("button", { name: "Log in", exact: true }).click();

  await expect(firstProject).toBeVisible();
  await expect(page).toHaveURL("/acme-bank");
});

test("an Administrator creates the first project and invites a Developer to it, who joins with a password and lands on the Applications page of that project", async ({
  browser,
}) => {
  const grace = pageOfGrace;
  // A fresh browser: the Developer stays logged in for the wizard flow.
  const page = await newBrowserPage(browser);
  pageOfAlan = page;
  const applicationsOfPayments = /\/acme-bank\/projects\/payments-[A-Za-z0-9]+\/applications$/;

  // The full screen of web §9d holds the form for name and description.
  await grace.getByRole("textbox", { name: "Name", exact: true }).fill("Payments");
  await grace.getByRole("textbox", { name: "Description" }).fill("Card payments of Acme Bank");
  await grace.getByRole("button", { name: "Create project" }).click();

  await expect(grace).toHaveURL(applicationsOfPayments);
  await expect(grace.getByText("No applications")).toBeVisible();
  const projectURL = new URL(grace.url()).pathname;

  // The project settings sit at the bottom of the sidebar, People among their sections (web §5d, §5e).
  await grace.getByRole("link", { name: "Project settings" }).click();
  await grace.getByRole("link", { name: "People", exact: true }).click();
  await grace.getByRole("button", { name: "Invite", exact: true }).click();

  // "Invite" on People opens the dialog with the scope of the project (web §9e).
  const dialog = grace.getByRole("dialog");
  await dialog.getByRole("textbox", { name: "E-mail address" }).fill("alan@acme.example");
  await dialog
    .getByRole("radio", { name: /^Developer/ })
    .or(dialog.getByRole("option", { name: /^Developer/ }))
    .first()
    .click();
  await dialog.getByRole("button", { name: "Invite", exact: true }).click();

  // The address has no account, so the invite answers with a link (D-796).
  await expect(
    grace.getByRole("heading", { name: "Send this link to alan@acme.example" }),
  ).toBeVisible();
  const linkText = grace.getByText(/\/invite#[A-Za-z0-9_-]{43}/);
  await expect(linkText).toBeVisible();
  const inviteLinkOfAlan =
    (await linkText.innerText()).match(/\S*\/invite#[A-Za-z0-9_-]{43}/)?.[0] ?? "";
  expect(inviteLinkOfAlan).not.toBe("");

  await page.goto(inviteLinkOfAlan);
  await expect(page.getByRole("heading", { level: 1, name: "Join Acme Bank" })).toBeVisible();
  await joinWithPassword(page, "Alan Turing", "enigma bombe turing machine");

  // The invite wrote the binding on the project, so the landing is that project (web §9c).
  await expect(page).toHaveURL(projectURL);
  await expect(page.getByText("No applications")).toBeVisible();

  // People of the project lists Alan with the role of the invite.
  await grace.reload();
  await expect(grace.getByRole("row", { name: /Alan Turing/ })).toContainText("Developer");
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
  // The autofill of the login page logs in with the new passkey (D-686).
  await expect(page.getByRole("heading", { level: 1, name: "Organisations" })).toBeVisible();
});

test("a Developer creates an application in the wizard, leaves and continues from the draft, and lands on the overview with both rings", async () => {
  await addLandscapeGroup(pageOfGrace, "staging", ["staging-eu", "staging-us"]);
  await addLandscapeGroup(pageOfGrace, "production", [
    "production-eu",
    "production-us",
    "production-ap",
  ]);

  const page = pageOfAlan;
  await page.reload();
  await page.getByRole("link", { name: "Add an application" }).click();

  await expect(page.getByRole("heading", { level: 1, name: "Name the application" })).toBeVisible();
  await page.getByRole("textbox", { name: "Name", exact: true }).fill("checkout-api");
  await page
    .getByRole("textbox", { name: "Description (optional)" })
    .fill("Card checkout for the EU shops");
  await page.getByRole("button", { name: "Continue" }).click();

  await expect(
    page.getByRole("heading", { level: 1, name: "Where Konfidence reads checkout-api" }),
  ).toBeVisible();
  await page
    .getByRole("textbox", { name: "Repository", exact: true })
    .fill("github.com/acme-bank/checkout-api");
  await pick(page.getByRole("radiogroup", { name: "Follows" }), "radio", "Branch");
  await page.getByRole("textbox", { name: "Branch", exact: true }).fill("main");
  await page.getByRole("textbox", { name: "Chart path" }).fill("deploy/chart");

  // The value of a select is part of its accessible name.
  const credential = page.getByRole("button", { name: /\bCredential\b/ });
  await credential.click();
  await page.getByRole("option", { name: "New credential" }).click();
  const newCredential = page.getByRole("group", { name: "New credential" });
  await pick(newCredential, "radio", /^Personal Access Token/);
  await newCredential.getByRole("textbox", { name: "Name", exact: true }).fill("acme-github");
  await newCredential.getByLabel("Token", { exact: true }).fill("read-only-token-of-acme-bank");
  await newCredential.getByRole("button", { name: "Create credential" }).click();
  await expect(newCredential).toBeHidden();
  await expect(credential).toContainText("acme-github · Personal Access Token");

  // Continue creates the repository, and the Developer leaves from the step after it.
  await page.getByRole("button", { name: "Continue" }).click();
  const landscapesStep = page.getByRole("heading", { level: 1, name: "Where checkout-api runs" });
  await expect(landscapesStep).toBeVisible();
  await page.getByRole("link", { name: "Applications", exact: true }).first().click();

  const draft = page.getByRole("row", { name: /checkout-api/ });
  await expect(draft).toContainText("Draft · step 3 of 5 · only you see it");
  await draft.getByRole("link", { name: "Continue" }).click();

  await expect(landscapesStep).toBeVisible();
  // Production first, so the stored order of the rings differs from the rollout order.
  await pick(page, "checkbox", "production");
  await pick(page, "checkbox", "staging");
  await expect(page.getByRole("status").filter({ hasText: "2 groups" })).toContainText(
    "5 landscapes",
  );
  await page.getByRole("button", { name: "Continue" }).click();

  // Each group has its own ring by now, and no ring waits for another one (D-939).
  await expect(
    page.getByRole("heading", { level: 1, name: "How a release of checkout-api rolls out" }),
  ).toBeVisible();
  await expect(
    page.getByRole("button", { name: "staging, 2 landscapes, never used, deploys first" }),
  ).toBeVisible();
  await page
    .getByRole("button", { name: "production, 3 landscapes, never used, deploys first" })
    .click();
  await page
    .getByRole("group", { name: "Ring production" })
    .getByRole("button", { name: /Deploys after/ })
    .click();
  await page.getByRole("option", { name: "staging" }).click();
  // A select with several values stays open after a choice.
  await page.keyboard.press("Escape");
  await expect(
    page.getByRole("button", {
      name: "production, 3 landscapes, never used, deploys after staging",
    }),
  ).toBeVisible();
  await page.getByRole("button", { name: "Continue" }).click();

  await expect(page.getByRole("heading", { level: 1, name: "Create checkout-api" })).toBeVisible();
  await expect(page.getByText("Card checkout for the EU shops")).toBeVisible();
  await expect(page.getByText(/github\.com\/acme-bank\/checkout-api/).first()).toBeVisible();
  // A step of the sidebar opens the rollout graph once more before the create.
  await page.getByRole("link", { name: "Rollout graph", exact: true }).click();
  await page.getByRole("button", { name: "Continue" }).click();
  await page.getByRole("button", { name: "Create application" }).click();

  await expect(
    page.getByRole("heading", { level: 1, name: "checkout-api", exact: true }),
  ).toBeVisible();
  await expect(page).toHaveURL(
    /\/acme-bank\/projects\/payments-[A-Za-z0-9]+\/applications\/checkout-api-[A-Za-z0-9]+$/,
  );
  overviewURL = page.url();
  const staging = ring(page, "staging, 2 landscapes, never used, deploys first");
  const production = ring(page, "production, 3 landscapes, never used, deploys after staging");
  await expect(staging).toBeVisible();
  await expect(production).toBeVisible();
  // A sighted person reads the order from left to right.
  const stagingBox = await staging.boundingBox();
  const productionBox = await production.boundingBox();
  expect(stagingBox, "staging has a box on the overview").not.toBeNull();
  expect(productionBox, "production has a box on the overview").not.toBeNull();
  expect(productionBox!.x, "production stands to the right of staging").toBeGreaterThanOrEqual(
    stagingBox!.x + stagingBox!.width,
  );

  // Back opens the page before the wizard, never a step of the finished one (web §9l.5).
  await page.goBack();
  await expect(page).toHaveURL(/\/applications$/);
  await page.goForward();
  await expect(page).toHaveURL(overviewURL);

  await page.getByRole("link", { name: "Applications", exact: true }).first().click();
  await expect(page.getByRole("row", { name: /checkout-api/ })).toHaveCount(1);
  await expect(page.getByRole("link", { name: "Add an application" })).toBeVisible();
  await expect(page.getByText(/Draft · step/)).toBeHidden();
});

test("a person opens an application on a phone and reads the rings as a list in rollout order, without scrolling sideways", async () => {
  const page = pageOfAlan;
  // The narrowest screen that every page supports (web §5b).
  await page.setViewportSize({ width: 320, height: 568 });
  await page.goto(overviewURL);

  await expect(
    page.getByRole("heading", { level: 1, name: "checkout-api", exact: true }),
  ).toBeVisible();
  const rings = page.getByRole("listitem").filter({ hasText: "never used" });
  await expect(rings).toHaveText([/^staging/, /^production[\s\S]*staging/]);

  const hiddenWidth = await page.evaluate(
    () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
  );
  expect(hiddenWidth).toBe(0);
});
