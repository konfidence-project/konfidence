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

test("shares an in-flight request across page navigation and suppresses its old page feedback", async ({
  page,
}) => {
  const candidate = promotion("candidate", 1, {
    source: { kind: "Stage", landscape: "development", name: "dev-us30" },
    target: { kind: "Stage", landscape: "test", name: "test-eu20" },
  });
  const config = {
    id: "flow",
    promotions: [candidate],
    source: candidate.source,
    target: candidate.target,
  };
  const post = Promise.withResolvers<void>();
  let posts = 0;
  await page.route(API, (route) => route.fulfill({ json: { data: [config] } }));
  await page.route("**/vectorPromotions/candidate/approve", async (route) => {
    posts += 1;
    await post.promise;
    candidate.gates = [{ state: "Satisfied", type: "explicit-approval.konfidence.cloud" }];
    await route.fulfill({ status: 204 });
  });
  const path = `${PATH}?promotionId=candidate`;
  await signIn(page, path, path);
  const panel = page.getByTestId("side-panel");
  await panel.getByRole("button", { exact: true, name: "Approve" }).click();
  await expect.poll(() => posts).toBe(1);
  await page.getByTestId("nav-landscape").click();
  await page
    .getByLabel("View promotion details from dev-us30 to test-eu20", { exact: true })
    .press("Enter");
  await expect(panel.getByRole("button", { exact: true, name: "Approve" })).toBeDisabled();
  post.resolve();
  await expect(panel.getByRole("button", { exact: true, name: "Revoke approval" })).toBeEnabled();
  await expect(
    page.getByRole("status").filter({ hasText: "Promotion candidate approved." }),
  ).toHaveCount(0);
  expect(posts).toBe(1);
});

test("isolates identical promotion IDs across projects and ignores a previous project's result", async ({
  page,
}) => {
  const oldPost = Promise.withResolvers<void>();
  const oldReturned = Promise.withResolvers<void>();
  let oldPosts = 0;
  let newPosts = 0;
  await page.route("**/v1/projects/*/vectorPromotionConfigs", (route) =>
    route.fulfill({ json: { data: configs } }),
  );
  await page.route(
    "**/v1/projects/payments-platform/vectorPromotions/a-waiting/approve",
    async (route) => {
      oldPosts += 1;
      await oldPost.promise;
      await route.fulfill({ body: "", status: 403 });
      oldReturned.resolve();
    },
  );
  await page.route(
    "**/v1/projects/identity-service/vectorPromotions/a-waiting/approve",
    (route) => {
      newPosts += 1;
      return route.fulfill({ status: 204 });
    },
  );
  const path = `${PATH}?promotionId=a-waiting`;
  await signIn(page, path, path);
  await page
    .getByTestId("side-panel")
    .getByRole("button", { exact: true, name: "Approve" })
    .click();
  await expect.poll(() => oldPosts).toBe(1);
  await page.getByTestId("side-panel-close").click();
  await expect(page.getByTestId("side-panel")).toBeHidden();
  await page.getByRole("button", { name: "Change project" }).click();
  await page.getByRole("menu").getByTestId("project-option-identity-service").click();
  await page.getByTestId("nav-promotions").click();
  await expect(page).toHaveURL("/projects/identity-service/promotions");
  await page.getByRole("button", { name: "Promotion configuration a-flow" }).click();
  const approve = page
    .locator('[data-row-id="a-waiting"]')
    .getByRole("button", { exact: true, name: "Approve" });
  await expect(approve).toBeEnabled();
  await approve.click();
  const notice = page.getByRole("status").filter({ hasText: "Promotion a-waiting approved." });
  await expect(notice).toBeVisible();
  oldPost.resolve();
  await oldReturned.promise;
  await expect(approve).toBeEnabled();
  await expect(notice).toBeVisible();
  await expect(page.getByText(/You do not have access to this project/)).toHaveCount(0);
  expect(newPosts).toBe(1);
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
