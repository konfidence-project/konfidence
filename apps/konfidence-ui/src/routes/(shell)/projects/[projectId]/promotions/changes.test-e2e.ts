import { expect, test } from "@playwright/test";
import type { VectorDiff } from "#lib/konfidence-api/types.ts";
import { configs } from "./fixtures.ts";
import { API, PATH, openPromotions } from "./helpers.ts";

const STAGE_API = "**/v1/projects/payments-platform/landscapes/production/stages/prod";
const DIFF_API = "**/v1/projects/payments-platform/vectors/diff?*";

test("added and removed feature toggles show one value, while changed toggles retain their transition", async ({
  page,
}) => {
  await page.route(STAGE_API, (route) =>
    route.fulfill({
      json: {
        id: "prod",
        landscapeId: "production",
        name: "prod",
        targetStageVersion: { id: "target", stageGeneration: 1, vector: "baseline" },
      },
    }),
  );
  await page.route(DIFF_API, (route) =>
    route.fulfill({
      json: {
        components: [],
        config: {
          features: [
            { changeType: "added", key: "added-toggle", rightValue: false },
            { changeType: "changed", key: "changed-toggle", leftValue: false, rightValue: true },
            { changeType: "removed", key: "removed-toggle", leftValue: true },
          ],
        },
        left: "baseline",
        right: "vector-a-waiting",
      },
    }),
  );
  await openPromotions(page, `${PATH}?promotionId=a-waiting`);
  const rows = page
    .getByTestId("side-panel")
    .getByRole("list", { name: "Feature changes" })
    .getByRole("listitem");
  await expect(rows.nth(0)).toHaveText("Added added-toggle New value: Off");
  await expect(rows.nth(1)).toHaveText("Changed changed-toggle Previous value: Off New value: On");
  await expect(rows.nth(2)).toHaveText("Removed removed-toggle Previous value: On");
});

for (const width of [390, 1200]) {
  for (const mode of ["light", "dark"] as const) {
    test(`changes and value popovers remain contained at ${width}px in ${mode} mode`, async ({
      page,
    }, testInfo) => {
      await page.setViewportSize({ height: 844, width });
      await page.emulateMedia({ colorScheme: mode, reducedMotion: "reduce" });
      await page.route(STAGE_API, (route) =>
        route.fulfill({
          json: {
            id: "prod",
            landscapeId: "production",
            name: "prod",
            targetStageVersion: {
              id: "target",
              stageGeneration: 1,
              vector: "registry.example.com//delivery-vector:1.0",
            },
          },
        }),
      );
      await page.route(DIFF_API, (route) =>
        route.fulfill({
          json: {
            components: [
              {
                changeType: "added",
                componentName: "example.com/checkout-service",
                rightVersion: "1.0",
              },
              {
                changeType: "changed",
                componentName: "example.com/payment-service",
                leftVersion: "1.0",
                rightVersion: "2.0",
              },
              {
                changeType: "removed",
                componentName: "example.com/legacy-adapter",
                leftVersion: "0.9",
              },
            ],
            config: {
              features: [
                { changeType: "changed", key: "new-search", leftValue: false, rightValue: true },
                {
                  changeType: "changed",
                  key: "rollout",
                  leftValue: { regions: ["us"] },
                  rightValue: {
                    description: "Long configuration value ".repeat(20),
                    enabled: true,
                    regions: ["us", "eu"],
                  },
                },
              ],
            },
            left: "registry.example.com//delivery-vector:1.0",
            right: "vector-a-waiting",
          },
        }),
      );
      await openPromotions(page, `${PATH}?promotionId=a-waiting`);
      const panel = page.getByTestId("side-panel");
      await panel.getByRole("list", { name: "Feature changes" }).scrollIntoViewIfNeeded();
      await expect(
        panel
          .getByRole("heading")
          .filter({ hasText: /^(?:Info|Artifact Changes|Feature Toggles)$/ }),
      ).toHaveText(["Info", "Artifact Changes", "Feature Toggles"]);
      expect(await panel.evaluate((element) => element.scrollWidth <= element.clientWidth)).toBe(
        true,
      );
      await page.screenshot({ path: testInfo.outputPath(`changes-${mode}-${width}.png`) });
      await page.getByRole("button", { name: "View new value of rollout" }).click();
      const popover = page.getByRole("dialog", { name: "New value of rollout" });
      await expect(popover).toBeVisible();
      // Visibility can precede the anchored position's first layout update.
      await expect
        .poll(async () => {
          const position = await popover.boundingBox();
          return position?.y;
        })
        .toBeGreaterThanOrEqual(0);
      const bounds = await popover.boundingBox();
      expect(bounds!.x).toBeGreaterThanOrEqual(0);
      expect(bounds!.y).toBeGreaterThanOrEqual(0);
      expect(bounds!.x + bounds!.width).toBeLessThanOrEqual(width);
      expect(bounds!.y + bounds!.height).toBeLessThanOrEqual(844);
      expect(await popover.evaluate((element) => element.scrollWidth <= element.clientWidth)).toBe(
        true,
      );
      await page.screenshot({ path: testInfo.outputPath(`value-${mode}-${width}.png`) });
    });
  }
}

test("a failed target refresh does not present cached empty changes as a current successful comparison", async ({
  page,
}) => {
  await page.clock.install();
  let failed = false;
  await page.route(STAGE_API, (route) =>
    failed
      ? route.fulfill({ json: { error: { message: "Forbidden" } }, status: 403 })
      : route.fulfill({
          json: {
            id: "prod",
            landscapeId: "production",
            name: "prod",
            targetStageVersion: { id: "target", stageGeneration: 1, vector: "baseline" },
          },
        }),
  );
  await page.route(DIFF_API, (route) =>
    route.fulfill({ json: { components: [], left: "baseline", right: "vector-a-waiting" } }),
  );
  await openPromotions(page, `${PATH}?promotionId=a-waiting`);
  const panel = page.getByTestId("side-panel");
  await expect(panel).toContainText("No artifact changes.");
  failed = true;
  await page.clock.runFor(10_000);
  await expect(panel).toContainText("You do not have access to the target stage.");
  await expect(panel).not.toContainText("No artifact changes.");
  await expect(panel.getByRole("region", { name: "Promotion information" })).toBeVisible();
  failed = false;
  await panel.getByRole("button", { name: "Retry comparison" }).click();
  await expect(panel).toContainText("No artifact changes.");
});

test("opens complete structured old/new values in separate accessible popovers inside the mobile panel", async ({
  page,
}) => {
  await page.setViewportSize({ height: 844, width: 390 });
  await page.route(STAGE_API, (route) =>
    route.fulfill({
      json: {
        id: "prod",
        landscapeId: "production",
        name: "prod",
        targetStageVersion: { id: "target", stageGeneration: 2, vector: "old" },
      },
    }),
  );
  const fullValue = { data: "complete-value-".repeat(30), enabled: false };
  await page.route(DIFF_API, (route) =>
    route.fulfill({
      json: {
        components: [],
        config: {
          features: [
            {
              changeType: "changed",
              key: "structured",
              leftValue: { enabled: true },
              rightValue: fullValue,
            },
          ],
        },
        left: "old",
        right: "vector-a-waiting",
      },
    }),
  );
  await openPromotions(page, `${PATH}?promotionId=a-waiting`);
  const trigger = page.getByRole("button", { exact: true, name: "View new value of structured" });
  await trigger.click();
  const popover = page.getByRole("dialog", { exact: true, name: "New value of structured" });
  await expect(popover).toBeVisible();
  expect(await popover.locator("pre").textContent()).toBe(JSON.stringify(fullValue, null, 2));
  await page.keyboard.press("Escape");
  await expect(popover).toBeHidden();
  await expect(page.getByTestId("side-panel")).toBeVisible();
  await expect(trigger).toBeFocused();
  await page
    .getByRole("button", { exact: true, name: "View previous value of structured" })
    .click();
  await expect(page.getByRole("dialog", { name: "Previous value of structured" })).toContainText(
    '"enabled": true',
  );
});

test("shows API changes against the desired target, not its active vector or the current source", async ({
  page,
}) => {
  await page.route(STAGE_API, (route) =>
    route.fulfill({
      json: {
        activeStageVersion: { id: "active", stageGeneration: 1, vector: "active-target" },
        id: "prod",
        landscapeId: "production",
        name: "prod",
        targetStageVersion: { id: "target", stageGeneration: 2, vector: "desired-target" },
      },
    }),
  );
  const diff: VectorDiff = {
    components: [
      {
        changeType: "changed",
        componentName: "payment-service",
        leftVersion: "2.0",
        rightVersion: "1.0",
      },
    ],
    config: {
      features: [{ changeType: "changed", key: "search", leftValue: false, rightValue: true }],
    },
    left: "desired-target",
    right: "vector-a-waiting",
  };
  const requests: URL[] = [];
  await page.route(DIFF_API, (route) => {
    requests.push(new URL(route.request().url()));
    return route.fulfill({ json: diff });
  });
  await openPromotions(page, `${PATH}?promotionId=a-waiting`);
  const panel = page.getByTestId("side-panel");
  await expect(panel.getByRole("list", { name: "Artifact changes" })).toContainText(
    "payment-service",
  );
  await expect(panel.getByRole("list", { name: "Artifact changes" })).toContainText(
    "Previous value: 2.0",
  );
  await expect(panel.getByRole("list", { name: "Feature changes" })).toContainText(
    "Changed search Previous value: Off",
  );
  expect(requests[0].searchParams.get("left")).toBe("desired-target");
  expect(requests[0].searchParams.get("right")).toBe("vector-a-waiting");
  const changes = panel.getByRole("region", { exact: true, name: "Promotion changes" });
  await expect(changes).not.toContainText("Current comparison");
  await expect(changes).not.toContainText("historical record");
  await expect(changes).not.toContainText("desired-target");
  await expect(changes).not.toContainText("vector-a-waiting");
});

test("interacting with a portalled value on desktop does not dismiss its owning panel", async ({
  page,
}) => {
  await page.route(STAGE_API, (route) =>
    route.fulfill({
      json: {
        id: "prod",
        landscapeId: "production",
        name: "prod",
        targetStageVersion: { id: "target", stageGeneration: 1, vector: "old" },
      },
    }),
  );
  await page.route(DIFF_API, (route) =>
    route.fulfill({
      json: {
        components: [],
        config: { features: [{ changeType: "added", key: "object", rightValue: { value: 1 } }] },
        left: "old",
        right: "vector-a-waiting",
      },
    }),
  );
  await openPromotions(page, `${PATH}?promotionId=a-waiting`);
  const trigger = page.getByRole("button", { name: "View new value of object" });
  await trigger.focus();
  await page.keyboard.press("Enter");
  const popover = page.getByRole("dialog", { name: "New value of object" });
  await popover.locator("pre").click();
  await expect(page.getByTestId("side-panel")).toBeVisible();
  await popover.getByRole("button", { name: "Close value" }).click();
  await expect(popover).toBeHidden();
  await expect(page.getByTestId("side-panel")).toBeVisible();
});

for (const hasActive of [false, true]) {
  test(`a missing target version needs no retry or invented baseline and recovers through polling (active: ${hasActive})`, async ({
    page,
  }) => {
    await page.clock.install({ time: new Date("2026-01-01T00:00:00Z") });
    await page.clock.pauseAt(new Date("2026-01-01T00:00:01Z"));
    let hasTarget = false;
    let diffs = 0;
    await page.route(STAGE_API, (route) =>
      route.fulfill({
        json: {
          id: "prod",
          landscapeId: "production",
          name: "prod",
          ...(hasActive
            ? { activeStageVersion: { id: "active", stageGeneration: 1, vector: "active" } }
            : {}),
          ...(hasTarget
            ? { targetStageVersion: { id: "target", stageGeneration: 2, vector: "desired" } }
            : {}),
        },
      }),
    );
    await page.route(DIFF_API, (route) => {
      diffs += 1;
      return route.fulfill({
        json: { components: [], left: "desired", right: "vector-a-waiting" },
      });
    });
    await openPromotions(page, `${PATH}?promotionId=a-waiting`);
    const changes = page.getByRole("region", { exact: true, name: "Promotion changes" });
    await expect(changes).toContainText("No comparison baseline yet.");
    await expect(changes).toContainText(
      "Changes will be available once the target stage has a resolved target version.",
    );
    await expect(changes.getByRole("button")).toHaveCount(0);
    await expect(changes.getByRole("alert")).toHaveCount(0);
    expect(diffs).toBe(0);
    await expect(changes).not.toContainText("No artifact changes.");
    hasTarget = true;
    await page.clock.runFor(10_000);
    await expect(changes).toContainText("No artifact changes.");
    await expect(changes).toContainText("No feature changes.");
    await expect(changes).not.toContainText("No comparison baseline yet.");
    expect(diffs).toBe(1);
  });
}

for (const [status, message] of [
  [403, "You do not have access to the target stage."],
  [404, "The target stage was not found."],
  [503, "The comparison target could not be loaded."],
] as const) {
  test(`a target loading error keeps comparison retry available (${status})`, async ({ page }) => {
    let failed = true;
    await page.route(STAGE_API, (route) =>
      failed
        ? route.fulfill({ json: { error: { message: "Unavailable" } }, status })
        : route.fulfill({
            json: {
              id: "prod",
              landscapeId: "production",
              name: "prod",
              targetStageVersion: { id: "target", stageGeneration: 1, vector: "baseline" },
            },
          }),
    );
    await page.route(DIFF_API, (route) =>
      route.fulfill({ json: { components: [], left: "baseline", right: "vector-a-waiting" } }),
    );
    await openPromotions(page, `${PATH}?promotionId=a-waiting`);
    const changes = page.getByRole("region", { exact: true, name: "Promotion changes" });
    await expect(changes.getByRole("alert")).toHaveText(message);
    await expect(changes).not.toContainText("No comparison baseline yet.");
    failed = false;
    await changes.getByRole("button", { name: "Retry comparison" }).click();
    await expect(changes).toContainText("No artifact changes.");
    await expect(changes.getByRole("alert")).toHaveCount(0);
  });
}

test("keeps information visible on content failure and retries without showing a false empty diff", async ({
  page,
}) => {
  let failed = true;
  await page.route(STAGE_API, (route) =>
    route.fulfill({
      json: {
        id: "prod",
        landscapeId: "production",
        name: "prod",
        targetStageVersion: { id: "old", stageGeneration: 1, vector: "baseline" },
      },
    }),
  );
  await page.route(DIFF_API, (route) =>
    failed
      ? route.fulfill({ json: { error: { message: "Not found" } }, status: 404 })
      : route.fulfill({ json: { components: [], left: "baseline", right: "vector-a-waiting" } }),
  );
  await openPromotions(page, `${PATH}?promotionId=a-waiting`);
  const panel = page.getByTestId("side-panel");
  await expect(panel).toContainText("Vector content is not available");
  await expect(panel.getByRole("region", { name: "Promotion information" })).toContainText(
    "a-waiting",
  );
  await expect(panel).not.toContainText("No feature changes.");
  failed = false;
  await panel.getByRole("button", { name: "Retry changes" }).click();
  await expect(panel).toContainText("No feature changes.");
});

test("retrying promotion configs does not refetch an unchanged target stage", async ({ page }) => {
  await page.clock.install({ time: new Date("2026-01-01T00:00:00Z") });
  await page.clock.pauseAt(new Date("2026-01-01T00:00:01Z"));
  let left = "baseline-1";
  let stages = 0;
  await page.route(STAGE_API, (route) => {
    stages += 1;
    return route.fulfill({
      json: {
        id: "prod",
        landscapeId: "production",
        name: "prod",
        targetStageVersion: { id: "target", stageGeneration: 1, vector: left },
      },
    });
  });
  await page.route(DIFF_API, (route) => {
    const basis = new URL(route.request().url()).searchParams.get("left")!;
    return route.fulfill({
      json: {
        components: [{ changeType: "added", componentName: basis, rightVersion: "1" }],
        left: basis,
        right: "vector-a-waiting",
      },
    });
  });
  await openPromotions(page, `${PATH}?promotionId=a-waiting`);
  const panel = page.getByTestId("side-panel");
  const changes = panel.getByRole("list", { name: "Artifact changes" });
  await expect(changes).toContainText("baseline-1");
  expect(stages).toBe(1);

  const refreshed = structuredClone(configs);
  refreshed[1].promotions[1].gates = [
    {
      setBy: "refreshed@example.com",
      state: "Pending",
      type: "explicit-approval.konfidence.cloud",
    },
  ];
  let failed = true;
  await page.route(API, (route) =>
    failed
      ? route.fulfill({ json: { error: { message: "Unavailable" } }, status: 503 })
      : route.fulfill({ json: { data: refreshed } }),
  );
  left = "baseline-2";
  await page.clock.runFor(10_000);
  await expect(page.getByRole("alert")).toContainText("Could not refresh promotions.");
  await expect(changes).toContainText("baseline-2");
  expect(stages).toBe(2);

  // Retry after the target poll has settled, so in-flight deduplication cannot
  // hide a redundant stage fetch caused by the new promotion object.
  failed = false;
  await page.getByRole("button", { exact: true, name: "Retry" }).click();
  await expect(panel.getByRole("region", { name: "Promotion information" })).toContainText(
    "refreshed@example.com",
  );
  expect(stages).toBe(2);
});

test("refreshes the live basis without refetching unchanged vectors and stops target polling when closed", async ({
  page,
}) => {
  await page.clock.install({ time: new Date("2026-01-01T00:00:00Z") });
  await page.clock.pauseAt(new Date("2026-01-01T00:00:01Z"));
  let left = "baseline-1";
  let stages = 0;
  const compared: string[] = [];
  await page.route(STAGE_API, (route) => {
    stages += 1;
    return route.fulfill({
      json: {
        id: "prod",
        landscapeId: "production",
        name: "prod",
        targetStageVersion: { id: "target", stageGeneration: 1, vector: left },
      },
    });
  });
  await page.route(DIFF_API, (route) => {
    const basis = new URL(route.request().url()).searchParams.get("left")!;
    compared.push(basis);
    return route.fulfill({
      json: {
        components: [{ changeType: "added", componentName: basis, rightVersion: "1" }],
        left: basis,
        right: "vector-a-waiting",
      },
    });
  });
  await openPromotions(page, `${PATH}?promotionId=a-waiting`);
  const panel = page.getByTestId("side-panel");
  await expect(panel.getByRole("list", { name: "Artifact changes" })).toContainText("baseline-1");
  await page.clock.runFor(10_000);
  await expect.poll(() => stages).toBe(2);
  expect(compared).toEqual(["baseline-1"]);
  left = "baseline-2";
  await page.clock.runFor(10_000);
  await expect(panel.getByRole("list", { name: "Artifact changes" })).toContainText("baseline-2");
  expect(compared).toEqual(["baseline-1", "baseline-2"]);
  await panel.getByTestId("side-panel-close").click();
  await expect(panel).toBeHidden();
  const closed = stages;
  await page.clock.runFor(20_000);
  expect(stages).toBe(closed);
});

test("a late response for the old selection cannot replace the new promotion's changes", async ({
  page,
}) => {
  let release: (() => void) | undefined = undefined;
  await page.route(STAGE_API, (route) =>
    route.fulfill({
      json: {
        id: "prod",
        landscapeId: "production",
        name: "prod",
        targetStageVersion: { id: "old", stageGeneration: 1, vector: "baseline" },
      },
    }),
  );
  await page.route(DIFF_API, async (route) => {
    const right = new URL(route.request().url()).searchParams.get("right")!;
    if (right === "vector-a-waiting") {
      await new Promise<void>((resolve) => {
        release = resolve;
      });
    }
    await route
      .fulfill({
        json: {
          components: [{ changeType: "added", componentName: right, rightVersion: "1" }],
          left: "baseline",
          right,
        },
      })
      .catch(() => undefined);
  });
  await openPromotions(page, `${PATH}?promotionId=a-waiting`);
  await expect.poll(() => Boolean(release)).toBe(true);
  await page.getByRole("button", { exact: true, name: "View promotion a-history" }).click();
  const changes = page.getByTestId("side-panel").getByRole("list", { name: "Artifact changes" });
  await expect(changes).toContainText("vector-a-history");
  const response = page.waitForResponse(
    (result) => new URL(result.url()).searchParams.get("right") === "vector-a-waiting",
  );
  release!();
  await response;
  await page.evaluate(
    () =>
      new Promise<void>((resolve) =>
        requestAnimationFrame(() => requestAnimationFrame(() => resolve())),
      ),
  );
  await expect(changes).not.toContainText("vector-a-waiting");
});
