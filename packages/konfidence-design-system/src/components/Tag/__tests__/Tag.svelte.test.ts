import { commands, page, userEvent } from "vitest/browser";
import { afterEach, describe, expect, it, vi } from "vitest";
import { render } from "vitest-browser-svelte";
import TagFixture from "./TagFixture.svelte";
import TagVariantsFixture from "./TagVariantsFixture.svelte";
import * as Components from "../../index.js";
import type { TagColor } from "../types.js";
import "../../../styles/test.css";

describe("Tag", () => {
  it("exports one tag implementation without badge aliases", () => {
    expect(Components).toHaveProperty("Tag");
    expect(Components).not.toHaveProperty("Badge");
    expect(Components).not.toHaveProperty("StatusBadge");
  });
  afterEach(() => {
    document.documentElement.classList.remove("dark");
    delete document.documentElement.dataset.theme;
  });

  for (const theme of ["light", "dark"]) {
    for (const color of [
      "neutral",
      "red",
      "orange",
      "amber",
      "lime",
      "green",
      "teal",
      "cyan",
      "blue",
      "indigo",
      "violet",
      "pink",
      "slate",
    ] satisfies TagColor[]) {
      it(`uses the ${color} palette and inherited icon color in ${theme}`, async () => {
        document.documentElement.dataset.theme = "konfidence";
        document.documentElement.classList.toggle("dark", theme === "dark");
        await render(TagFixture, { color, icon: "accept" });
        const tag = page.getByText("Promotion").element().closest(".tag")!;
        const reference = document.createElement("span");
        reference.style.color =
          color === "neutral" ? "var(--text-secondary)" : `var(--tag-${color}-fg)`;
        reference.style.backgroundColor =
          color === "neutral" ? "var(--surface-sunken)" : `var(--tag-${color}-bg)`;
        reference.style.borderColor =
          color === "neutral" ? "var(--border-subtle)" : `var(--tag-${color}-bd)`;
        document.body.append(reference);
        try {
          const style = getComputedStyle(tag);
          expect(style.color).toBe(getComputedStyle(reference).color);
          expect(style.backgroundColor).toBe(getComputedStyle(reference).backgroundColor);
          expect(style.borderTopColor).toBe(getComputedStyle(reference).borderTopColor);
          expect(getComputedStyle(tag.querySelector("ui5-icon")!).color).toBe(style.color);
        } finally {
          reference.remove();
        }
      });
    }

    it(`renders the palette, sizes, metadata and interaction variants in ${theme}`, async () => {
      document.documentElement.dataset.theme = "konfidence";
      document.documentElement.classList.toggle("dark", theme === "dark");
      await page.viewport(720, 900);
      await render(TagVariantsFixture);
      await expect.element(page.getByRole("group", { name: "Tag variants" })).toMatchScreenshot();
    });
  }

  it("disables interaction transitions when reduced motion is requested", async () => {
    await commands.emulateMedia({ reducedMotion: "reduce" });
    await render(TagFixture, { interactive: true });
    const style = getComputedStyle(page.getByRole("button", { name: "Promotion" }).element());
    expect(style.transitionProperty).toBe("none");
  });

  it("changes the interactive surface on hover without applying a brightness filter", async () => {
    await render(TagFixture, { interactive: true });
    const button = page.getByRole("button", { name: "Promotion" });
    const background = getComputedStyle(button.element()).backgroundColor;
    await userEvent.hover(button);
    await expect
      .poll(() => getComputedStyle(button.element()).backgroundColor)
      .not.toBe(background);
    expect(getComputedStyle(button.element()).filter).toBe("none");
  });

  for (const forcedColors of ["none", "active"] as const) {
    for (const kind of ["button", "link"] as const) {
      it(`keeps keyboard focus visible on a ${kind} with forced colors ${forcedColors}`, async () => {
        await commands.emulateMedia({ forcedColors });
        await render(TagFixture, {
          href: kind === "link" ? "#promotions" : undefined,
          interactive: true,
        });
        const control = page.getByRole(kind, { name: "Promotion" });
        await userEvent.tab();
        await expect.element(control).toHaveFocus();
        const style = getComputedStyle(control.element());
        if (forcedColors === "active") {
          expect(style.outlineStyle).toBe("solid");
          expect(Number.parseFloat(style.outlineWidth)).toBeGreaterThanOrEqual(2);
        } else {
          expect(style.boxShadow).not.toBe("none");
        }
      });
    }
  }

  it("allows consumer width utilities and wraps long metadata inside the tag", async () => {
    const label = "Latest waiting promotion: a-very-long-unbroken-component-version";
    await render(TagFixture, { class: "max-w-48", label, wrap: true });
    const tag = page.getByText(label).element().closest(".tag")!;
    expect(getComputedStyle(tag).maxWidth).toBe("192px");
    expect(tag.getBoundingClientRect().height).toBeGreaterThan(24);
    expect(tag.scrollWidth).toBeLessThanOrEqual(Math.ceil(tag.getBoundingClientRect().width));
  });

  it("renders metadata as non-interactive text with no icon or empty icon slot", async () => {
    await render(TagFixture, { label: "US-30", mono: true });
    const el = page.getByText("US-30").element();
    expect(el.closest(".tag")?.tagName).toBe("SPAN");
    expect(el.closest(".tag")?.querySelector("ui5-icon")).toBeNull();
    expect(getComputedStyle(el.closest(".tag")!).fontFamily).toContain("Mono");
  });
  for (const [size, height, fontSize] of [
    ["xs", 20, 12],
    ["sm", 24, 12],
    ["md", 26.8, 12],
    ["lg", 31.5, 13],
  ] as const) {
    for (const shape of ["rounded", "pill"] as const) {
      for (const variant of ["filled", "subtle"] as const) {
        it(`keeps ${size} dimensions with ${shape} shape and ${variant} appearance`, async () => {
          await render(TagFixture, {
            color: "blue",
            icon: "accept",
            shape,
            showDot: true,
            size,
            variant,
          });
          const el = page.getByText("Promotion").element().closest(".tag")!;
          expect(el.getBoundingClientRect().height).toBeCloseTo(height, 1);
          expect(getComputedStyle(el).fontSize).toBe(`${fontSize}px`);
          expect(getComputedStyle(el).paddingLeft).toBe(getComputedStyle(el).paddingRight);
          expect(getComputedStyle(el).borderTopLeftRadius).toBe(shape === "pill" ? "999px" : "6px");
          expect(el.querySelector("ui5-icon")?.getAttribute("aria-hidden")).toBe("true");
          expect(el.querySelector(".dot")?.getAttribute("aria-hidden")).toBe("true");
        });
      }
    }
  }

  for (const shape of ["rounded", "pill"] as const) {
    for (const adornment of ["none", "icon", "dot", "both"]) {
      it(`centers medium ${shape} content with ${adornment} adornment`, async () => {
        await render(TagFixture, {
          color: "teal",
          icon: adornment === "icon" || adornment === "both" ? "accept" : undefined,
          shape,
          showDot: adornment === "dot" || adornment === "both",
          size: "md",
        });
        const tag = page.getByText("Promotion").element().closest(".tag")!;
        const label = tag.querySelector(".tag__label")!;
        const leading = tag.querySelector(".tag__dot, ui5-icon") ?? label;
        const tagBounds = tag.getBoundingClientRect();
        const contentCenter =
          (leading.getBoundingClientRect().left + label.getBoundingClientRect().right) / 2;
        expect(getComputedStyle(tag).paddingLeft).toBe(getComputedStyle(tag).paddingRight);
        expect(Math.abs(contentCenter - (tagBounds.left + tagBounds.right) / 2)).toBeLessThan(0.1);
      });
    }

    it(`centers ${shape} content when a consumer sets a fixed width`, async () => {
      await render(TagFixture, { class: "w-48", color: "teal", shape, size: "md" });
      const tag = page.getByText("Promotion").element().closest(".tag")!;
      const labelBounds = tag.querySelector(".tag__label")!.getBoundingClientRect();
      const tagBounds = tag.getBoundingClientRect();
      expect(
        Math.abs((labelBounds.left + labelBounds.right - tagBounds.left - tagBounds.right) / 2),
      ).toBeLessThan(0.1);
    });
  }

  it("allows consumer alignment utilities to override the centered default", async () => {
    await render(TagFixture, { class: "w-48 justify-start", size: "md" });
    const tag = page.getByText("Promotion").element().closest(".tag")!;
    expect(getComputedStyle(tag).justifyContent).toBe("flex-start");
  });

  it("does not change shape, size, dot visibility or interaction when a status is supplied", async () => {
    await render(TagFixture, { animated: true, status: "healthy" });
    const tag = page.getByText("Promotion").element().closest(".tag")!;
    expect(tag.tagName).toBe("SPAN");
    expect(tag.getBoundingClientRect().height).toBe(24);
    expect(tag.getAttribute("data-shape")).toBe("rounded");
    expect(tag.getAttribute("data-variant")).toBe("subtle");
    expect(tag.querySelector(".dot")).toBeNull();
  });

  for (const kind of ["button", "link"] as const) {
    it(`combines filled status styling, an icon and an animated dot on a native ${kind}`, async () => {
      const onclick = vi.fn();
      await render(TagFixture, {
        animated: true,
        color: "blue",
        href: kind === "link" ? "#promotions" : undefined,
        icon: "accept",
        interactive: true,
        onclick,
        shape: "pill",
        showDot: true,
        status: "error",
        variant: "filled",
      });
      const tag = page.getByRole(kind, { name: "Promotion" }).element();
      expect(tag.getAttribute("data-color")).toBe("blue");
      expect(tag.querySelector("ui5-icon")).not.toBeNull();
      expect(getComputedStyle(tag.querySelector(".dot")!).animationName).not.toBe("none");
      tag.dispatchEvent(new MouseEvent("click", { bubbles: true, cancelable: true }));
      expect(onclick).toHaveBeenCalledOnce();
    });
  }
  it("uses a native button with Enter and Space activation", async () => {
    const onclick = vi.fn();
    await render(TagFixture, { interactive: true, onclick });
    const button = page.getByRole("button", { name: "Promotion" });
    (button.element() as HTMLButtonElement).focus();
    await userEvent.keyboard("{Enter}");
    await userEvent.keyboard(" ");
    expect(onclick).toHaveBeenCalledTimes(2);
  });
  it("disables native buttons", async () => {
    const onclick = vi.fn();
    await render(TagFixture, { disabled: true, interactive: true, onclick });
    const button = page.getByRole("button", { name: "Promotion" });
    await expect.element(button).toBeDisabled();
    (button.element() as HTMLButtonElement).click();
    expect(onclick).not.toHaveBeenCalled();
  });
  it("disabled links remove navigation and suppress click callbacks", async () => {
    const onclick = vi.fn();
    await render(TagFixture, { disabled: true, href: "#promotions", onclick });
    const anchor = page.getByText("Promotion").element().closest("a")!;
    expect(anchor.hasAttribute("href")).toBe(false);
    expect(anchor.getAttribute("aria-disabled")).toBe("true");
    anchor.click();
    expect(onclick).not.toHaveBeenCalled();
  });
});
