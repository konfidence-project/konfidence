import { expect, test } from "@playwright/test";

test.use({ reducedMotion: "reduce" });

const GROUP_COUNT = 4;

// Fresh pages bound the number of retained sandboxes and tracing snapshots.
// Partition the live gallery so newly added examples are covered automatically.
for (let group = 0; group < GROUP_COUNT; group += 1) {
  test(`implemented component examples render independently in the complete gallery (group ${group + 1}/${GROUP_COUNT})`, async ({
    page,
  }) => {
    test.setTimeout(60_000);
    await page.goto("/");
    await expect(
      page.getByRole("heading", { level: 1, name: "Konfidence design system" }),
    ).toBeVisible();
    const samples = page
      .locator('[data-catalog-status="implemented"]')
      .getByRole("figure")
      .filter({ has: page.getByRole("tablist") });
    const count = await samples.count();
    expect(count).toBeGreaterThan(30);
    const start = Math.floor((count * group) / GROUP_COUNT);
    const end = Math.floor((count * (group + 1)) / GROUP_COUNT);
    // Each visit activates the actual lazy sandbox, not just its placeholder.
    /* eslint-disable no-await-in-loop */
    for (let index = start; index < end; index += 1) {
      const sample = samples.nth(index);
      await sample.scrollIntoViewIfNeeded();
      await expect(sample.getByText("Preview ready", { exact: true })).toBeVisible();
      await expect(sample.getByRole("alert")).toHaveCount(0);
    }
    /* eslint-enable no-await-in-loop */
  });
}
