import { expect, test } from "@playwright/test";

test.use({ reducedMotion: "reduce" });

for (const width of [1200, 390]) {
  test(`separates Tag sample cards with consistent spacing at ${width}px`, async ({ page }) => {
    await page.setViewportSize({ height: 844, width });
    await page.goto("/#component-Tag");
    const samples = page.locator("#component-Tag").getByRole("figure");
    await expect(samples).toHaveCount(3);
    await expect
      .poll(() =>
        samples.evaluateAll((cards) =>
          cards
            .slice(1)
            .map((card, index) =>
              Math.round(
                card.getBoundingClientRect().top - cards[index].getBoundingClientRect().bottom,
              ),
            ),
        ),
      )
      .toEqual([20, 20]);
  });
}

test("one Tag catalog entry covers metadata and state displays", async ({ page }) => {
  await page.goto("/");
  const nav = page.getByRole("navigation", { exact: true, name: "Components" });
  const link = nav.getByRole("link", { exact: true, name: "Tag" });
  await expect(link).toHaveCount(1);
  await expect(link).toHaveAccessibleDescription("Implemented");
  await link.click();
  await expect(page).toHaveURL(/#component-Tag$/);
  const card = page.locator("#component-Tag");
  await expect(card.getByRole("heading", { exact: true, level: 2, name: "Tag" })).toBeInViewport();
  await expect(card.getByRole("figure")).toHaveCount(3);
  await expect(card.getByText("Preview ready", { exact: true }).first()).toBeVisible();
  await expect(card.getByRole("alert")).toHaveCount(0);
  await expect(nav.getByRole("link", { exact: true, name: "Badge" })).toHaveCount(0);
  await expect(nav.getByRole("link", { exact: true, name: "StatusBadge" })).toHaveCount(0);
  await page.getByRole("searchbox", { name: "Search components" }).fill("badge");
  await expect(nav.getByRole("link")).toHaveCount(1);
  await expect(nav.getByRole("link", { exact: true, name: "Tag" })).toBeVisible();
});

for (const title of ["Metadata", "Appearances and shapes", "States and dots"]) {
  test(`${title} code uses Tag and copying follows edits`, async ({ page, context }) => {
    await context.grantPermissions(["clipboard-read", "clipboard-write"]);
    await page.goto("/#component-Tag");
    const card = page.locator("#component-Tag");
    const example = card
      .getByRole("figure")
      .filter({ has: page.getByRole("tablist", { exact: true, name: `Example tabs: ${title}` }) });
    await example.getByRole("button", { exact: true, name: "Copy code" }).click();
    const original = await page.evaluate(() => navigator.clipboard.readText());
    expect(original).toContain('import { Tag } from "@konfidence/design-system/components"');
    if (title !== "Appearances and shapes") {
      expect(original).toContain("let feedback = $state");
    }
    await example.getByRole("tab", { exact: true, name: "Code" }).click();
    const source =
      '<script>import { Tag } from "@konfidence/design-system/components";</script><Tag status="healthy" shape="pill" variant="filled" size="lg" icon="accept" showDot>Edited metadata</Tag>';
    await example.getByRole("textbox").fill(source);
    await example.getByRole("button", { exact: true, name: "Copy code" }).click();
    expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(source);
    await example.getByRole("tab", { exact: true, name: "Preview" }).click();
    await expect(
      example.frameLocator("iframe").getByText("Edited metadata", { exact: true }),
    ).toBeVisible();
    await example.getByRole("button", { exact: true, name: "Reset" }).click();
    await example.getByRole("button", { exact: true, name: "Copy code" }).click();
    expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(original);
  });
}

for (const path of [
  "/#badges",
  "/#status-badges",
  "/#tags",
  "/#foundation-tags",
  "/#component-Badge",
  "/#component-StatusBadge",
  "/?component=Badge",
  "/?component=StatusBadge",
]) {
  test(`legacy ${path} bookmarks resolve to Tag`, async ({ page }) => {
    await page.goto(path);
    await expect(page).toHaveURL(/#component-Tag$/);
    await expect(
      page.locator("#component-Tag").getByRole("heading", { exact: true, level: 2, name: "Tag" }),
    ).toBeInViewport();
  });
}
