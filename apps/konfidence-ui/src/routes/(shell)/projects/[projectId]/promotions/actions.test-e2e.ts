import { expect, test } from "@playwright/test";
import { signIn } from "../../../../../../e2e/helpers.ts";
import { configs, promotion as createPromotion } from "./fixtures.ts";
import { API, PATH } from "./helpers.ts";

test("approves from a history row, protects the matching footer and refreshes without losing context", async ({
  page,
}) => {
  const current = structuredClone(configs);
  let release = () => {};
  const submitted = new Promise<void>((resolve) => {
    release = resolve;
  });
  let posts = 0;
  await page.route(API, (route) => route.fulfill({ json: { data: current } }));
  await page.route(
    "**/v1/projects/payments-platform/vectorPromotions/a-waiting/approve",
    async (route) => {
      expect(route.request().method()).toBe("POST");
      expect(route.request().postData()).toBeNull();
      posts += 1;
      await submitted;
      current[1].promotions[1].gates = [
        {
          setBy: "recorded-approver",
          state: "Satisfied",
          type: "explicit-approval.konfidence.cloud",
        },
      ];
      await route.fulfill({ status: 204 });
    },
  );
  const path = `${PATH}?promotionConfig=a-flow&promotionId=a-waiting`;
  await signIn(page, path, path);
  const row = page.locator('[data-row-id="a-waiting"]');
  const panel = page.getByTestId("side-panel");
  await row.getByRole("button", { exact: true, name: "Approve" }).focus();
  await page.keyboard.press("Enter");
  await expect.poll(() => posts).toBe(1);
  await expect(panel.getByRole("button", { exact: true, name: "Approve" })).toBeDisabled();
  await expect(panel.getByRole("button", { exact: true, name: "Reject" })).toBeDisabled();
  await expect(
    page
      .locator('[data-row-id="a-older-waiting"]')
      .getByRole("button", { exact: true, name: "Approve" }),
  ).toBeEnabled();
  release();
  await expect(
    page.getByRole("status").filter({ hasText: "Promotion a-waiting approved." }),
  ).toBeVisible();
  await expect(panel).toContainText("recorded-approver");
  await expect(row.getByRole("button", { exact: true, name: "Revoke approval" })).toBeFocused();
  await expect(panel.getByRole("button", { exact: true, name: "Approve" })).toHaveCount(0);
  await expect(page).toHaveURL(path);
  await expect(
    page.getByRole("button", { name: "Promotion configuration a-flow" }),
  ).toHaveAttribute("aria-expanded", "true");
  expect(posts).toBe(1);
});

test("shows the action matrix independently from approval-pending labels", async ({ page }) => {
  const instances = [
    createPromotion("gate-error", 20, {
      gates: [{ state: "Error", type: "explicit-approval.konfidence.cloud" }],
    }),
    createPromotion("approved", 19, {
      gates: [{ state: "Satisfied", type: "explicit-approval.konfidence.cloud" }],
    }),
    createPromotion("no-approval", 18, { gates: [{ state: "Error", type: "checks.example.com" }] }),
    createPromotion("unrecorded-gates", 17, { gates: undefined }),
    createPromotion("rejected", 16, {
      override: {
        reason: "Rejected",
        setAt: "2026-12-04T09:00:00Z",
        setBy: "operator",
        type: "Reject",
      },
    }),
    createPromotion("bypassed", 15, {
      override: {
        reason: "Bypassed",
        setAt: "2026-12-04T09:00:00Z",
        setBy: "operator",
        type: "BypassGates",
      },
    }),
    ...(["Ready", "InProgress", "Blocked", "Succeeded", "Superseded", "Rejected"] as const).map(
      (status) => createPromotion(status, 1, { status }),
    ),
    createPromotion("unknown", 0, { status: undefined }),
  ];
  await page.route(API, (route) =>
    route.fulfill({ json: { data: [{ ...configs[1], promotions: instances }] } }),
  );
  await signIn(page, PATH, PATH);
  await page.getByRole("button", { name: "Promotion configuration a-flow" }).click();
  await expect(
    page
      .locator('[data-row-id="gate-error"]')
      .getByRole("button", { exact: true, name: "Approve" }),
  ).toBeEnabled();
  await expect(
    page
      .locator('[data-row-id="approved"]')
      .getByRole("button", { exact: true, name: "Revoke approval" }),
  ).toBeEnabled();
  await Promise.all(
    ["no-approval", "unrecorded-gates"].map(async (id) => {
      const row = page.locator(`[data-row-id="${id}"]`);
      await expect(row.getByRole("button", { exact: true, name: "Approve" })).toHaveCount(0);
      await expect(row.getByRole("button", { exact: true, name: "Reject" })).toBeEnabled();
      await expect(row.getByRole("button", { name: "More promotion actions" })).toBeEnabled();
    }),
  );
  await Promise.all(
    [
      "rejected",
      "bypassed",
      "Ready",
      "InProgress",
      "Blocked",
      "Succeeded",
      "Superseded",
      "Rejected",
      "unknown",
    ].map(async (id) => {
      const row = page.locator(`[data-row-id="${id}"]`);
      await expect(
        row.getByRole("button", {
          name: /^(?:Approve|Reject|Revoke approval|More promotion actions)$/,
        }),
      ).toHaveCount(0);
    }),
  );
  await expect(
    page.getByRole("button", { exact: true, name: "Latest waiting promotion gate-error" }),
  ).not.toContainText("Approval pending");
});

test("validates the reason's UTF-8 size and preserves row selection when cancelling", async ({
  page,
}, testInfo) => {
  await page.route(API, (route) => route.fulfill({ json: { data: configs } }));
  let posts = 0;
  await page.route("**/vectorPromotions/*/reject", (route) => {
    posts += 1;
    return route.fulfill({ status: 204 });
  });
  await signIn(page, PATH, PATH);
  const group = page.getByRole("button", { name: "Promotion configuration a-flow" });
  await group.click();
  const row = page.locator('[data-row-id="a-waiting"]');
  await row.getByRole("button", { exact: true, name: "Reject" }).click();
  const dialog = page.getByRole("dialog", { name: "Reject promotion" });
  const reason = dialog.getByLabel("Reason", { exact: true });
  await expect(reason).toBeFocused();
  const submit = dialog.getByRole("button", { exact: true, name: "Reject promotion" });
  await reason.fill("a".repeat(1024));
  await expect(submit).toBeEnabled();
  await reason.fill("a".repeat(1025));
  await expect(submit).toBeDisabled();
  await reason.fill("😀".repeat(257));
  await expect(dialog.getByRole("alert")).toContainText("1024 UTF-8 bytes");
  await expect(submit).toBeDisabled();
  await reason.fill(`  ${"😀".repeat(256)}  `);
  await expect(submit).toBeEnabled();
  await reason.fill("Known issue in this vector");
  await page.screenshot({ path: testInfo.outputPath("reject-dialog.png") });
  await page.keyboard.press("Escape");
  await expect(dialog).toHaveCount(0);
  await expect(row.getByRole("button", { exact: true, name: "Reject" })).toBeFocused();
  await expect(group).toHaveAttribute("aria-expanded", "true");
  await expect(
    page.getByRole("button", { exact: true, name: "View promotion a-waiting" }),
  ).toHaveAttribute("aria-pressed", "false");
  await expect(page).toHaveURL(PATH);
  expect(posts).toBe(0);
});

test("supports keyboard bypass and cancel above a dark mobile detail panel", async ({
  page,
}, testInfo) => {
  await page.setViewportSize({ height: 844, width: 390 });
  await page.emulateMedia({ colorScheme: "dark", reducedMotion: "reduce" });
  await page.route(API, (route) => route.fulfill({ json: { data: configs } }));
  const path = `${PATH}?promotionId=a-waiting`;
  await signIn(page, path, path);
  const panel = page.getByTestId("side-panel");
  const more = panel.getByRole("button", { name: "More promotion actions" });
  await more.focus();
  await page.keyboard.press("Enter");
  const menu = page.getByRole("menu");
  await expect(menu).toBeVisible();
  // Skeleton moves keyboard focus after opening the portalled menu.
  await expect(menu).toBeFocused();
  await page.keyboard.press("ArrowDown");
  await page.keyboard.press("Enter");
  const dialog = page.getByRole("dialog", { name: "Bypass promotion gates" });
  await expect(dialog).toBeVisible();
  await expect(dialog.getByLabel("Reason", { exact: true })).toBeFocused();
  await dialog.getByLabel("Reason", { exact: true }).fill("Emergency release");
  await page.screenshot({ path: testInfo.outputPath("mobile-bypass-dialog.png") });
  await page.keyboard.press("Escape");
  await expect(dialog).toHaveCount(0);
  await expect(panel).toBeVisible();
  await expect(more).toBeFocused();
  await expect(page).toHaveURL(path);
});

test("revokes approval directly and offers approval again while preserving the other gates", async ({
  page,
}) => {
  const current = structuredClone(configs);
  const [, promotion] = current[1].promotions;
  promotion.gates = [
    { state: "Satisfied", type: "explicit-approval.konfidence.cloud" },
    { message: "Checks unavailable", state: "Error", type: "e2e.example.com" },
  ];
  await page.route(API, (route) => route.fulfill({ json: { data: current } }));
  await page.route(
    "**/v1/projects/payments-platform/vectorPromotions/a-waiting/revoke-approval",
    async (route) => {
      expect(route.request().postData()).toBeNull();
      promotion.gates = [
        {
          reason: "ApprovalRevokedByUser",
          setBy: "reviewer",
          state: "Pending",
          type: "explicit-approval.konfidence.cloud",
        },
        { message: "Checks unavailable", state: "Error", type: "e2e.example.com" },
      ];
      await route.fulfill({ status: 204 });
    },
  );
  const path = `${PATH}?promotionId=a-waiting`;
  await signIn(page, path, path);
  const panel = page.getByTestId("side-panel");
  await expect(
    page.getByRole("button", { exact: true, name: "Latest waiting promotion a-waiting" }),
  ).not.toContainText("Approval pending");
  await panel.getByRole("button", { exact: true, name: "Revoke approval" }).click();
  await expect(
    page.getByRole("status").filter({ hasText: "Approval revoked for promotion a-waiting." }),
  ).toBeVisible();
  await expect(panel.getByRole("button", { exact: true, name: "Approve" })).toBeEnabled();
  await expect(panel).toContainText("Checks unavailable");
  await expect(panel).toContainText("ApprovalRevokedByUser");
});

test("rejects with a trimmed reason and displays the server decision before terminal reconciliation", async ({
  page,
}) => {
  const current = structuredClone(configs);
  const [, promotion] = current[1].promotions;
  let posts = 0;
  await page.route(API, (route) => route.fulfill({ json: { data: current } }));
  await page.route(
    "**/v1/projects/payments-platform/vectorPromotions/a-waiting/reject",
    async (route) => {
      posts += 1;
      expect(route.request().postDataJSON()).toEqual({ reason: "Unsuitable vector" });
      promotion.override = {
        reason: "Unsuitable vector",
        setAt: "2026-12-04T09:00:00Z",
        setBy: "reviewer",
        type: "Reject",
      };
      await route.fulfill({ status: 204 });
    },
  );
  const path = `${PATH}?promotionId=a-waiting`;
  await signIn(page, path, path);
  const panel = page.getByTestId("side-panel");
  await panel.getByRole("button", { exact: true, name: "Reject" }).click();
  const dialog = page.getByRole("dialog", { name: "Reject promotion" });
  await expect(dialog).toContainText("a-waiting");
  await dialog.getByRole("button", { exact: true, name: "Cancel" }).click();
  expect(posts).toBe(0);
  await expect(panel).toBeVisible();
  await panel.getByRole("button", { exact: true, name: "Reject" }).click();
  await dialog.getByLabel("Reason", { exact: true }).fill("   ");
  await expect(
    dialog.getByRole("button", { exact: true, name: "Reject promotion" }),
  ).toBeDisabled();
  await dialog.getByLabel("Reason", { exact: true }).fill("  Unsuitable vector \n");
  await dialog.getByRole("button", { exact: true, name: "Reject promotion" }).click();
  await expect(dialog).toHaveCount(0);
  await expect(
    page.getByRole("status").filter({ hasText: "Rejection recorded for promotion a-waiting." }),
  ).toBeVisible();
  await expect(panel.getByRole("region", { name: "Operator decision" })).toContainText(
    "Unsuitable vector",
  );
  await expect(panel.getByRole("region", { name: "Operator decision" })).toContainText("reviewer");
  await expect(panel.getByRole("region", { exact: true, name: "Gates" })).toContainText("Pending");
  await expect(panel).not.toContainText("Approval required");
  await expect(panel).not.toContainText("Awaiting approval");
  await expect(panel.getByRole("button", { exact: true, name: "Approve" })).toHaveCount(0);
  expect(posts).toBe(1);
});
