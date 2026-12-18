import { expect, test } from "@playwright/test";
import { signIn } from "./helpers.ts";
import {
  configs,
  promotion,
} from "../src/routes/(shell)/projects/[projectId]/promotions/fixtures.ts";
import { API, PATH } from "../src/routes/(shell)/projects/[projectId]/promotions/helpers.ts";

test("keeps the reconciliation lock across navigation after the POST has returned", async ({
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
  const refresh = Promise.withResolvers<void>();
  let posts = 0;
  let gets = 0;
  await page.route(API, async (route) => {
    gets += 1;
    if (posts) {
      await refresh.promise;
    }
    return route.fulfill({ json: { data: [config] } });
  });
  await page.route("**/vectorPromotions/candidate/approve", (route) => {
    posts += 1;
    return route.fulfill({ status: 204 });
  });
  const path = `${PATH}?promotionId=candidate`;
  await signIn(page, path, path);
  const panel = page.getByTestId("side-panel");
  await panel.getByRole("button", { exact: true, name: "Approve" }).click();
  await expect.poll(() => gets).toBe(2);
  await page.getByTestId("nav-landscape").click();
  await page
    .getByRole("button", { name: /^View promotion details from dev-us30 to test-eu20: / })
    .press("Enter");
  await expect(panel.getByRole("button", { exact: true, name: "Approve" })).toBeDisabled();
  expect(posts).toBe(1);
  candidate.gates = [{ state: "Satisfied", type: "explicit-approval.konfidence.cloud" }];
  refresh.resolve();
  await expect(panel.getByRole("button", { exact: true, name: "Revoke approval" })).toBeEnabled();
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
    .getByRole("button", { name: /^View promotion details from dev-us30 to test-eu20: / })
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
