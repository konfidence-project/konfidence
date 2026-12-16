import { page } from "vitest/browser";
import { afterEach, describe, expect, it } from "vitest";
import { render } from "vitest-browser-svelte";

import StatusBadgeFixture from "./StatusBadgeFixture.svelte";
import "../../../styles/test.css";

// Statuses with entries in StatusBadge's static utility-class map.
// The public API still accepts any string supplied by the caller.
const STYLED_STATUSES = [
  "healthy",
  "warning",
  "degraded",
  "error",
  "promoting",
  "deploying",
  "queued",
] as const;

describe("<StatusBadge>", () => {
  for (const status of STYLED_STATUSES) {
    it(`maps status ${status} to class .badge--${status}`, async () => {
      await render(StatusBadgeFixture, { label: status, status });
      const el = page.getByText(status);
      await expect.element(el).toHaveClass("badge");
      await expect.element(el).toHaveClass(`badge--${status}`);
      await expect.element(el).toHaveAttribute("data-status", status);
    });
  }

  it("passes an unknown status through to the class list and data attribute", async () => {
    // Unknown-to-map statuses stay renderable; StatusBadge does not validate them.
    await render(StatusBadgeFixture, { label: "Rolling out", status: "rolling-out" });
    const el = page.getByText("Rolling out");
    await expect.element(el).toHaveClass("badge");
    await expect.element(el).toHaveClass("badge--rolling-out");
    await expect.element(el).toHaveAttribute("data-status", "rolling-out");
  });

  it.each(["light", "dark"])("renders an explicitly neutral tone in %s mode", async (mode) => {
    document.documentElement.setAttribute("data-theme", "konfidence");
    document.documentElement.classList.toggle("dark", mode === "dark");
    try {
      await render(StatusBadgeFixture, { label: "Superseded", status: "neutral" });
      const badge = page.getByText("Superseded");
      await expect.element(badge).toHaveAttribute("data-status", "neutral");
      await expect.element(badge).toHaveClass("text-content-secondary", "bg-surface-sunken");
    } finally {
      document.documentElement.removeAttribute("data-theme");
      document.documentElement.classList.remove("dark");
    }
  });

  it("renders the visible label (auditability rule)", async () => {
    await render(StatusBadgeFixture, { label: "Healthy", status: "healthy" });
    await expect.element(page.getByText("Healthy")).toBeInTheDocument();
  });

  it("hides the leading dot when showDot=false", async () => {
    await render(StatusBadgeFixture, { label: "Healthy", showDot: false, status: "healthy" });
    const el = page.getByText("Healthy");
    const dots = (el.element() as HTMLElement).querySelectorAll(".dot");
    expect(dots.length).toBe(0);
  });

  describe("variant screenshots", () => {
    afterEach(() => {
      document.documentElement.removeAttribute("data-theme");
      document.documentElement.classList.remove("dark");
    });

    for (const mode of ["light", "dark"]) {
      for (const status of [...STYLED_STATUSES, "rolling-out"]) {
        for (const showDot of [true, false]) {
          it(`renders ${mode} ${status} ${showDot ? "with" : "without"} dot`, async () => {
            await page.viewport(320, 240);
            document.documentElement.setAttribute("data-theme", "konfidence");
            document.documentElement.classList.toggle("dark", mode === "dark");
            await render(StatusBadgeFixture, { label: status, showDot, status });
            await expect.element(page.getByText(status)).toMatchScreenshot();
          });
        }
      }
    }
  });
});
