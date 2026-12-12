import { expect, test } from "@playwright/test";

test.use({ reducedMotion: "reduce" });

for (const name of ["Badge", "StatusBadge", "Tag"]) {
  test(`${name} is implemented, reachable and has a live playground`, async ({ page }) => {
    await page.goto("/");
    const nav = page.getByRole("navigation", { exact: true, name: "Components" });
    const link = nav.getByRole("link", { exact: true, name });
    await expect(link).toHaveCount(1);
    await expect(link).toHaveAccessibleDescription("Implemented");
    await link.click();
    await expect(page).toHaveURL(new RegExp(`#component-${name}$`));
    const card = page.locator(`#component-${name}`);
    await expect(card.getByRole("heading", { exact: true, name })).toBeInViewport();
    await expect(card.getByText("Preview ready", { exact: true })).toBeVisible();
    await expect(card.getByRole("alert")).toHaveCount(0);
  });
}

for (const name of ["Tag", "Badge"]) {
  test(`${name} code is derived from the live sample and copying follows edits`, async ({
    page,
    context,
  }) => {
    await context.grantPermissions(["clipboard-read", "clipboard-write"]);
    await page.goto(`/#component-${name}`);
    const card = page.locator(`#component-${name}`);
    const example = card.getByRole("figure");
    await example.getByRole("button", { exact: true, name: "Copy code" }).click();
    const original = await page.evaluate(() => navigator.clipboard.readText());
    expect(original).toContain(`import { ${name} } from "@konfidence/design-system/components"`);
    if (name === "Tag") {
      expect(original).toContain("let feedback = $state");
    }
    await example.getByRole("tab", { exact: true, name: "Code" }).click();
    const source = `<script>import { ${name} } from "@konfidence/design-system/components";</script><${name}${name === "Badge" ? ' status="healthy"' : ""}>Edited metadata</${name}>`;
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

for (const [hash, name] of [
  ["badges", "Badge"],
  ["status-badges", "StatusBadge"],
  ["tags", "Tag"],
  ["foundation-tags", "Tag"],
]) {
  test(`legacy #${hash} bookmarks resolve to ${name}`, async ({ page }) => {
    await page.goto(`/#${hash}`);
    await expect(page).toHaveURL(new RegExp(`#component-${name}$`));
    await expect(
      page.locator(`#component-${name}`).getByRole("heading", { exact: true, name }),
    ).toBeInViewport();
  });
}
