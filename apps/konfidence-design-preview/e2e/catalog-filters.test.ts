import { expect, test } from "@playwright/test";

test("status legend filters default to implemented and support either, both and neither", async ({
  page,
}) => {
  await page.goto("/");
  const legend = page.getByRole("group", { exact: true, name: "Component status legend" });
  const implemented = legend.getByRole("button", { exact: true, name: "Implemented" });
  const planned = legend.getByRole("button", { exact: true, name: "Planned" });
  const nav = page.getByRole("navigation", { exact: true, name: "Components" });
  await expect(implemented).toHaveAttribute("aria-pressed", "true");
  await expect(planned).toHaveAttribute("aria-pressed", "false");
  await expect(nav.getByRole("link", { exact: true, name: "Button" })).toBeAttached();
  await expect(nav.getByRole("link", { exact: true, name: "Dialog" })).toHaveCount(0);
  await expect(page.locator("#component-Dialog")).toBeAttached();
  await expect(page.locator("#component-Dialog")).not.toBeVisible();
  await planned.click();
  await expect(planned).toHaveAttribute("aria-pressed", "true");
  await expect(nav.getByRole("link", { exact: true, name: "Dialog" })).toBeAttached();
  await expect(page.locator("#component-Dialog")).toBeVisible();
  await implemented.click();
  await expect(implemented).toHaveAttribute("aria-pressed", "false");
  await expect(nav.getByRole("link", { exact: true, name: "Button" })).toHaveCount(0);
  await expect(page.locator("#component-Button")).not.toBeVisible();
  await page.getByRole("searchbox", { name: "Search components" }).fill("unknown-component");
  await expect(nav.getByText("No matching components.")).toBeVisible();
  await expect(page.locator("#component-Dialog")).toBeVisible();
  await expect(page.locator("#component-Button")).toBeVisible();
  await page.getByRole("searchbox", { name: "Search components" }).fill("");
  await expect(page.locator("#component-Button")).not.toBeVisible();
  await planned.focus();
  await page.keyboard.press("Space");
  await expect(planned).toHaveAttribute("aria-pressed", "false");
  await expect(page.getByText("Select Implemented or Planned to show components.")).toBeVisible();
  await implemented.click();
  await expect(page.locator("#component-Button")).toBeVisible();
  await page.getByRole("searchbox", { name: "Search components" }).fill("");
  await expect(nav.getByRole("link", { exact: true, name: "Button" })).toBeAttached();
});

test("direct planned links reveal their target without losing native anchor navigation", async ({
  page,
}) => {
  await page.goto("/#component-Dialog");
  await expect(
    page.locator("#component-Dialog").getByRole("heading", { exact: true, name: "Dialog" }),
  ).toBeInViewport();
  const legend = page.getByRole("group", { exact: true, name: "Component status legend" });
  await expect(legend.getByRole("button", { exact: true, name: "Planned" })).toHaveAttribute(
    "aria-pressed",
    "false",
  );
  await expect(legend.getByRole("button", { exact: true, name: "Implemented" })).toHaveAttribute(
    "aria-pressed",
    "true",
  );
  await page.goto("/?component=Dialog");
  await expect(page).toHaveURL(/#component-Dialog$/);
  await expect(
    page.locator("#component-Dialog").getByRole("heading", { exact: true, name: "Dialog" }),
  ).toBeInViewport();
  await expect(page.locator("#component-KpiTile")).not.toBeVisible();
});

test("filter choices reset on reload and never change to match a selected URL", async ({
  page,
}) => {
  // Finish the initial anchor scroll before the filters change the gallery height.
  await page.clock.install();
  await page.emulateMedia({ reducedMotion: "reduce" });
  await page.goto("/#component-Dialog");
  const dialog = page.locator("#component-Dialog");
  await expect(dialog.getByRole("heading", { exact: true, name: "Dialog" })).toBeInViewport();
  await page.clock.fastForward(250);
  const legend = page.getByRole("group", { exact: true, name: "Component status legend" });
  const implemented = legend.getByRole("button", { exact: true, name: "Implemented" });
  const planned = legend.getByRole("button", { exact: true, name: "Planned" });
  await expect(implemented).toHaveAttribute("aria-pressed", "true");
  await expect(planned).toHaveAttribute("aria-pressed", "false");
  await implemented.click();
  await expect(dialog).toBeVisible();
  await expect(page.getByText("Select Implemented or Planned to show components.")).toHaveCount(0);
  await planned.click();
  await expect(implemented).toHaveAttribute("aria-pressed", "false");
  await expect(planned).toHaveAttribute("aria-pressed", "true");
  // Process the layout scroll after the newly visible cards have rendered.
  await page.evaluate(() => globalThis.dispatchEvent(new Event("scroll")));
  await page.clock.fastForward(250);
  await expect(page).toHaveURL(/#component-Dialog$/);
  await page.reload();
  await expect(page).toHaveURL(/#component-Dialog$/);
  await expect(implemented).toHaveAttribute("aria-pressed", "true");
  await expect(planned).toHaveAttribute("aria-pressed", "false");
  await expect(dialog).toBeVisible();
  await expect(page.locator("#component-KpiTile")).not.toBeVisible();
});

test("modified search-result clicks preserve the current page and open a default-filtered selected target", async ({
  page,
  context,
}) => {
  await page.goto("/");
  const search = page.getByRole("searchbox", { name: "Search components" });
  await search.fill("Dialog");
  const opened = context.waitForEvent("page");
  await page
    .getByRole("navigation", { exact: true, name: "Components" })
    .getByRole("link", { exact: true, name: "Dialog" })
    .click({ modifiers: ["ControlOrMeta"] });
  const newTab = await opened;
  await expect(search).toHaveValue("Dialog");
  await expect(page.locator("#component-KpiTile")).toBeVisible();
  // Playwright can retain a pending-navigation marker for this Chromium popup
  // after it has rendered. Read the actual DOM without disabling navigation checks globally.
  await expect
    .poll(() =>
      newTab.evaluate(() => {
        const heading = document.querySelector("#component-Dialog h2");
        const bounds = heading?.getBoundingClientRect();
        const buttons = [
          ...document.querySelectorAll('[aria-label="Component status legend"] button'),
        ];
        const pressed = (name: string) =>
          buttons
            .find((button) => button.textContent?.trim() === name)
            ?.getAttribute("aria-pressed");
        return {
          hash: location.hash,
          implemented: pressed("Implemented"),
          planned: pressed("Planned"),
          targetInViewport:
            heading?.textContent?.trim() === "Dialog" &&
            bounds !== undefined &&
            bounds.width > 0 &&
            bounds.height > 0 &&
            bounds.right > 0 &&
            bounds.left < innerWidth &&
            bounds.bottom > 0 &&
            bounds.top < innerHeight,
        };
      }),
    )
    .toEqual({
      hash: "#component-Dialog",
      implemented: "true",
      planned: "false",
      targetInViewport: true,
    });
  await newTab.close();
});

for (const activation of ["click", "Enter"]) {
  test(`selecting the current search result with ${activation} uses the filtered layout and preserves history`, async ({
    page,
  }) => {
    await page.goto("/#component-Dialog");
    const dialog = page.locator("#component-Dialog");
    await expect.poll(async () => Math.round((await dialog.boundingBox())!.y)).toBe(96);
    const historyLength = await page.evaluate(() => history.length);
    const search = page.getByRole("searchbox", { name: "Search components" });
    const nav = page.getByRole("navigation", { exact: true, name: "Components" });
    await search.fill("Dialog");
    await expect(page.locator("#component-KpiTile")).toBeVisible();
    // Move slightly off the anchor so same-hash selection starts a real smooth
    // scroll, rather than passing because the destination is already reached.
    await page.mouse.move(1100, 300);
    await page.mouse.wheel(0, 80);
    await expect.poll(async () => Math.round((await dialog.boundingBox())!.y)).toBeLessThan(32);
    await expect(page).toHaveURL(/#component-Dialog$/);
    await (activation === "click"
      ? nav.getByRole("link", { exact: true, name: "Dialog" }).click()
      : search.press("Enter"));
    await expect(search).toHaveValue("");
    await expect(page.locator("#component-KpiTile")).not.toBeVisible();
    await expect.poll(async () => Math.round((await dialog.boundingBox())!.y)).toBe(96);
    await expect(page).toHaveURL(/#component-Dialog$/);
    expect(await page.evaluate(() => history.length)).toBe(historyLength);

    await nav.getByRole("link", { exact: true, name: "Button" }).click();
    const button = page.locator("#component-Button");
    await expect.poll(async () => Math.round((await button.boundingBox())!.y)).toBe(96);
    await expect(dialog).not.toBeVisible();
    await page.goBack();
    await expect(page).toHaveURL(/#component-Dialog$/);
    await expect.poll(async () => Math.round((await dialog.boundingBox())!.y)).toBe(96);
    await page.goForward();
    await expect(page).toHaveURL(/#component-Button$/);
    await expect.poll(async () => Math.round((await button.boundingBox())!.y)).toBe(96);
  });
}

test("search includes both statuses and selection restores filters with only the selected exception", async ({
  page,
}) => {
  await page.goto("/");
  const search = page.getByRole("searchbox", { name: "Search components" });
  const nav = page.getByRole("navigation", { exact: true, name: "Components" });
  const legend = page.getByRole("group", { exact: true, name: "Component status legend" });
  await search.fill("Dialog");
  await expect(nav.getByRole("link", { exact: true, name: "Dialog" })).toBeVisible();
  await expect(page.locator("#component-KpiTile")).toBeVisible();
  await nav.getByRole("link", { exact: true, name: "Dialog" }).click();
  await expect(search).toHaveValue("");
  await expect(
    page.locator("#component-Dialog").getByRole("heading", { exact: true, name: "Dialog" }),
  ).toBeInViewport();
  await expect(legend.getByRole("button", { exact: true, name: "Implemented" })).toHaveAttribute(
    "aria-pressed",
    "true",
  );
  await expect(legend.getByRole("button", { exact: true, name: "Planned" })).toHaveAttribute(
    "aria-pressed",
    "false",
  );
  await expect(page.locator("#component-KpiTile")).not.toBeVisible();
  await expect(nav.getByRole("link", { exact: true, name: "KpiTile" })).toHaveCount(0);
  await search.fill("Dialog");
  await page.keyboard.press("Enter");
  await expect(search).toHaveValue("");
  await nav.getByRole("link", { exact: true, name: "Button" }).click();
  await expect(
    page.locator("#component-Button").getByRole("heading", { exact: true, name: "Button" }),
  ).toBeInViewport();
  await expect(page.locator("#component-Dialog")).not.toBeVisible();
  await page.goBack();
  await expect(
    page.locator("#component-Dialog").getByRole("heading", { exact: true, name: "Dialog" }),
  ).toBeInViewport();
});
