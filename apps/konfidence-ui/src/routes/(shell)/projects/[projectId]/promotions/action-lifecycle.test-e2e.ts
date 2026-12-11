import { expect, test } from "@playwright/test";
import { signIn } from "../../../../../../e2e/helpers.ts";
import { configs, promotion } from "./fixtures.ts";
import { API, PATH } from "./helpers.ts";

test("restores heading focus after a filter removes the dialog's original row", async ({
  page,
}) => {
  await page.clock.install();
  const candidate = promotion("candidate", 1);
  await page.route(API, (route) =>
    route.fulfill({ json: { data: [{ ...configs[1], promotions: [candidate] }] } }),
  );
  await signIn(page, PATH, PATH);
  await page.getByRole("searchbox", { name: "Search promotions" }).fill("Waiting");
  await page.getByRole("button", { name: "Promotion configuration a-flow" }).click();
  await page.getByRole("button", { exact: true, name: "Reject" }).click();
  const dialog = page.getByRole("dialog", { name: "Reject promotion" });
  await dialog.getByLabel("Reason", { exact: true }).fill("Keep this draft");
  candidate.status = "Succeeded";
  await page.clock.runFor(10_000);
  await expect(page.getByRole("button", { name: "View promotion candidate" })).toHaveCount(0);
  await dialog.getByRole("button", { exact: true, name: "Cancel" }).click();
  await expect(page.getByRole("heading", { exact: true, name: "Promotions" })).toBeFocused();
});

test("discards a pre-mutation GET instead of replacing the refreshed approval", async ({
  page,
}) => {
  await page.clock.install();
  const current = structuredClone(configs);
  const oldGet = Promise.withResolvers<void>();
  const oldReturned = Promise.withResolvers<void>();
  let gets = 0;
  await page.route(API, async (route) => {
    const snapshot = structuredClone(current);
    const request = ++gets;
    if (request === 2) {
      await oldGet.promise;
    }
    await route.fulfill({ json: { data: snapshot } });
    if (request === 2) {
      oldReturned.resolve();
    }
  });
  await page.route("**/vectorPromotions/a-waiting/approve", (route) => {
    current[1].promotions[1].gates = [
      { setBy: "new-approver", state: "Satisfied", type: "explicit-approval.konfidence.cloud" },
    ];
    return route.fulfill({ status: 204 });
  });
  const path = `${PATH}?promotionId=a-waiting`;
  await signIn(page, path, path);
  const panel = page.getByTestId("side-panel");
  await expect(panel).toBeVisible();
  await page.clock.runFor(10_000);
  await expect.poll(() => gets).toBe(2);
  await panel.getByRole("button", { exact: true, name: "Approve" }).click();
  await expect(panel.getByRole("button", { exact: true, name: "Revoke approval" })).toBeEnabled();
  await expect.poll(() => gets).toBe(3);
  oldGet.resolve();
  await oldReturned.promise;
  await expect(panel).toContainText("new-approver");
  await expect(panel.getByRole("button", { exact: true, name: "Approve" })).toHaveCount(0);
});

test("lets different promotions run concurrently without an older result replacing the latest message", async ({
  page,
}) => {
  const first = Promise.withResolvers<void>();
  const firstReturned = Promise.withResolvers<void>();
  const refresh = Promise.withResolvers<void>();
  let gets = 0;
  let posts = 0;
  await page.route(API, async (route) => {
    gets += 1;
    if (gets > 1) {
      await refresh.promise;
    }
    await route.fulfill({ json: { data: configs } });
  });
  await page.route("**/vectorPromotions/a-waiting/approve", async (route) => {
    posts += 1;
    await first.promise;
    await route.fulfill({ status: 204 });
    firstReturned.resolve();
  });
  await page.route("**/vectorPromotions/a-older-waiting/approve", (route) => {
    posts += 1;
    return route.fulfill({ status: 204 });
  });
  await signIn(page, PATH, PATH);
  await page.getByRole("button", { name: "Promotion configuration a-flow" }).click();
  const older = page
    .locator('[data-row-id="a-older-waiting"]')
    .getByRole("button", { exact: true, name: "Approve" });
  const newer = page
    .locator('[data-row-id="a-waiting"]')
    .getByRole("button", { exact: true, name: "Approve" });
  await newer.click();
  await older.click();
  await expect(
    page.getByRole("status").filter({ hasText: "Promotion a-older-waiting approved." }),
  ).toBeVisible();
  await expect.poll(() => gets).toBe(2);
  first.resolve();
  await firstReturned.promise;
  await expect.poll(() => gets).toBe(3);
  refresh.resolve();
  await expect(newer).toBeEnabled();
  await expect(older).toBeEnabled();
  await expect(
    page.getByRole("status").filter({ hasText: "Promotion a-older-waiting approved." }),
  ).toBeVisible();
  expect(posts).toBe(2);
  await page.getByRole("button", { name: "Dismiss promotion message" }).click();
  await expect(page.getByRole("status").filter({ hasText: /approved/ })).toHaveCount(0);
});
