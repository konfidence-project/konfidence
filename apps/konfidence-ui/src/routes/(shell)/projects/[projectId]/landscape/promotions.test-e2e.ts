import { expect, test } from "@playwright/test";
import type { VectorPromotionConfig } from "#lib/konfidence-api/types.ts";
import { signIn } from "../../../../../../e2e/helpers.ts";

const PATH = "/projects/payments-platform/landscape?promotion=flow&embedded=1&custom=retained";
const API = "**/v1/projects/payments-platform/vectorPromotionConfigs";

test("uses the promotions-list presentation for the same promotion in the Landscape panel", async ({
  page,
}, testInfo) => {
  const listPath = "/projects/payments-platform/promotions?promotionId=promo-dev-to-test-2";
  await page.emulateMedia({ reducedMotion: "reduce" });
  await signIn(page, listPath, listPath);
  const panel = page.getByTestId("side-panel");
  await expect(panel.getByRole("list", { name: "Artifact changes" })).toBeVisible();
  const headings = await panel.getByRole("heading").allTextContents();
  const regions = ["Promotion flow", "Promotion information", "Gates", "Promotion changes"];
  const reference = await Promise.all(
    regions.map(async (name) => ({
      name,
      text: (await panel.getByRole("region", { exact: true, name }).textContent()) ?? "",
    })),
  );
  await expect(panel.getByRole("button", { exact: true, name: "Approve" })).toBeEnabled();
  await expect(panel.getByRole("button", { exact: true, name: "Reject" })).toBeEnabled();
  await page.screenshot({
    animations: "disabled",
    path: testInfo.outputPath("promotion-list-reference.png"),
  });

  await page.goto("/projects/payments-platform/landscape?promotion=delivery-vector-dev-to-test");
  await expect(panel.getByRole("list", { name: "Artifact changes" })).toBeVisible();
  await expect(panel.getByRole("heading")).toHaveText(headings);
  await Promise.all(
    reference.map(({ name, text }) =>
      expect(panel.getByRole("region", { exact: true, name })).toHaveText(text),
    ),
  );
  await expect(panel.getByRole("button", { exact: true, name: "Approve" })).toBeEnabled();
  await expect(panel.getByRole("button", { exact: true, name: "Reject" })).toBeEnabled();
  const openInPromotions = panel.getByRole("link", { name: "Open in Promotions" });
  await expect(openInPromotions).toBeVisible();
  await expect(openInPromotions).toHaveAttribute("href", listPath);
  await page.screenshot({
    animations: "disabled",
    path: testInfo.outputPath("landscape-aligned-details.png"),
  });
  await openInPromotions.click();
  await expect(page).toHaveURL(listPath);
  await expect(page.getByRole("heading", { exact: true, name: "Promotions" })).toBeVisible();
  await expect(
    panel.getByRole("heading", { exact: true, name: "promo-dev-to-test-2" }),
  ).toBeVisible();
});

test("shows the open promotion, keeps its completed result visible, and closes when no matching candidate remains", async ({
  page,
}, testInfo) => {
  await page.clock.install();
  const source = { kind: "Stage", landscape: "development", name: "dev" } as const;
  const target = { kind: "Stage", landscape: "test", name: "test" } as const;
  let config: VectorPromotionConfig = {
    id: "flow",
    promotions: [
      { id: "current", sequence: 2, source, status: "Waiting", target, vector: "candidate" },
      {
        id: "old-target",
        sequence: 3,
        source,
        status: "Ready",
        target: { ...target, landscape: "production" },
        vector: "wrong",
      },
    ],
    source,
    target,
  };
  await page.route(API, (route) => route.fulfill({ json: { data: [config] } }));
  await page.route("**/v1/projects/payments-platform/landscapes", (route) =>
    route.fulfill({
      json: {
        data: [
          { id: "development", name: "Development" },
          { id: "test", name: "Test" },
        ],
      },
    }),
  );
  await page.route("**/v1/projects/payments-platform/stages", (route) =>
    route.fulfill({
      json: {
        data: [
          { id: "dev", landscapeId: "development", name: "dev" },
          { id: "test", landscapeId: "test", name: "test" },
        ],
      },
    }),
  );
  await page.route("**/v1/projects/payments-platform/landscapes/test/stages/test", (route) =>
    route.fulfill({
      json: {
        id: "test",
        landscapeId: "test",
        name: "test",
        targetStageVersion: { id: "old", stageGeneration: 1, vector: "baseline" },
      },
    }),
  );
  await page.route("**/v1/projects/payments-platform/vectors/diff?*", (route) =>
    route.fulfill({
      json: {
        components: [
          { changeType: "added", componentName: "landscape-artifact", rightVersion: "1" },
        ],
        left: "baseline",
        right: "candidate",
      },
    }),
  );
  await signIn(page, PATH, PATH);
  const panel = page.getByTestId("side-panel");
  await expect(
    page.getByRole("button", {
      name: "View promotion details from dev to test: Waiting",
    }),
  ).toBeVisible();
  await expect(panel).toContainText("current");
  await expect(panel.getByRole("link", { name: "Open in Promotions" })).toHaveAttribute(
    "href",
    "/projects/payments-platform/promotions?promotionId=current&embedded=1",
  );
  await expect(panel).toContainText("landscape-artifact");
  await expect(panel).not.toContainText("wrong");
  await expect(
    panel.getByRole("heading").filter({ hasText: /^(?:Info|Artifact Changes|Feature Toggles)$/ }),
  ).toHaveText(["Info", "Artifact Changes", "Feature Toggles"]);
  await page.screenshot({ path: testInfo.outputPath("landscape-promotion-layout.png") });
  config = {
    ...config,
    promotions: config.promotions.map((promotion) =>
      promotion.id === "current" ? { ...promotion, status: "Succeeded" } : promotion,
    ),
  };
  await page.clock.runFor(10_000);
  await expect(
    page.getByRole("button", {
      name: "View promotion details from dev to test: Succeeded",
    }),
  ).toBeVisible();
  await expect(panel).toBeVisible();
  await expect(panel).toContainText("current");
  await expect(panel.getByRole("region", { name: "Promotion information" })).toContainText(
    "Succeeded",
  );
  await expect(page).toHaveURL(PATH);
  await page.screenshot({ path: testInfo.outputPath("landscape-promotion-succeeded.png") });
  config = { ...config, promotions: [] };
  await page.clock.runFor(10_000);
  await expect(panel).toBeHidden();
  await expect(
    page.getByRole("img", {
      name: "Promotion from dev to test: No promotions yet",
    }),
  ).toBeVisible();
  await expect(page).toHaveURL("/projects/payments-platform/landscape?embedded=1&custom=retained");
});
