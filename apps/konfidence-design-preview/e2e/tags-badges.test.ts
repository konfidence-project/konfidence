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
