import { readFileSync } from "node:fs";
import { join } from "node:path";
import { i18n } from "@lingui/core";
import { I18nProvider } from "@lingui/react";
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { messages } from "../locales/en/messages.po";
import { AppShell } from "./AppShell";

// React only flushes act() in an environment that declares it.
(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

i18n.load("en", messages);
i18n.activate("en");

const webRoot = join(import.meta.dirname, "../..");

let root: Root | undefined;

function openShell(): void {
  const container = document.createElement("div");
  document.body.append(container);
  act(() => {
    root = createRoot(container);
    root.render(
      <I18nProvider i18n={i18n}>
        <AppShell
          navigation={{
            deliver: [{ label: "Applications", href: "/acme/applications" }],
            observe: [],
            insight: [],
            settings: { label: "Settings", href: "/acme/settings" },
          }}
          currentHref="/acme/applications"
          breadcrumbs={[{ label: "Acme", href: "/acme" }, { label: "Applications" }]}
          person={{ name: "Ada Lovelace" }}
          organisations={[{ name: "Acme", href: "/acme", isCurrent: true }]}
          onLogout={() => {}}
        >
          <p>checkout-api</p>
        </AppShell>
      </I18nProvider>,
    );
  });
}

function closeShell(): void {
  act(() => root?.unmount());
  root = undefined;
  document.body.innerHTML = "";
}

// A reload drops the document and keeps the storage. Before the first paint, a browser runs
// only the blocking scripts in the head of index.html, so nothing else may set the theme here.
function reloadUntilFirstPaint(): void {
  closeShell();
  document.documentElement.removeAttribute("data-theme");

  const html = readFileSync(join(webRoot, "index.html"), "utf8");
  const page = new DOMParser().parseFromString(html, "text/html");
  const blocking = page.head.querySelectorAll(
    'script[src]:not([type="module"]):not([async]):not([defer])',
  );
  for (const script of blocking) {
    const source = readFileSync(join(webRoot, "public", script.getAttribute("src") ?? ""), "utf8");
    // Indirect eval runs the source in the global scope, as a classic script does.
    (0, eval)(source);
  }
}

// jsdom computes no theme colours. The attribute decides them, and without it the page
// follows the system (web spec §5a).
function forcedTheme(): string | null {
  return document.documentElement.getAttribute("data-theme");
}

async function eventually(check: () => void, timeoutMs = 3000): Promise<void> {
  const deadline = Date.now() + timeoutMs;
  for (;;) {
    try {
      check();
      return;
    } catch (err) {
      if (Date.now() > deadline) throw err;
    }
    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 10));
    });
  }
}

function accessibleName(element: HTMLElement): string {
  const label = element.getAttribute("aria-label");
  const labelledBy = element.getAttribute("aria-labelledby");
  if (labelledBy) {
    return labelledBy
      .split(/\s+/)
      .map((id) => document.getElementById(id))
      .map((part) => (part === element && label ? label : (part?.textContent ?? "")))
      .join(" ")
      .trim();
  }
  return (label ?? element.textContent ?? "").trim();
}

function byRole(selector: string, name: string): HTMLElement {
  const found = Array.from(document.querySelectorAll<HTMLElement>(selector)).find(
    (candidate) => accessibleName(candidate) === name,
  );
  if (!found) throw new Error(`nothing named ${name} matches ${selector}`);
  return found;
}

async function pickTheme(name: "System" | "Light" | "Dark"): Promise<void> {
  act(() => byRole('button, [role="button"]', "User menu").click());
  await eventually(() => byRole('[role="menuitemradio"]', name));
  act(() => byRole('[role="menuitemradio"]', name).click());
}

function forgetThemeChoice(): void {
  localStorage.clear();
  document.documentElement.removeAttribute("data-theme");
}

describe("the theme choice in the user menu", () => {
  beforeEach(forgetThemeChoice);

  afterEach(() => {
    closeShell();
    forgetThemeChoice();
  });

  it("keeps the page dark from its first paint for a person who picks the dark theme and reloads", async () => {
    openShell();
    await pickTheme("Dark");
    await eventually(() => expect(forcedTheme()).toBe("dark"));

    reloadUntilFirstPaint();

    expect(forcedTheme()).toBe("dark");
  });

  it("follows the system again for a person who goes back from the dark theme to the theme of the system and reloads", async () => {
    openShell();
    await pickTheme("Dark");
    await eventually(() => expect(forcedTheme()).toBe("dark"));
    await eventually(() => expect(document.querySelector('[role="menu"]')).toBeNull());

    await pickTheme("System");
    await eventually(() => expect(forcedTheme()).toBeNull());
    reloadUntilFirstPaint();

    expect(forcedTheme()).toBeNull();
  });
});
