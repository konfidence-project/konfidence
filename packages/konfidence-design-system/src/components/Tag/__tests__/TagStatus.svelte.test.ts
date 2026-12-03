import { commands, page } from "vitest/browser";
import { afterEach, describe, expect, it } from "vitest";
import { render } from "vitest-browser-svelte";
import type { ComponentProps } from "svelte";
import TagFixture from "./TagFixture.svelte";
import TagStateVariantsFixture from "./TagStateVariantsFixture.svelte";
import "../../../styles/test.css";

const renderStatusTag = (props: ComponentProps<typeof TagFixture>) =>
  render(TagFixture, {
    label: "State",
    shape: "pill",
    showDot: true,
    size: "md",
    variant: "filled",
    ...props,
  });

describe("Tag status presentations", () => {
  afterEach(() => {
    document.documentElement.classList.remove("dark");
    delete document.documentElement.dataset.theme;
  });

  for (const theme of ["light", "dark"]) {
    for (const [color, tokens] of [
      ["neutral", "status-queued"],
      ["red", "status-error"],
      ["orange", "status-degraded"],
      ["amber", "status-warning"],
      ["lime", "badge-lime"],
      ["green", "status-healthy"],
      ["teal", "badge-teal"],
      ["cyan", "badge-cyan"],
      ["blue", "status-deploying"],
      ["indigo", "badge-indigo"],
      ["violet", "status-promoting"],
      ["pink", "badge-pink"],
      ["slate", "status-superseded"],
    ] as const) {
      it(`preserves the original filled ${color} palette in ${theme}`, async () => {
        document.documentElement.dataset.theme = "konfidence";
        document.documentElement.classList.toggle("dark", theme === "dark");
        await renderStatusTag({ color, showDot: false });
        const badge = page.getByText("State").element().closest(".tag")!;
        const reference = document.createElement("span");
        reference.style.color = `var(--${tokens}-fg)`;
        reference.style.backgroundColor = `var(--${tokens}-bg)`;
        document.body.append(reference);
        try {
          expect(getComputedStyle(badge).color).toBe(getComputedStyle(reference).color);
          expect(getComputedStyle(badge).backgroundColor).toBe(
            getComputedStyle(reference).backgroundColor,
          );
          expect(getComputedStyle(badge).borderTopColor).toBe("rgba(0, 0, 0, 0)");
          expect(badge.querySelector(".dot")).toBeNull();
        } finally {
          reference.remove();
        }
      });
    }

    for (const [status, color] of [
      ["healthy", "green"],
      ["warning", "amber"],
      ["degraded", "orange"],
      ["error", "red"],
      ["promoting", "violet"],
      ["deploying", "blue"],
      ["queued", "neutral"],
      ["waiting", "neutral"],
      ["ready", "violet"],
      ["blocked", "amber"],
      ["active", "blue"],
      ["succeeded", "green"],
      ["failed", "red"],
      ["rejected", "red"],
      ["superseded", "slate"],
    ]) {
      it(`uses the subtle ${color} palette for ${status} in ${theme}`, async () => {
        document.documentElement.dataset.theme = "konfidence";
        document.documentElement.classList.toggle("dark", theme === "dark");
        await renderStatusTag({ status, variant: "subtle" });
        const badge = page.getByText("State").element().closest(".tag")!;
        const reference = document.createElement("span");
        reference.style.color =
          color === "neutral" ? "var(--text-secondary)" : `var(--tag-${color}-fg)`;
        reference.style.backgroundColor =
          color === "neutral" ? "var(--surface-sunken)" : `var(--tag-${color}-bg)`;
        reference.style.borderColor =
          color === "neutral" ? "var(--border-subtle)" : `var(--tag-${color}-bd)`;
        document.body.append(reference);
        try {
          const style = getComputedStyle(badge);
          expect(style.color).toBe(getComputedStyle(reference).color);
          expect(style.backgroundColor).toBe(getComputedStyle(reference).backgroundColor);
          expect(style.borderTopColor).toBe(getComputedStyle(reference).borderTopColor);
          expect(getComputedStyle(badge.querySelector(".dot")!).backgroundColor).toBe(style.color);
        } finally {
          reference.remove();
        }
      });
    }

    for (const variant of ["filled", "subtle"] as const) {
      it(`lets an explicit color override the state and dot in ${theme} ${variant}`, async () => {
        document.documentElement.dataset.theme = "konfidence";
        document.documentElement.classList.toggle("dark", theme === "dark");
        await renderStatusTag({ color: "blue", status: "error", variant });
        const badge = page.getByText("State").element().closest(".tag")!;
        const reference = document.createElement("span");
        const tokens = variant === "filled" ? "status-deploying" : "tag-blue";
        reference.style.color = `var(--${tokens}-fg)`;
        reference.style.backgroundColor = `var(--${tokens}-bg)`;
        document.body.append(reference);
        try {
          expect(getComputedStyle(badge).color).toBe(getComputedStyle(reference).color);
          expect(getComputedStyle(badge).backgroundColor).toBe(
            getComputedStyle(reference).backgroundColor,
          );
          reference.style.backgroundColor =
            variant === "filled" ? "var(--status-deploying-solid)" : `var(--${tokens}-fg)`;
          expect(getComputedStyle(badge.querySelector(".dot")!).backgroundColor).toBe(
            getComputedStyle(reference).backgroundColor,
          );
        } finally {
          reference.remove();
        }
      });
    }

    it(`renders all palette, size and appearance variants in ${theme}`, async () => {
      document.documentElement.dataset.theme = "konfidence";
      document.documentElement.classList.toggle("dark", theme === "dark");
      await page.viewport(720, 900);
      await render(TagStateVariantsFixture);
      await expect
        .element(page.getByRole("group", { name: "Tag state variants" }))
        .toMatchScreenshot();
    });
  }

  it("keeps unknown default states unstyled and inherits the surrounding text color", async () => {
    await renderStatusTag({ status: "rolling-out" });
    const badge = page.getByText("State").element().closest(".tag")!;
    expect(getComputedStyle(badge).color).toBe(getComputedStyle(badge.parentElement!).color);
    expect(getComputedStyle(badge).backgroundColor).toBe("rgba(0, 0, 0, 0)");
    expect(getComputedStyle(badge.querySelector(".dot")!).backgroundColor).toBe("rgba(0, 0, 0, 0)");
  });

  it("stops the dot pulse when reduced motion is requested", async () => {
    await commands.emulateMedia({ reducedMotion: "reduce" });
    await renderStatusTag({ animated: true, status: "waiting" });
    const dot = page.getByText("State").element().closest(".tag")!.querySelector(".dot")!;
    expect(getComputedStyle(dot).animationName).toBe("none");
  });

  for (const variant of ["filled", "subtle"] as const) {
    it(`supports an animated dot in the large ${variant} tag`, async () => {
      await renderStatusTag({ animated: true, size: "lg", status: "healthy", variant });
      const badge = page.getByText("State").element().closest(".tag")!;
      const dot = badge.querySelector(".dot")!;
      expect(getComputedStyle(badge).fontSize).toBe("13px");
      expect(badge.getBoundingClientRect().height).toBeCloseTo(31.5, 1);
      expect(getComputedStyle(dot).animationName).not.toBe("none");
      expect(dot.getBoundingClientRect().width).toBe(8);
    });
  }

  it("keeps In Progress static unless animation is requested", async () => {
    await renderStatusTag({ status: "active" });
    const dot = page.getByText("State").element().closest(".tag")!.querySelector(".dot")!;
    expect(getComputedStyle(dot).animationName).toBe("none");
  });
  it("can animate a non-active state", async () => {
    await renderStatusTag({ animated: true, status: "waiting" });
    const dot = page.getByText("State").element().closest(".tag")!.querySelector(".dot")!;
    expect(getComputedStyle(dot).animationName).not.toBe("none");
    expect(dot.getAttribute("aria-hidden")).toBe("true");
  });
  it("omits the dot even when animation is requested", async () => {
    await renderStatusTag({ animated: true, showDot: false });
    expect(page.getByText("State").element().closest(".tag")!.querySelector(".dot")).toBeNull();
  });
  it("offers a subtle colored border without a dot", async () => {
    await renderStatusTag({ showDot: false, status: "healthy", variant: "subtle" });
    const el = page.getByText("State").element().closest(".tag")!;
    expect(getComputedStyle(el).borderTopColor).not.toBe("rgba(0, 0, 0, 0)");
    expect(el.querySelector(".dot")).toBeNull();
  });
  for (const status of [
    "waiting",
    "ready",
    "blocked",
    "active",
    "succeeded",
    "failed",
    "rejected",
    "superseded",
  ]) {
    it(`renders a visible tone for ${status}`, async () => {
      await renderStatusTag({ status });
      const el = page.getByText("State").element().closest(".tag")!;
      expect(getComputedStyle(el).backgroundColor).not.toBe("rgba(0, 0, 0, 0)");
    });
  }

  for (const mode of ["light", "dark"]) {
    for (const status of [
      "healthy",
      "warning",
      "degraded",
      "error",
      "promoting",
      "deploying",
      "queued",
      "rolling-out",
    ]) {
      for (const showDot of [true, false]) {
        it(`retains the ${mode} ${status} presentation ${showDot ? "with" : "without"} a dot`, async () => {
          await page.viewport(320, 240);
          document.documentElement.dataset.theme = "konfidence";
          document.documentElement.classList.toggle("dark", mode === "dark");
          await renderStatusTag({ label: status, showDot, status });
          const tag = page.getByText(status).element().closest<HTMLElement>(".tag")!;
          expect(tag.getAttribute("data-status")).toBe(status);
          await expect.element(tag).toMatchScreenshot();
        });
      }
    }
  }

  for (const status of ["constructor", "__proto__"]) {
    it(`treats the unmapped status ${status} as unknown`, async () => {
      await renderStatusTag({ status });
      const tag = page.getByText("State").element().closest(".tag")!;
      expect(getComputedStyle(tag).backgroundColor).toBe("rgba(0, 0, 0, 0)");
      expect(tag.getAttribute("data-status")).toBe(status);
    });
  }
});
