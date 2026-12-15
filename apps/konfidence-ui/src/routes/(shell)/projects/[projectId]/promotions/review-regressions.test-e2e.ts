import { expect, test } from "@playwright/test";
import { signIn } from "../../../../../../e2e/helpers.ts";
import { configs } from "./fixtures.ts";
import { API, PATH } from "./helpers.ts";

for (const next of ["approve", "dialog"] as const) {
  test(`retains a delayed failure when another promotion opens ${next}`, async ({ page }) => {
    const first = Promise.withResolvers<void>();
    await page.route(API, (route) => route.fulfill({ json: { data: configs } }));
    await page.route("**/vectorPromotions/a-waiting/approve", async (route) => {
      await first.promise;
      return route.fulfill({ status: 403 });
    });
    await page.route("**/vectorPromotions/a-older-waiting/approve", (route) =>
      route.fulfill({ status: 204 }),
    );
    await signIn(page, PATH, PATH);
    await page.getByRole("button", { name: "Promotion configuration a-flow" }).click();
    await page
      .locator('[data-row-id="a-waiting"]')
      .getByRole("button", { exact: true, name: "Approve" })
      .click();
    await page
      .locator('[data-row-id="a-older-waiting"]')
      .getByRole("button", { exact: true, name: next === "approve" ? "Approve" : "Reject" })
      .click();
    await (next === "dialog"
      ? page
          .getByRole("dialog", { name: "Reject promotion" })
          .getByLabel("Reason", { exact: true })
          .fill("Draft for B")
      : expect(page.locator("[data-promotion-feedback]")).toContainText(
          "Promotion a-older-waiting approved.",
        ));
    first.resolve();
    await expect(page.locator("[data-promotion-feedback]")).toContainText(
      "Promotion a-waiting: You do not have access",
    );
    await expect(page.locator("[data-promotion-feedback]")).toBeVisible();
    if (next === "dialog") {
      const dialog = page.getByRole("dialog", { name: "Reject promotion" });
      await expect(dialog).toBeVisible();
      await expect(dialog.getByLabel("Reason", { exact: true })).toHaveValue("Draft for B");
      await expect(dialog.getByRole("alert")).toHaveCount(0);
    } else {
      await page.getByRole("button", { name: "Dismiss promotion message" }).click();
      await expect(page.locator("[data-promotion-feedback]")).toContainText(
        "Promotion a-older-waiting approved.",
      );
    }
  });
}

test("keeps More usable during success feedback and dismisses the message after reconciliation", async ({
  page,
}) => {
  await page.clock.install();
  await page.setViewportSize({ height: 800, width: 1280 });
  const current = structuredClone(configs);
  await page.route(API, (route) => route.fulfill({ json: { data: current } }));
  await page.route("**/vectorPromotions/a-waiting/approve", (route) => {
    current[1].promotions[1].gates = [
      { state: "Satisfied", type: "explicit-approval.konfidence.cloud" },
    ];
    return route.fulfill({ status: 204 });
  });
  await page.route("**/vectorPromotions/a-waiting/revoke-approval", (route) =>
    route.fulfill({ status: 204 }),
  );
  const path = `${PATH}?promotionId=a-waiting`;
  await signIn(page, path, path);
  const panel = page.getByTestId("side-panel");
  await panel.getByRole("button", { exact: true, name: "Approve" }).click();
  const feedback = page.locator("[data-promotion-feedback]");
  await expect(feedback).toContainText("Promotion a-waiting approved.");
  await panel.getByRole("button", { name: "More promotion actions" }).click();
  await page.getByRole("menuitem", { name: "Bypass gates" }).click();
  const dialog = page.getByRole("dialog", { name: "Bypass promotion gates" });
  await expect(dialog).toBeVisible();
  await dialog.getByRole("button", { name: "Cancel" }).click();
  await panel.getByRole("button", { exact: true, name: "Revoke approval" }).click();
  await expect(feedback).toContainText("Approval revoked for promotion a-waiting.");
  await expect(panel.getByRole("button", { exact: true, name: "Revoke approval" })).toBeEnabled();
  await page.clock.runFor(6000);
  await expect(feedback).toHaveCount(0);
  await expect(panel).toBeVisible();
});

test("keeps success feedback until a slow reconciliation returns before starting its timeout", async ({
  page,
}) => {
  await page.clock.install();
  const current = structuredClone(configs);
  const refresh = Promise.withResolvers<void>();
  let accepted = false;
  let gets = 0;
  await page.route(API, async (route) => {
    gets += 1;
    if (accepted) {
      await refresh.promise;
    }
    return route.fulfill({ json: { data: current } });
  });
  await page.route("**/vectorPromotions/a-waiting/approve", (route) => {
    accepted = true;
    current[1].promotions[1].gates = [
      { state: "Satisfied", type: "explicit-approval.konfidence.cloud" },
    ];
    return route.fulfill({ status: 204 });
  });
  const path = `${PATH}?promotionId=a-waiting`;
  await signIn(page, path, path);
  const panel = page.getByTestId("side-panel");
  await panel.getByRole("button", { exact: true, name: "Approve" }).click();
  await expect.poll(() => gets).toBe(2);
  await page.clock.runFor(6000);
  const feedback = page.locator("[data-promotion-feedback]");
  await expect(feedback).toContainText("Promotion a-waiting approved.");
  refresh.resolve();
  await expect(panel.getByRole("button", { exact: true, name: "Revoke approval" })).toBeEnabled();
  await page.clock.runFor(6000);
  await expect(feedback).toHaveCount(0);
});

for (const moveFocus of [false, true]) {
  test(`handles removed approval controls without stealing moved focus (${moveFocus})`, async ({
    page,
  }) => {
    const current = structuredClone(configs);
    const submitted = Promise.withResolvers<void>();
    let posts = 0;
    await page.route(API, (route) => route.fulfill({ json: { data: current } }));
    await page.route("**/vectorPromotions/a-waiting/approve", async (route) => {
      posts += 1;
      await submitted.promise;
      current[1].promotions[1].status = "Succeeded";
      return route.fulfill({ status: 204 });
    });
    await signIn(page, PATH, PATH);
    await page.getByRole("button", { name: "Promotion configuration a-flow" }).click();
    const row = page.locator('[data-row-id="a-waiting"]');
    await row.getByRole("button", { exact: true, name: "Approve" }).focus();
    await page.keyboard.press("Enter");
    await expect.poll(() => posts).toBe(1);
    const search = page.getByRole("searchbox", { name: "Search promotions" });
    if (moveFocus) {
      await search.focus();
    }
    submitted.resolve();
    await expect(row.getByRole("button", { exact: true, name: "Approve" })).toHaveCount(0);
    await expect(
      moveFocus ? search : row.getByRole("button", { name: "View promotion a-waiting" }),
    ).toBeFocused();
  });
}

for (const outcome of ["lost", "500"] as const) {
  test(`blocks an edited rejection until reconciliation after a ${outcome} response`, async ({
    page,
  }) => {
    const current = structuredClone(configs);
    const refresh = Promise.withResolvers<void>();
    let posts = 0;
    let gets = 0;
    await page.route(API, async (route) => {
      gets += 1;
      if (posts) {
        await refresh.promise;
      }
      return route.fulfill({ json: { data: current } });
    });
    await page.route("**/vectorPromotions/a-waiting/reject", (route) => {
      posts += 1;
      current[1].promotions[1].override = {
        reason: "Original reason",
        setAt: "2026-12-04T09:00:00Z",
        setBy: "operator",
        type: "Reject",
      };
      return outcome === "lost" ? route.abort("failed") : route.fulfill({ status: 500 });
    });
    const path = `${PATH}?promotionId=a-waiting`;
    await signIn(page, path, path);
    await page
      .getByTestId("side-panel")
      .getByRole("button", { exact: true, name: "Reject" })
      .click();
    const dialog = page.getByRole("dialog", { name: "Reject promotion" });
    const reason = dialog.getByLabel("Reason", { exact: true });
    await reason.fill("Original reason");
    const confirm = dialog.getByRole("button", { exact: true, name: "Reject promotion" });
    await confirm.click();
    await expect(dialog.getByRole("alert")).toContainText("The outcome is unknown");
    await expect.poll(() => gets).toBe(2);
    await reason.fill("Edited reason");
    await expect(confirm).toBeDisabled();
    expect(posts).toBe(1);
    refresh.resolve();
    await expect(dialog).toContainText("This action is no longer available");
    await expect(confirm).toBeDisabled();
    await dialog.getByRole("button", { exact: true, name: "Cancel" }).click();
    await expect(page.getByRole("region", { name: "Operator decision" })).toContainText(
      "Original reason",
    );
    expect(posts).toBe(1);
  });
}

test("keeps an unknown decision locked when its refresh fails and permits refreshing from the dialog", async ({
  page,
}) => {
  const current = structuredClone(configs);
  let posts = 0;
  let recovered = false;
  await page.route(API, (route) =>
    route.fulfill(posts && !recovered ? { status: 503 } : { json: { data: current } }),
  );
  await page.route("**/vectorPromotions/a-waiting/reject", (route) => {
    posts += 1;
    current[1].promotions[1].override = {
      reason: "Original reason",
      setAt: "2026-12-04T09:00:00Z",
      setBy: "operator",
      type: "Reject",
    };
    return route.abort("failed");
  });
  const path = `${PATH}?promotionId=a-waiting`;
  await signIn(page, path, path);
  await page.getByTestId("side-panel").getByRole("button", { exact: true, name: "Reject" }).click();
  const dialog = page.getByRole("dialog", { name: "Reject promotion" });
  await dialog.getByLabel("Reason", { exact: true }).fill("Original reason");
  const confirm = dialog.getByRole("button", { exact: true, name: "Reject promotion" });
  await confirm.click();
  await expect(dialog.getByRole("alert").filter({ hasText: "The refresh failed" })).toBeVisible();
  await expect(confirm).toBeDisabled();
  recovered = true;
  await dialog.getByRole("button", { exact: true, name: "Refresh promotions" }).click();
  await expect(dialog).toContainText("This action is no longer available");
  await expect(confirm).toBeDisabled();
  expect(posts).toBe(1);
});
