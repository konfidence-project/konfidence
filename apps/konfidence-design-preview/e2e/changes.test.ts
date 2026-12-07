import { expect, test } from "@playwright/test";

test("change list preview exposes all states, boolean transitions and empty sections", async ({
  page,
}) => {
  await page.goto("/#change-list");
  await expect(page).toHaveURL(/#component-ChangeList$/);
  const section = page.locator("#component-ChangeList");
  await expect(section.getByRole("heading", { exact: true, name: "ChangeList" })).toBeVisible();
  await section.getByText("Artifact changes (4)", { exact: true }).scrollIntoViewIfNeeded();
  const artifacts = section
    .frameLocator('iframe[title="Live preview: Artifact changes (4)"]')
    .getByRole("list", { exact: true, name: "Artifact changes" });
  await expect(artifacts.getByRole("listitem")).toHaveCount(4);
  await Promise.all(
    ["added", "changed", "removed"].map((state) =>
      expect(artifacts.locator(`[data-state="${state}"]`).first()).toBeVisible(),
    ),
  );
  await section.getByText("Feature toggle changes (4)", { exact: true }).scrollIntoViewIfNeeded();
  const toggles = section
    .frameLocator('iframe[title="Live preview: Feature toggle changes (4)"]')
    .getByRole("list", { exact: true, name: "Feature toggle changes" });
  await expect(toggles.getByRole("listitem")).toHaveCount(4);
  await expect(toggles.locator('[data-state="added"] .change-badge')).toHaveText("Added");
  await expect(toggles.locator('[data-state="changed"] .change-badge')).toHaveText([
    "Changed",
    "Changed",
  ]);
  await expect(toggles.locator('[data-state="removed"] .change-badge')).toHaveText("Removed");
  await expect(toggles.getByText("On", { exact: true })).toHaveCount(3);
  await expect(toggles.getByText("Off", { exact: true })).toHaveCount(3);
  await section.getByText("Empty sections (0)", { exact: true }).scrollIntoViewIfNeeded();
  const empty = section.frameLocator('iframe[title="Live preview: Empty sections (0)"]');
  await expect(
    empty.getByText("No artifact changes in this promotion.", { exact: true }),
  ).toBeVisible();
  await expect(
    empty.getByText("No feature toggle changes in this promotion.", { exact: true }),
  ).toBeVisible();
});
