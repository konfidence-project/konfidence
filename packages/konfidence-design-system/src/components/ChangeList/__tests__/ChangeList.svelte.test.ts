import { page } from "vitest/browser";
import { afterEach, describe, expect, it } from "vitest";
import { render } from "vitest-browser-svelte";
import ChangeList from "../ChangeList.svelte";
import ChangeListFixture from "./ChangeListFixture.svelte";
import CustomValues from "./CustomValues.svelte";
import type { ChangeState } from "../types.js";
import "../../../styles/test.css";

describe("ChangeList", () => {
  it("leaves two pixels of vertical space between consecutive change rows", async () => {
    await render(ChangeList, {
      items: [
        { id: "first", name: "first", newValue: true, state: "added" },
        { id: "second", name: "second", oldValue: false, state: "removed" },
      ],
    });
    const rows = page.getByRole("listitem");
    const first = rows.nth(0).element().getBoundingClientRect();
    const second = rows.nth(1).element().getBoundingClientRect();
    expect(second.top - first.bottom).toBe(2);
  });
  it("shows added and removed toggle values without transition arrows", async () => {
    await render(ChangeList, {
      items: [
        { id: "added", name: "new-toggle", newValue: false, state: "added" },
        { id: "removed", name: "old-toggle", oldValue: true, state: "removed" },
      ],
    });
    const rows = page.getByRole("listitem");
    await expect.element(rows.nth(0)).toHaveTextContent("Added new-toggle New value: Off");
    await expect.element(rows.nth(1)).toHaveTextContent("Removed old-toggle Previous value: On");
  });
  it("supports consumer value renderers while retaining applicable side labels", async () => {
    await render(CustomValues);
    await expect.element(page.getByRole("button", { name: "added new" })).toBeInTheDocument();
    await expect.element(page.getByRole("button", { name: "removed old" })).toBeInTheDocument();
    await expect.element(page.getByRole("button", { name: "added old" })).not.toBeInTheDocument();
    await expect.element(page.getByRole("button", { name: "removed new" })).not.toBeInTheDocument();
    await expect
      .element(page.getByRole("listitem").nth(0))
      .toHaveTextContent("Added added New value: full new");
  });
  it("renders only applicable values for Added and Removed", async () => {
    await render(ChangeList, {
      items: [
        { id: "a", name: "added", newValue: "1.0", oldValue: "ignore-old", state: "added" },
        { id: "r", name: "removed", newValue: "ignore-new", oldValue: "0.9", state: "removed" },
      ],
    });
    await expect.element(page.getByRole("list", { name: "Changes" })).toBeInTheDocument();
    await expect.element(page.getByText("New value: 1.0")).toBeInTheDocument();
    await expect.element(page.getByText("Previous value: 0.9")).toBeInTheDocument();
    await expect.element(page.getByText("ignore-old")).not.toBeInTheDocument();
    await expect.element(page.getByText("ignore-new")).not.toBeInTheDocument();
    for (const index of [0, 1]) {
      expect(
        page
          .getByRole("listitem")
          .nth(index)
          .element()
          .querySelectorAll('ui5-icon[name="arrow-right"]'),
      ).toHaveLength(0);
    }
  });

  it("preserves false and renders read-only toggle transitions", async () => {
    await render(ChangeList, {
      items: [
        {
          id: "e",
          name: "search",
          newValue: true,
          oldValue: false,
          state: "changed",
        },
        {
          id: "d",
          name: "checkout",
          newValue: false,
          oldValue: true,
          state: "changed",
        },
      ],
    });
    const rows = page.getByRole("listitem");
    await expect
      .element(rows.nth(0))
      .toHaveTextContent("Changed search Previous value: Off New value: On");
    await expect
      .element(rows.nth(1))
      .toHaveTextContent("Changed checkout Previous value: On New value: Off");
    for (const index of [0, 1]) {
      expect(
        rows.nth(index).element().querySelectorAll('ui5-icon[name="arrow-right"]'),
      ).toHaveLength(1);
    }
    await expect.element(page.getByRole("switch")).not.toBeInTheDocument();
  });

  it.each([320, 520])("keeps toggle arrows legible and centered at %ipx", async (width) => {
    const screen = await render(ChangeList, {
      items: [
        { id: "on", name: "search", newValue: true, oldValue: false, state: "changed" },
        { id: "off", name: "checkout", newValue: false, oldValue: true, state: "changed" },
      ],
    });
    screen.container.style.width = `${width}px`;
    const rows = page.getByRole("listitem");
    for (const index of [0, 1]) {
      const row = rows.nth(index);
      const arrow = row.element().querySelector<HTMLElement>('[aria-hidden="true"]')!;
      const arrowBounds = arrow.getBoundingClientRect();
      expect(arrowBounds.width).toBeGreaterThanOrEqual(12);
      expect(arrowBounds.height).toBeGreaterThanOrEqual(12);
      for (const label of ["On", "Off"]) {
        const pillBounds = row.getByText(label, { exact: true }).element().getBoundingClientRect();
        const centerOffset =
          arrowBounds.top + arrowBounds.height / 2 - (pillBounds.top + pillBounds.height / 2);
        expect(Math.abs(centerOffset)).toBeLessThanOrEqual(1);
      }
    }
  });

  it("omits the value area when values are absent and labels consecutive groups once", async () => {
    const screen = await render(ChangeList, {
      items: [
        { group: "Artifacts", id: "a", name: "first", state: "added" },
        { group: "Artifacts", id: "b", name: "second", state: "changed" },
        { group: "Toggles", id: "c", name: "third", state: "removed" },
      ],
    });
    expect(screen.container.querySelectorAll(".change-val")).toHaveLength(0);
    expect(screen.container.querySelectorAll('ui5-icon[name="arrow-right"]')).toHaveLength(0);
    expect(screen.container.querySelectorAll(".change-group-label")).toHaveLength(2);
    await expect.element(page.getByText("Artifacts", { exact: true })).toBeInTheDocument();
  });

  it("replaces the list with the consumer's inline empty hint", async () => {
    await render(ChangeList, { emptyLabel: "No feature toggle changes.", items: [] });
    await expect.element(page.getByText("No feature toggle changes.")).toBeInTheDocument();
    await expect.element(page.getByRole("list")).not.toBeInTheDocument();
  });

  it("preserves empty strings and partial Changed values", async () => {
    await render(ChangeList, {
      items: [
        { id: "empty", name: "empty value", newValue: "", oldValue: "previous", state: "changed" },
        { id: "old", name: "previous only", oldValue: false, state: "changed" },
        { id: "new", name: "new only", newValue: false, state: "changed" },
        {
          id: "empty-old",
          name: "empty previous value",
          newValue: false,
          oldValue: "",
          state: "changed",
        },
      ],
    });
    const rows = page.getByRole("listitem");
    await expect
      .element(rows.nth(0))
      .toHaveTextContent("Changed empty value Previous value: previous New value:");
    await expect.element(rows.nth(1).getByText("Previous value: Off")).toBeInTheDocument();
    await expect.element(rows.nth(1).getByText("New value:")).not.toBeInTheDocument();
    await expect.element(rows.nth(2).getByText("New value: Off")).toBeInTheDocument();
    await expect.element(rows.nth(2).getByText("Previous value:")).not.toBeInTheDocument();
    await expect
      .element(rows.nth(3))
      .toHaveTextContent("Changed empty previous value Previous value: New value: Off");
    for (const [index, arrowCount] of [1, 0, 0, 1].entries()) {
      expect(
        rows.nth(index).element().querySelectorAll('ui5-icon[name="arrow-right"]'),
      ).toHaveLength(arrowCount);
    }
  });

  it("uses consumer status tokens for row markers and labels", async () => {
    const states: ChangeState[] = ["added", "changed", "removed"];
    const screen = await render(ChangeList, {
      items: states.map((state) => ({ id: state, name: state, state })),
    });
    const tones = ["healthy", "warning", "error"];
    for (const [index, tone] of tones.entries()) {
      const foreground = `rgb(${20 + index}, 40, 60)`;
      const background = `rgb(${220 + index}, 230, 240)`;
      const solid = `rgb(${80 + index}, 100, 120)`;
      screen.container.style.setProperty(`--status-${tone}-fg`, foreground);
      screen.container.style.setProperty(`--status-${tone}-bg`, background);
      screen.container.style.setProperty(`--status-${tone}-solid`, solid);
      const row = page
        .getByRole("listitem")
        .nth(index)
        .element()
        .querySelector<HTMLElement>(".change-row")!;
      const badge = row.querySelector<HTMLElement>(".change-badge")!;
      expect(getComputedStyle(row).borderLeftColor).toBe(solid);
      expect(getComputedStyle(badge).color).toBe(foreground);
      expect(getComputedStyle(badge).backgroundColor).toBe(background);
    }
  });

  describe("reference screenshots", () => {
    afterEach(() => {
      document.documentElement.removeAttribute("data-theme");
      document.documentElement.classList.remove("dark");
    });
    for (const mode of ["light", "dark"]) {
      for (const width of [320, 520]) {
        it(`renders ${mode} at ${width}px without overflow`, async () => {
          await page.viewport(760, 800);
          document.documentElement.setAttribute("data-theme", "konfidence");
          document.documentElement.classList.toggle("dark", mode === "dark");
          const screen = await render(ChangeListFixture, { width });
          const fixture = screen.container.querySelector<HTMLElement>(".change-list-fixture")!;
          expect(fixture.scrollWidth).toBe(fixture.clientWidth);
          for (const row of fixture.querySelectorAll<HTMLElement>(".change-row")) {
            expect(row.scrollWidth).toBe(row.clientWidth);
          }
          const firstRow = fixture.querySelector<HTMLElement>(".change-row")!;
          const name = firstRow.querySelector<HTMLElement>(".change-name")!.getBoundingClientRect();
          const value = firstRow.querySelector<HTMLElement>(".change-val")!.getBoundingClientRect();
          if (width === 320) {
            expect(value.top).toBeGreaterThanOrEqual(name.bottom);
          } else {
            expect(value.left).toBeGreaterThanOrEqual(name.right);
            expect(value.top).toBeLessThan(name.bottom);
          }
          await expect
            .element(page.getByText("international-payment-reconciliation-service"))
            .toHaveAttribute("title", "international-payment-reconciliation-service");
          await expect.element(fixture).toMatchScreenshot();
        });
      }
    }
  });
});
