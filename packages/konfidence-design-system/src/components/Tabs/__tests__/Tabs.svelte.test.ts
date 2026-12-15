import { page, userEvent } from "vitest/browser";
import { afterEach, describe, expect, it, vi } from "vitest";
import { render } from "vitest-browser-svelte";

import TabsFixture from "./TabsFixture.svelte";
import "../../../styles/test.css";

describe("<Tabs>", () => {
  it("exposes the selected tab and its labelled panel", async () => {
    await render(TabsFixture);
    const tablist = page.getByRole("tablist", { name: "Stage details" });
    await expect.element(tablist).toBeVisible();
    const overview = tablist.getByRole("tab", { name: "Overview" });
    await expect.element(overview).toHaveAttribute("aria-selected", "true");
    await expect
      .element(tablist.getByRole("tab", { name: "Vector" }))
      .toHaveAttribute("aria-selected", "false");

    const panel = page.getByRole("tabpanel", { name: "Overview" });
    await expect.element(panel).toHaveTextContent("Content for overview");
    await expect.element(overview).toHaveAttribute("aria-controls", panel.element().id);
  });

  it("mounts only the selected panel's content and controls only existing panels", async () => {
    await render(TabsFixture, { initialValue: "vector" });
    await expect.element(page.getByTestId("panel-content")).toHaveTextContent("Content for vector");
    expect(page.getByTestId("panel-content").elements()).toHaveLength(1);
    for (const tab of page.getByRole("tab").elements()) {
      const controls = tab.getAttribute("aria-controls");
      if (controls !== null) {
        expect(document.getElementById(controls)?.getAttribute("role")).toBe("tabpanel");
      }
    }
  });

  it("reports a clicked tab and shows its panel once the value changes", async () => {
    const onValueChange = vi.fn();
    await render(TabsFixture, { onValueChange });
    await page.getByRole("tab", { name: "Artifacts" }).click();

    expect(onValueChange).toHaveBeenCalledExactlyOnceWith("artifacts");
    await expect
      .element(page.getByRole("tab", { name: "Artifacts" }))
      .toHaveAttribute("aria-selected", "true");
    await expect
      .element(page.getByRole("tabpanel", { name: "Artifacts" }))
      .toHaveTextContent("Content for artifacts");
  });

  it("keeps only the selected tab in the Tab sequence", async () => {
    await render(TabsFixture, { initialValue: "vector" });
    await userEvent.tab();
    await expect.element(page.getByRole("tab", { name: "Vector" })).toHaveFocus();
    await userEvent.tab();
    await expect.element(page.getByRole("tabpanel")).toHaveFocus();
  });

  it("moves focus and selection with the arrow keys, wrapping at both ends", async () => {
    await render(TabsFixture);
    (page.getByRole("tab", { name: "Overview" }).element() as HTMLElement).focus();

    await userEvent.keyboard("{ArrowRight}");
    const vector = page.getByRole("tab", { name: "Vector" });
    await expect.element(vector).toHaveFocus();
    await expect.element(vector).toHaveAttribute("aria-selected", "true");
    await expect.element(vector).toHaveAttribute("tabindex", "0");

    await userEvent.keyboard("{ArrowRight}");
    await expect.element(page.getByRole("tab", { name: "Artifacts" })).toHaveFocus();
    await userEvent.keyboard("{ArrowRight}");
    await expect.element(page.getByRole("tab", { name: "Overview" })).toHaveFocus();

    await userEvent.keyboard("{ArrowLeft}");
    const artifacts = page.getByRole("tab", { name: "Artifacts" });
    await expect.element(artifacts).toHaveFocus();
    await expect.element(page.getByRole("tabpanel", { name: "Artifacts" })).toBeVisible();
  });

  it("jumps to the first and last tab with Home and End", async () => {
    const onValueChange = vi.fn();
    await render(TabsFixture, { initialValue: "vector", onValueChange });
    (page.getByRole("tab", { name: "Vector" }).element() as HTMLElement).focus();

    await userEvent.keyboard("{End}");
    await expect.element(page.getByRole("tab", { name: "Artifacts" })).toHaveFocus();
    await userEvent.keyboard("{Home}");
    await expect.element(page.getByRole("tab", { name: "Overview" })).toHaveFocus();
    await vi.waitFor(() => expect(onValueChange.mock.calls).toEqual([["artifacts"], ["overview"]]));
  });

  it("scrolls horizontally instead of wrapping when the tabs do not fit", async () => {
    const items = ["Overview", "Vector", "Artifacts", "Toggles", "Promotions", "Tasks"].map(
      (label) => ({ label, value: label.toLowerCase() }),
    );
    await render(TabsFixture, { items, width: "200px" });
    const tablist = page.getByRole("tablist").element() as HTMLElement;
    expect(tablist.scrollWidth).toBeGreaterThan(tablist.clientWidth);
    expect(tablist.getBoundingClientRect().width).toBe(200);
    const tops = [...tablist.querySelectorAll('[role="tab"]')].map(
      (tab) => tab.getBoundingClientRect().top,
    );
    expect(new Set(tops).size).toBe(1);

    (page.getByRole("tab", { name: "Overview" }).element() as HTMLElement).focus();
    await userEvent.keyboard("{End}");
    await vi.waitFor(() => expect(tablist.scrollLeft).toBeGreaterThan(0));
  });

  describe("mode screenshots", () => {
    afterEach(() => {
      document.documentElement.removeAttribute("data-theme");
      document.documentElement.classList.remove("dark");
    });

    for (const mode of ["light", "dark"]) {
      it(`renders the tab bar in ${mode} mode`, async () => {
        await page.viewport(480, 240);
        document.documentElement.setAttribute("data-theme", "konfidence");
        document.documentElement.classList.toggle("dark", mode === "dark");
        await render(TabsFixture, { initialValue: "vector", width: "360px" });
        await expect.element(page.getByTestId("fixture-root")).toMatchScreenshot();
      });
    }
  });
});
