import { expect, test } from "@playwright/test";
import type { VectorPromotionConfig } from "#lib/konfidence-api/types.ts";
import { signIn } from "../../../../../../e2e/helpers.ts";
import { promotion } from "../promotions/fixtures.ts";

for (const viewport of [
  { colorScheme: "light" as const, width: 1280 },
  { colorScheme: "dark" as const, width: 390 },
]) {
  test(`keeps approval feedback readable and dismissible above an open detail panel at ${viewport.width}px`, async ({
    page,
  }, testInfo) => {
    await page.setViewportSize({ height: 844, width: viewport.width });
    await page.emulateMedia({ colorScheme: viewport.colorScheme, reducedMotion: "reduce" });
    const candidate = promotion("candidate", 1, {
      source: { kind: "Stage", landscape: "development", name: "dev-us30" },
      target: { kind: "Stage", landscape: "test", name: "test-eu20" },
    });
    const config: VectorPromotionConfig = {
      id: "flow",
      promotions: [candidate],
      source: candidate.source,
      target: candidate.target,
    };
    await page.route("**/v1/projects/payments-platform/vectorPromotionConfigs", (route) =>
      route.fulfill({ json: { data: [config] } }),
    );
    await page.route("**/vectorPromotions/candidate/approve", (route) =>
      route.fulfill({ status: 204 }),
    );
    const path = "/projects/payments-platform/landscape?promotion=flow";
    await signIn(page, path, path);
    const panel = page.getByTestId("side-panel");
    await panel.getByRole("button", { exact: true, name: "Approve" }).click();
    const feedback = page.locator("[data-promotion-feedback]");
    await expect(feedback).toContainText("Promotion candidate approved.");
    await expect(feedback).toHaveCSS("opacity", "1");
    const dismiss = page.getByRole("button", { name: "Dismiss promotion message" });
    await expect(dismiss).toBeVisible();
    await expect
      .poll(() =>
        dismiss.evaluate((button) => {
          const rect = button.getBoundingClientRect();
          return button.contains(
            document.elementFromPoint(rect.x + rect.width / 2, rect.y + rect.height / 2),
          );
        }),
      )
      .toBe(true);
    await page.screenshot({
      animations: "disabled",
      path: testInfo.outputPath(`approval-feedback-${viewport.width}.png`),
    });
    await dismiss.click();
    await expect(feedback).toHaveCount(0);
    await expect(panel).toBeVisible();
    await expect(page).toHaveURL(path);
  });
}

test("keeps mobile feedback keyboard-dismissible without closing details", async ({ page }) => {
  await page.clock.install();
  await page.setViewportSize({ height: 844, width: 390 });
  await page.route("**/vectorPromotions/promo-dev-to-test-2/approve", (route) =>
    route.fulfill({ status: 204 }),
  );
  const path = "/projects/payments-platform/landscape?promotion=delivery-vector-dev-to-test";
  await signIn(page, path, path);
  const panel = page.getByTestId("side-panel");
  await panel.getByRole("button", { exact: true, name: "Approve" }).click();
  const feedback = page.locator("[data-promotion-feedback]");
  await expect(feedback).toContainText("Promotion promo-dev-to-test-2 approved.");
  await page.clock.runFor(1000);
  await expect(feedback).toBeVisible();
  await page.getByTestId("side-panel-close").click();
  await expect(panel).toBeHidden();
  await expect(feedback).toBeVisible();
  await page
    .getByRole("button", { name: /^View promotion details from dev-us30 to test-eu20: / })
    .press("Enter");
  await expect(panel).toBeVisible();
  await expect(feedback).toBeVisible();
  await page.keyboard.press("Alt+t");
  await expect(
    page.getByRole("region", { exact: true, name: "Promotion notifications" }),
  ).toBeFocused();
  await page.keyboard.press("Tab");
  await expect(feedback).toBeFocused();
  await page.keyboard.press("Tab");
  await expect(page.getByRole("button", { name: "Dismiss promotion message" })).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(feedback).toHaveCount(0);
  await expect(panel).toBeVisible();
  await expect(page).toHaveURL(path);
});

test("bypasses all gates from Landscape and keeps the completed promotion inspectable", async ({
  page,
}, testInfo) => {
  await page.clock.install();
  const candidate = promotion("candidate", 1, {
    gates: [
      { state: "Pending", type: "explicit-approval.konfidence.cloud" },
      { message: "Checks unavailable", state: "Error", type: "checks.example.com" },
    ],
    source: { kind: "Stage", landscape: "development", name: "dev-us30" },
    target: { kind: "Stage", landscape: "test", name: "test-eu20" },
  });
  const config: VectorPromotionConfig = {
    id: "flow",
    promotions: [candidate],
    source: candidate.source,
    target: candidate.target,
  };
  await page.route("**/v1/projects/payments-platform/vectorPromotionConfigs", (route) =>
    route.fulfill({ json: { data: [config] } }),
  );
  await page.route(
    "**/v1/projects/payments-platform/vectorPromotions/candidate/bypassGates",
    async (route) => {
      expect(route.request().postDataJSON()).toEqual({ reason: "Emergency fix" });
      candidate.override = {
        reason: "Emergency fix",
        setAt: "2026-12-04T09:00:00Z",
        setBy: "operator",
        type: "BypassGates",
      };
      candidate.status = "Ready";
      await route.fulfill({ status: 204 });
    },
  );
  const path = "/projects/payments-platform/landscape?promotion=flow&embedded=1&custom=retained";
  await signIn(page, path, path);
  const panel = page.getByTestId("side-panel");
  await panel.getByRole("button", { name: "More promotion actions" }).click();
  await page.getByRole("menuitem", { exact: true, name: "Bypass gates" }).click();
  const dialog = page.getByRole("dialog", { name: "Bypass promotion gates" });
  await expect(dialog).toContainText("all gates, including explicit approval");
  await dialog.getByLabel("Reason", { exact: true }).fill("Emergency fix");
  await page.screenshot({ path: testInfo.outputPath("bypass-dialog.png") });
  await dialog.getByRole("button", { exact: true, name: "Bypass gates" }).click();
  await expect(panel.getByRole("region", { name: "Operator decision" })).toContainText(
    "Emergency fix",
  );
  await expect(panel.getByRole("region", { exact: true, name: "Gates" })).toContainText(
    "Checks unavailable",
  );
  await expect(panel).not.toContainText("Approval required");
  await expect(
    page.getByRole("status").filter({ hasText: "Gate bypass recorded for promotion candidate." }),
  ).toBeVisible();
  candidate.status = "Succeeded";
  await page.clock.runFor(10_000);
  await expect(panel).toBeVisible();
  await expect(panel.getByRole("region", { name: "Promotion information" })).toContainText(
    "Succeeded",
  );
  await expect(panel.getByRole("button", { name: "More promotion actions" })).toHaveCount(0);
  await expect(panel.getByRole("link", { name: "Open in Promotions" })).toHaveAttribute(
    "href",
    "/projects/payments-platform/promotions?promotionId=candidate&embedded=1",
  );
  await expect(
    page.getByRole("status").filter({ hasText: "Gate bypass recorded for promotion candidate." }),
  ).toHaveCount(0);
  await expect(page).toHaveURL(path);
});

test("keeps a rejection dialog pinned when polling selects a newer Landscape candidate", async ({
  page,
}) => {
  await page.clock.install();
  const original = promotion("original", 1, {
    source: { kind: "Stage", landscape: "development", name: "dev-us30" },
    target: { kind: "Stage", landscape: "test", name: "test-eu20" },
  });
  const config: VectorPromotionConfig = {
    id: "flow",
    promotions: [original],
    source: original.source,
    target: original.target,
  };
  const submittedIds: string[] = [];
  await page.route("**/v1/projects/payments-platform/vectorPromotionConfigs", (route) =>
    route.fulfill({ json: { data: [config] } }),
  );
  await page.route("**/vectorPromotions/*/reject", (route) => {
    submittedIds.push(route.request().url().split("/").at(-2) ?? "");
    original.override = {
      reason: "Outdated vector",
      setAt: "2026-12-04T09:00:00Z",
      setBy: "operator",
      type: "Reject",
    };
    return route.fulfill({ status: 204 });
  });
  const path = "/projects/payments-platform/landscape?promotion=flow";
  await signIn(page, path, path);
  const panel = page.getByTestId("side-panel");
  await panel.getByRole("button", { exact: true, name: "Reject" }).click();
  const dialog = page.getByRole("dialog", { name: "Reject promotion" });
  await dialog.getByLabel("Reason", { exact: true }).fill("Outdated vector");
  config.promotions.push({ ...original, id: "newer", sequence: 2, vector: "newer-vector" });
  await page.clock.runFor(10_000);
  await expect(panel).toContainText("newer");
  await expect(dialog).toContainText("original");
  await expect(dialog).not.toContainText("newer-vector");
  await dialog.getByRole("button", { exact: true, name: "Reject promotion" }).click();
  await expect(dialog).toHaveCount(0);
  expect(submittedIds).toEqual(["original"]);
  await expect(panel).toContainText("newer");
  await expect(
    page.getByRole("status").filter({ hasText: "Rejection recorded for promotion original." }),
  ).toBeVisible();
});

test("keeps a decision draft when its underlying panel closes and restores canvas focus", async ({
  page,
}) => {
  await page.clock.install();
  const candidate = promotion("candidate", 1, {
    source: { kind: "Stage", landscape: "development", name: "dev-us30" },
    target: { kind: "Stage", landscape: "test", name: "test-eu20" },
  });
  const config: VectorPromotionConfig = {
    id: "flow",
    promotions: [candidate],
    source: candidate.source,
    target: candidate.target,
  };
  await page.route("**/v1/projects/payments-platform/vectorPromotionConfigs", (route) =>
    route.fulfill({ json: { data: [config] } }),
  );
  const path = "/projects/payments-platform/landscape?promotion=flow";
  await signIn(page, path, path);
  const panel = page.getByTestId("side-panel");
  await panel.getByRole("button", { exact: true, name: "Reject" }).click();
  const dialog = page.getByRole("dialog", { name: "Reject promotion" });
  await dialog.getByLabel("Reason", { exact: true }).fill("Keep this draft");
  config.promotions = [];
  await page.clock.runFor(10_000);
  await expect(panel).toBeHidden();
  await expect(dialog).toBeVisible();
  await expect(dialog.getByLabel("Reason", { exact: true })).toHaveValue("Keep this draft");
  await dialog.getByRole("button", { exact: true, name: "Cancel" }).click();
  await expect(page.getByTestId("landscape-flow")).toBeFocused();
});

test("retains a page-level refresh warning after the panel closes and a later refresh recovers", async ({
  page,
}) => {
  const candidate = promotion("candidate", 1, {
    source: { kind: "Stage", landscape: "development", name: "dev-us30" },
    target: { kind: "Stage", landscape: "test", name: "test-eu20" },
  });
  const config: VectorPromotionConfig = {
    id: "flow",
    promotions: [candidate],
    source: candidate.source,
    target: candidate.target,
  };
  const post = Promise.withResolvers<void>();
  let failed = false;
  let gets = 0;
  await page.route("**/v1/projects/payments-platform/vectorPromotionConfigs", (route) => {
    gets += 1;
    return route.fulfill(
      failed ? { body: "Unavailable", status: 503 } : { json: { data: [config] } },
    );
  });
  await page.route("**/vectorPromotions/candidate/approve", async (route) => {
    await post.promise;
    failed = true;
    await route.fulfill({ status: 204 });
  });
  const path = "/projects/payments-platform/landscape?promotion=flow";
  await signIn(page, path, path);
  await page
    .getByTestId("side-panel")
    .getByRole("button", { exact: true, name: "Approve" })
    .click();
  await page.getByTestId("side-panel-close").click();
  await expect(page.getByTestId("side-panel")).toBeHidden();
  post.resolve();
  await expect(
    page.getByRole("status").filter({ hasText: "Promotion candidate approved." }),
  ).toBeVisible();
  const warning = page
    .getByRole("alert")
    .filter({ hasText: "The decision was accepted, but its refresh failed" });
  await expect(warning).toBeVisible();
  failed = false;
  await page.getByRole("button", { exact: true, name: "Refresh promotions" }).click();
  await expect.poll(() => gets).toBe(3);
  await expect(warning).toHaveCount(0);
  await page.getByRole("button", { name: "Dismiss promotion message" }).click();
  await expect(warning).toHaveCount(0);
});
