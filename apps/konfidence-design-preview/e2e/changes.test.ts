import { expect, test } from "@playwright/test";

test("change list preview exposes all states, boolean transitions and empty sections", async ({
  page,
}) => {
  await page.goto("/#change-list");
  const section = page.locator("#change-list");
  await expect(section.getByRole("heading", { exact: true, name: "Change list" })).toBeVisible();
  const artifacts = section.getByRole("list", { exact: true, name: "Artifact changes" });
  await expect(artifacts.getByRole("listitem")).toHaveCount(4);
  await Promise.all(
    ["added", "changed", "removed"].map((state) =>
      expect(artifacts.locator(`[data-state="${state}"]`).first()).toBeVisible(),
    ),
  );
  const toggles = section.getByRole("list", { exact: true, name: "Feature toggle changes" });
  await expect(toggles.getByRole("listitem")).toHaveCount(4);
  await expect(toggles.locator('[data-state="added"] .change-badge')).toHaveText("Added");
  await expect(toggles.locator('[data-state="changed"] .change-badge')).toHaveText([
    "Changed",
    "Changed",
  ]);
  await expect(toggles.locator('[data-state="removed"] .change-badge')).toHaveText("Removed");
  await expect(toggles.getByText("On", { exact: true })).toHaveCount(3);
  await expect(toggles.getByText("Off", { exact: true })).toHaveCount(3);
  await expect(
    section.getByText("No artifact changes in this promotion.", { exact: true }),
  ).toBeVisible();
  await expect(
    section.getByText("No feature toggle changes in this promotion.", { exact: true }),
  ).toBeVisible();
});
