import { expect, test } from "@playwright/test";
import { signIn } from "../../../../../../e2e/helpers.ts";
import { configs } from "./fixtures.ts";
import { API, PATH } from "./helpers.ts";

for (const scenario of [
  { attempts: 1, message: "The request was not accepted", status: 400 },
  { attempts: 1, message: "You do not have access to this project", status: 403 },
  { attempts: 1, message: "The promotion or project was not found", status: 404 },
  { attempts: 3, message: "The promotion changed concurrently", status: 409 },
  { attempts: 1, message: "This action is no longer allowed", status: 422 },
  { attempts: 1, message: "The outcome is unknown", status: 500 },
]) {
  test(`recovers manually from ${scenario.status} even when the control refresh fails`, async ({
    page,
  }) => {
    let requests = 0;
    let recover = false;
    await page.route(API, (route) =>
      route.fulfill(
        requests && !recover ? { body: "unavailable", status: 503 } : { json: { data: configs } },
      ),
    );
    await page.route("**/vectorPromotions/a-waiting/approve", (route) => {
      requests += 1;
      return route.fulfill(recover ? { status: 204 } : { body: "", status: scenario.status });
    });
    const path = `${PATH}?promotionId=a-waiting`;
    await signIn(page, path, path);
    const approve = page
      .getByTestId("side-panel")
      .getByRole("button", { exact: true, name: "Approve" });
    await approve.click();
    await expect(page.getByRole("alert").filter({ hasText: scenario.message })).toBeVisible();
    if (scenario.status < 404) {
      await expect(approve).toBeEnabled();
    }
    expect(requests).toBe(scenario.attempts);
    if (scenario.status >= 404) {
      await expect(
        page.getByRole("alert").filter({ hasText: "Could not refresh promotions" }),
      ).toBeVisible();
      await expect(approve).toBeDisabled();
    }
    recover = true;
    if (scenario.status >= 404) {
      await page
        .getByRole("alert")
        .filter({ hasText: "Could not refresh promotions" })
        .getByRole("button", { name: "Retry" })
        .click();
      await expect(approve).toBeEnabled();
    }
    await approve.click();
    await expect(
      page.getByRole("status").filter({ hasText: "Promotion a-waiting approved." }),
    ).toBeVisible();
    await expect(approve).toBeEnabled();
    expect(requests).toBe(scenario.attempts + 1);
  });
}

test("keeps the reason after a failed decision and permits correcting and resubmitting it", async ({
  page,
}) => {
  await page.route(API, (route) => route.fulfill({ json: { data: configs } }));
  let requests = 0;
  await page.route("**/vectorPromotions/a-waiting/reject", (route) => {
    requests += 1;
    if (requests === 1) {
      return route.fulfill({
        json: { error: { code: "400", message: "Bad Request" } },
        status: 400,
      });
    }
    expect(route.request().postDataJSON()).toEqual({ reason: "Corrected reason" });
    return route.fulfill({ status: 204 });
  });
  const path = `${PATH}?promotionId=a-waiting`;
  await signIn(page, path, path);
  await page.getByTestId("side-panel").getByRole("button", { exact: true, name: "Reject" }).click();
  const dialog = page.getByRole("dialog", { name: "Reject promotion" });
  const reason = dialog.getByLabel("Reason", { exact: true });
  await reason.fill("Original reason");
  await dialog.getByRole("button", { exact: true, name: "Reject promotion" }).click();
  await expect(dialog.getByRole("alert")).toContainText("Check the reason");
  await expect(reason).toHaveValue("Original reason");
  await expect(dialog.getByRole("button", { exact: true, name: "Cancel" })).toBeEnabled();
  await reason.fill("Corrected reason");
  await dialog.getByRole("button", { exact: true, name: "Reject promotion" }).click();
  await expect(dialog).toHaveCount(0);
  await expect(page.getByRole("status").filter({ hasText: "Rejection recorded" })).toBeVisible();
});

test("keeps an accepted decision locked after a failed refresh until a successful data match", async ({
  page,
}) => {
  let accepted = false;
  let recovered = false;
  const current = structuredClone(configs);
  let finishRefresh = () => {};
  const refresh = new Promise<void>((resolve) => {
    finishRefresh = resolve;
  });
  await page.route(API, async (route) => {
    if (!accepted) {
      return route.fulfill({ json: { data: configs } });
    }
    await refresh;
    return route.fulfill(
      recovered ? { json: { data: current } } : { body: "Unavailable", status: 503 },
    );
  });
  await page.route("**/vectorPromotions/a-waiting/approve", (route) => {
    accepted = true;
    return route.fulfill({ status: 204 });
  });
  const path = `${PATH}?promotionId=a-waiting`;
  await signIn(page, path, path);
  const approve = page
    .getByTestId("side-panel")
    .getByRole("button", { exact: true, name: "Approve" });
  await approve.click();
  const success = page.getByRole("status").filter({ hasText: "Promotion a-waiting approved." });
  await expect(success).toBeVisible();
  await expect(approve).toBeDisabled();
  finishRefresh();
  await expect(
    page.getByRole("alert").filter({ hasText: "Could not refresh promotions" }),
  ).toBeVisible();
  await expect(success).toBeVisible();
  await expect(approve).toBeDisabled();
  recovered = true;
  current[1].promotions[1].gates = [
    { state: "Satisfied", type: "explicit-approval.konfidence.cloud" },
  ];
  await page
    .locator("[data-promotion-feedback]")
    .getByRole("button", { name: "Refresh promotions" })
    .click();
  await expect(
    page.getByTestId("side-panel").getByRole("button", { exact: true, name: "Revoke approval" }),
  ).toBeEnabled();
});

test("does not replay a lost response and reconciles a recorded rejection", async ({ page }) => {
  await page.clock.install();
  const current = structuredClone(configs);
  let requests = 0;
  await page.route(API, (route) => route.fulfill({ json: { data: current } }));
  await page.route("**/vectorPromotions/a-waiting/reject", async (route) => {
    requests += 1;
    current[1].promotions[1].override = {
      reason: "Known issue",
      setAt: "2026-12-04T09:00:00Z",
      setBy: "operator",
      type: "Reject",
    };
    await route.abort("failed");
  });
  const path = `${PATH}?promotionId=a-waiting`;
  await signIn(page, path, path);
  await page.getByTestId("side-panel").getByRole("button", { exact: true, name: "Reject" }).click();
  const dialog = page.getByRole("dialog", { name: "Reject promotion" });
  await dialog.getByLabel("Reason", { exact: true }).fill("Known issue");
  await dialog.getByRole("button", { exact: true, name: "Reject promotion" }).click();
  await expect(dialog.getByRole("alert")).toContainText("The outcome is unknown");
  await expect(dialog).toContainText("This action is no longer available");
  await expect(dialog.getByRole("button", { exact: true, name: "Cancel" })).toBeEnabled();
  await page.clock.runFor(20_000);
  expect(requests).toBe(1);
  await dialog.getByRole("button", { exact: true, name: "Cancel" }).click();
  await expect(page.getByRole("region", { name: "Operator decision" })).toContainText(
    "Known issue",
  );
});

test("uses the existing expired-session flow on a mutation 401", async ({ page }) => {
  await page.route(API, (route) => route.fulfill({ json: { data: configs } }));
  await page.route("**/vectorPromotions/a-waiting/approve", (route) =>
    route.fulfill({ json: { error: { code: "401", message: "Unauthorized" } }, status: 401 }),
  );
  const path = `${PATH}?promotionId=a-waiting`;
  await signIn(page, path, path);
  await page
    .getByTestId("side-panel")
    .getByRole("button", { exact: true, name: "Approve" })
    .click();
  await expect(page).toHaveURL(/\/login\?returnTo=/);
  await expect(page.getByText("Promotion a-waiting approved.", { exact: true })).toHaveCount(0);
});

for (const outcome of [204, 422]) {
  test(`replays the reason only for a safe 409 and handles the subsequent ${outcome}`, async ({
    page,
  }) => {
    const current = structuredClone(configs);
    let requests = 0;
    await page.route(API, (route) => route.fulfill({ json: { data: current } }));
    await page.route("**/vectorPromotions/a-waiting/reject", (route) => {
      requests += 1;
      expect(route.request().postDataJSON()).toEqual({ reason: "Requested reason" });
      if (requests === 1) {
        return route.fulfill({ body: "", status: 409 });
      }
      if (outcome === 204) {
        current[1].promotions[1].override = {
          reason: "Already recorded reason",
          setAt: "2026-12-04T09:00:00Z",
          setBy: "another-operator",
          type: "Reject",
        };
      } else {
        current[1].promotions[1].status = "Succeeded";
      }
      return route.fulfill({ body: "", status: outcome });
    });
    const path = `${PATH}?promotionId=a-waiting`;
    await signIn(page, path, path);
    await page
      .getByTestId("side-panel")
      .getByRole("button", { exact: true, name: "Reject" })
      .click();
    const dialog = page.getByRole("dialog", { name: "Reject promotion" });
    await dialog.getByLabel("Reason", { exact: true }).fill("Requested reason");
    await dialog.getByRole("button", { exact: true, name: "Reject promotion" }).click();
    if (outcome === 204) {
      await expect(dialog).toHaveCount(0);
      const decision = page.getByRole("region", { name: "Operator decision" });
      await expect(decision).toContainText("Already recorded reason");
      await expect(decision).toContainText("another-operator");
      await expect(decision).not.toContainText("Requested reason");
    } else {
      await expect(dialog.getByRole("alert")).toContainText("This action is no longer allowed");
      await expect(dialog).toContainText("This action is no longer available");
      await expect(dialog.getByLabel("Reason", { exact: true })).toHaveValue("Requested reason");
    }
    expect(requests).toBe(2);
  });
}
