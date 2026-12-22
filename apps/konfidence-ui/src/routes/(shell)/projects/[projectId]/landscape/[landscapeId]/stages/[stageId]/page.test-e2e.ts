import { expect, test } from "@playwright/test";
import type { Locator, Page, Route } from "@playwright/test";
import type { Stage } from "#lib/konfidence-api/types.ts";
import { signIn } from "../../../../../../../../../e2e/helpers";

const PROJECT_ID = "payments-platform";
const LANDSCAPE_PATH = `/projects/${PROJECT_ID}/landscape`;
const CONTENT_API = `**/api/v1/projects/${PROJECT_ID}/vectors/content*`;
const ARTIFACT_DEPLOYMENTS_API = `**/api/v1/projects/${PROJECT_ID}/artifactDeployments*`;
const VECTOR_REPOSITORY = "https://bp.common.repositories.cloud.sap/konfidence";
const COMPONENT_PREFIX = "github.com/konfidence-project/example-app";
const API = `${COMPONENT_PREFIX}/payments-api`;
const UI = `${COMPONENT_PREFIX}/payments-ui`;
const WORKER = `${COMPONENT_PREFIX}/payments-worker`;
const V29 = "2026.9.29-201426000Z";
const V23 = "2026.9.23-110000000Z";
const vectorRef = (version: string): string => `${VECTOR_REPOSITORY}//delivery-vector:${version}`;

const stagePath = (landscapeId: string, stageId: string): string =>
  `${LANDSCAPE_PATH}/${landscapeId}/stages/${stageId}`;

const openStagePanel = async (
  page: Page,
  stageName: string,
  landscapeName = "Development",
): Promise<Locator> => {
  await signIn(page, LANDSCAPE_PATH, LANDSCAPE_PATH);
  await page
    .getByRole("link", { name: `View details for stage ${stageName} in ${landscapeName}` })
    .click();
  const panel = page.getByRole("dialog", { name: stageName });
  await expect(panel).toBeVisible();
  return panel;
};

const versionCard = (scope: Locator | Page, role: "Target" | "Active"): Locator =>
  scope
    .getByRole("group", { name: "Select stage version" })
    .getByRole("button", { name: new RegExp(`^${role} version`) });

const artifactsRegion = (scope: Locator): Locator =>
  scope.getByRole("region", { name: /^Artifacts/ });

const expectArtifacts = async (
  scope: Locator,
  expected: readonly (readonly [name: string, version: string, status: string])[],
): Promise<void> => {
  const rows = artifactsRegion(scope).getByRole("listitem");
  await expect(rows).toHaveCount(expected.length);
  await Promise.all(
    expected.flatMap(([name, version, status], index) => {
      const row = rows.nth(index);
      return [
        expect(row).toContainText(name),
        expect(row).toContainText(version),
        expect(row).toContainText(status),
      ];
    }),
  );
};

const contentRequests = (page: Page): string[][] => {
  const refs: string[][] = [];
  page.on("request", (request) => {
    const url = new URL(request.url());
    if (url.pathname.endsWith(`/projects/${PROJECT_ID}/vectors/content`)) {
      refs.push(url.searchParams.getAll("refs"));
    }
  });
  return refs;
};

test.describe("stage panel", () => {
  test("selects the target version and the overview tab by default", async ({ page }) => {
    const refs = contentRequests(page);
    const panel = await openStagePanel(page, "dev-eu10");

    await expect(versionCard(panel, "Target")).toHaveAttribute("aria-pressed", "true");
    await expect(versionCard(panel, "Active")).toHaveAttribute("aria-pressed", "false");
    await expect(versionCard(panel, "Target")).toContainText("Desired state");
    await expect(versionCard(panel, "Target")).toContainText("dev-eu10-v6");
    await expect(versionCard(panel, "Target")).toContainText(`${V29} · Gen 6`);
    await expect(versionCard(panel, "Target")).toContainText("Deploying vector");
    await expect(versionCard(panel, "Active")).toContainText("Serving traffic");
    await expect(versionCard(panel, "Active")).toContainText(`${V23} · Gen 5`);
    await expect(versionCard(panel, "Active")).toContainText("Ready");
    await expect(panel.getByText("≠ Different versions")).toBeVisible();
    await expect(panel.getByTestId("stage-version-context")).toHaveText(
      "Viewing Target version · Desired state",
    );
    await expect(panel.getByRole("tab", { name: "Overview" })).toHaveAttribute(
      "aria-selected",
      "true",
    );
    const overview = panel.getByRole("tabpanel", { name: "Overview" });
    await expect(overview.getByText("dev-eu10-v6", { exact: true })).toBeVisible();
    await expect(overview.getByText(vectorRef(V29), { exact: true })).toBeVisible();
    await expect(panel.getByRole("tab")).toHaveText(["Overview", "Vector", "Artifacts"]);
    expect(refs).toEqual([]);
  });

  test("keeps the selected tab when switching between target and active", async ({ page }) => {
    const panel = await openStagePanel(page, "dev-eu10");
    await panel.getByRole("tab", { name: "Vector" }).click();
    await expect(panel.getByTestId("vectordeployment-detail-id")).toHaveText("dev-eu10-v6");

    await versionCard(panel, "Active").click();

    await expect(versionCard(panel, "Active")).toHaveAttribute("aria-pressed", "true");
    await expect(versionCard(panel, "Target")).toHaveAttribute("aria-pressed", "false");
    await expect(panel.getByRole("tab", { name: "Vector" })).toHaveAttribute(
      "aria-selected",
      "true",
    );
    await expect(panel.getByTestId("vectordeployment-detail-id")).toHaveText("dev-eu10-v5");
    await expect(panel.getByTestId("stage-version-context")).toHaveText(
      "Viewing Active version · Serving traffic",
    );
  });

  test("marks a shared target and active version", async ({ page }) => {
    const panel = await openStagePanel(page, "dev-us30");

    await expect(panel.getByText("= Same version")).toBeVisible();
    await expect(panel.getByTestId("stage-version-context")).toHaveText(
      "Viewing Target version · Desired state · Also Active",
    );
    await versionCard(panel, "Active").click();
    await expect(panel.getByTestId("stage-version-context")).toHaveText(
      "Viewing Active version · Serving traffic · Also Target",
    );
  });

  for (const activeResult of ["loaded", "error"] as const) {
    test(`clears the active deployment's ${activeResult} state when selecting a pending target`, async ({
      page,
    }) => {
      await page.route(`**/v1/projects/${PROJECT_ID}/stages`, async (route) => {
        const response = await route.fetch();
        const body: { data: Stage[] } = await response.json();
        const stage = body.data.find(({ id }) => id === "dev-eu10")!;
        stage.targetStageVersion!.vectorDeploymentId = null;
        stage.targetStageVersion!.status = "PendingDeployment";
        await route.fulfill({ json: body });
      });
      let requests = 0;
      await page.route(
        `**/v1/projects/${PROJECT_ID}/landscapes/development/vectorDeployments/dev-eu10-v5`,
        async (route) => {
          requests += 1;
          await (activeResult === "error"
            ? route.fulfill({ json: { error: { code: "500", message: "Boom" } }, status: 500 })
            : route.fallback());
        },
      );
      const panel = await openStagePanel(page, "dev-eu10");
      await versionCard(panel, "Active").click();
      await panel.getByRole("tab", { name: "Vector" }).click();
      await (activeResult === "error"
        ? expect(panel.getByText("Vector deployment could not be loaded")).toBeVisible()
        : expect(panel.getByTestId("vectordeployment-detail-id")).toHaveText("dev-eu10-v5"));

      await versionCard(panel, "Target").click();

      await expect(panel.getByRole("tab", { name: "Vector" })).toHaveAttribute(
        "aria-selected",
        "true",
      );
      await expect(panel.getByText("No vector deployment", { exact: true })).toBeVisible();
      await expect(panel.getByTestId("vectordeployment-detail-id")).toHaveCount(0);
      await expect(panel.getByRole("button", { name: "Retry" })).toHaveCount(0);
      expect(requests).toBe(1);
    });
  }

  test("shows a pending target without an active version as not deployed", async ({ page }) => {
    const deploymentRequests: string[] = [];
    page.on("request", (request) => {
      if (new URL(request.url()).pathname.endsWith("/artifactDeployments")) {
        deploymentRequests.push(request.url());
      }
    });
    const panel = await openStagePanel(page, "DEV-canary");

    await expect(versionCard(panel, "Active")).toBeDisabled();
    await expect(versionCard(panel, "Active")).toContainText("No active version yet");
    await expect(versionCard(panel, "Target")).toContainText("Pending deployment");
    await expect(panel.getByText(/Same version|Different versions/)).toHaveCount(0);
    await panel.getByRole("tab", { name: "Vector" }).click();
    await expect(panel.getByText("No vector deployment", { exact: true })).toBeVisible();

    await panel.getByRole("tab", { name: "Artifacts" }).click();

    await expectArtifacts(panel, [
      [API, V29, "Not deployed"],
      [UI, V29, "Not deployed"],
      [WORKER, V23, "Not deployed"],
    ]);
    await expect(panel.getByRole("link", { name: "View in Artifact Deployments" })).toHaveCount(0);
    expect(deploymentRequests).toEqual([]);
  });

  test("shows an empty state for a stage without versions", async ({ page }) => {
    const panel = await openStagePanel(page, "dev-new");

    await expect(panel.getByText("No stage versions yet")).toBeVisible();
    await expect(panel.getByRole("group", { name: "Select stage version" })).toHaveCount(0);
    await expect(panel.getByRole("tablist")).toHaveCount(0);
  });

  test("lists the artifacts of the target and the active version", async ({ page }) => {
    const panel = await openStagePanel(page, "dev-eu10");

    await panel.getByRole("tab", { name: "Artifacts" }).click();

    await expect(panel.getByRole("region", { name: "Artifacts (3)" })).toBeVisible();
    await expect(artifactsRegion(panel)).toContainText(
      "Deployments for Target version · dev-eu10-v6",
    );
    await expectArtifacts(panel, [
      [API, V29, "In progress"],
      [UI, V29, "Not deployed"],
      [WORKER, V23, "Successful"],
    ]);
    const rows = artifactsRegion(panel).getByRole("listitem");
    await expect(rows.nth(2).getByText("Reused", { exact: true })).toBeVisible();
    await expect(rows.nth(0).getByText("Reused", { exact: true })).toHaveCount(0);
    await expect(rows.nth(0).getByTitle("Fetched")).toBeVisible();

    await versionCard(panel, "Active").click();

    await expect(panel.getByRole("tab", { name: "Artifacts" })).toHaveAttribute(
      "aria-selected",
      "true",
    );
    await expect(artifactsRegion(panel)).toContainText(
      "Deployments for Active version · dev-eu10-v5",
    );
    await expectArtifacts(panel, [
      [API, V23, "Successful"],
      [WORKER, V23, "Successful"],
    ]);
    await expect(rows.nth(1).getByText("Reused", { exact: true })).toBeVisible();
  });

  test("aggregates several deployments of one artifact", async ({ page }) => {
    const panel = await openStagePanel(page, "test-eu20", "Test");

    await panel.getByRole("tab", { name: "Artifacts" }).click();

    await expectArtifacts(panel, [
      [API, "2026.9.24-151030000Z", "In progress"],
      [UI, "2026.9.24-151030000Z", "Successful"],
    ]);
    await expect(artifactsRegion(panel).getByRole("listitem").first()).toContainText(
      "3 deployments",
    );
  });

  test("links to the artifact deployments of the selected version", async ({ page }) => {
    const panel = await openStagePanel(page, "dev-eu10");
    await panel.getByRole("tab", { name: "Artifacts" }).click();
    await versionCard(panel, "Active").click();

    await panel.getByRole("link", { name: "View in Artifact Deployments" }).click();

    await expect(page).toHaveURL(
      `/projects/${PROJECT_ID}/artifact-deployments?vectorDeploymentId=dev-eu10-v5&landscapeId=development`,
    );
    await expect(page.getByTestId("artifact-landscape-filter")).toHaveValue("development");
  });

  test("preserves landscape scope and embedded mode when opening artifact deployments in a new tab", async ({
    page,
  }) => {
    const path = `${stagePath("development", "dev-eu10")}?embedded=1`;
    await signIn(page, path, path);
    await page.getByRole("tab", { name: "Artifacts" }).click();
    await versionCard(page, "Active").click();
    const link = page.getByRole("link", { name: "View in Artifact Deployments" });
    const destination = `/projects/${PROJECT_ID}/artifact-deployments?vectorDeploymentId=dev-eu10-v5&landscapeId=development&embedded=1`;
    await expect(link).toHaveAttribute("href", destination);

    const [opened] = await Promise.all([
      page.context().waitForEvent("page"),
      link.click({ modifiers: ["ControlOrMeta"] }),
    ]);

    await expect(opened).toHaveURL(destination);
    await expect(opened.getByTestId("embedded-main")).toBeVisible();
    await expect(opened.getByTestId("artifact-landscape-filter")).toHaveValue("development");
    await expect(page).toHaveURL(path);
  });

  test("starts with the overview of the default version for another stage", async ({ page }) => {
    const panel = await openStagePanel(page, "dev-eu10");
    await versionCard(panel, "Active").click();
    await panel.getByRole("tab", { name: "Artifacts" }).click();

    await page
      .getByRole("link", { name: "View details for stage dev-us30 in Development" })
      .click();

    const next = page.getByRole("dialog", { name: "dev-us30" });
    await expect(versionCard(next, "Target")).toHaveAttribute("aria-pressed", "true");
    await expect(next.getByRole("tab", { name: "Overview" })).toHaveAttribute(
      "aria-selected",
      "true",
    );
  });

  test("starts with the overview of the default version when the panel reopens", async ({
    page,
  }) => {
    const panel = await openStagePanel(page, "dev-eu10");
    await versionCard(panel, "Active").click();
    await panel.getByRole("tab", { name: "Artifacts" }).click();
    await page.keyboard.press("Escape");
    await expect(panel).toBeHidden();

    await page
      .getByRole("link", { name: "View details for stage dev-eu10 in Development" })
      .click();

    await expect(versionCard(panel, "Target")).toHaveAttribute("aria-pressed", "true");
    await expect(panel.getByRole("tab", { name: "Overview" })).toHaveAttribute(
      "aria-selected",
      "true",
    );
  });

  test("requests vector content only on the artifacts tab, per version", async ({ page }) => {
    const refs = contentRequests(page);
    const panel = await openStagePanel(page, "dev-eu10");
    await panel.getByRole("tab", { name: "Vector" }).click();
    await versionCard(panel, "Active").click();
    await expect(panel.getByTestId("vectordeployment-detail-id")).toHaveText("dev-eu10-v5");
    expect(refs).toEqual([]);

    await panel.getByRole("tab", { name: "Artifacts" }).click();
    await expect(panel.getByRole("region", { name: "Artifacts (2)" })).toBeVisible();
    await versionCard(panel, "Target").click();
    await expect(panel.getByRole("region", { name: "Artifacts (3)" })).toBeVisible();

    expect(refs).toEqual([[vectorRef(V23)], [vectorRef(V29)]]);
  });

  test("never shows the artifacts of the previous version while loading", async ({ page }) => {
    let release: () => void = () => undefined;
    const released = new Promise<void>((resolve) => {
      release = resolve;
    });
    await page.route(CONTENT_API, async (route) => {
      if (new URL(route.request().url()).searchParams.get("refs") === vectorRef(V23)) {
        await released;
      }
      await route.fallback();
    });
    const panel = await openStagePanel(page, "dev-eu10");
    await panel.getByRole("tab", { name: "Artifacts" }).click();
    await expect(panel.getByRole("region", { name: "Artifacts (3)" })).toBeVisible();

    await versionCard(panel, "Active").click();

    await expect(artifactsRegion(panel)).toContainText(
      "Deployments for Active version · dev-eu10-v5",
    );
    await expect(panel.getByRole("status").filter({ hasText: "Loading artifacts" })).toBeVisible();
    await expect(artifactsRegion(panel).getByRole("listitem")).toHaveCount(0);
    release();
    await expectArtifacts(panel, [
      [API, V23, "Successful"],
      [WORKER, V23, "Successful"],
    ]);
  });
});

test.describe("stage artifacts with partial failures", () => {
  const failWith500 = (failing: () => boolean) => async (route: Route) => {
    if (failing()) {
      await route.fulfill({ json: { error: { code: "500", message: "Boom" } }, status: 500 });
      return;
    }
    await route.fallback();
  };

  const openArtifacts = async (page: Page): Promise<Locator> => {
    const panel = await openStagePanel(page, "dev-eu10");
    await panel.getByRole("tab", { name: "Artifacts" }).click();
    return panel;
  };

  test("lists the deployments when the vector content fails", async ({ page }) => {
    let failing = true;
    await page.route(
      CONTENT_API,
      failWith500(() => failing),
    );
    const panel = await openArtifacts(page);

    const alert = artifactsRegion(panel).getByRole("alert");
    await expect(alert).toContainText("Vector content unavailable");
    await expectArtifacts(panel, [
      [API, V29, "In progress"],
      [WORKER, V23, "Successful"],
    ]);
    failing = false;
    await alert.getByRole("button", { name: "Retry" }).click();

    await expect(artifactsRegion(panel).getByRole("alert")).toHaveCount(0);
    await expect(panel.getByRole("region", { name: "Artifacts (3)" })).toBeVisible();
  });

  test("lists the vector content without status when deployments fail", async ({ page }) => {
    let failing = true;
    await page.route(
      ARTIFACT_DEPLOYMENTS_API,
      failWith500(() => failing),
    );
    const panel = await openArtifacts(page);

    const alert = artifactsRegion(panel).getByRole("alert");
    await expect(alert).toContainText("Deployment status unavailable");
    await expect(artifactsRegion(panel).getByRole("listitem")).toHaveCount(3);
    await expect(
      artifactsRegion(panel).getByText(/In progress|Successful|Not deployed/),
    ).toHaveCount(0);
    failing = false;
    await alert.getByRole("button", { name: "Retry" }).click();

    await expectArtifacts(panel, [
      [API, V29, "In progress"],
      [UI, V29, "Not deployed"],
      [WORKER, V23, "Successful"],
    ]);
  });

  test("shows a retryable error when both sources fail", async ({ page }) => {
    let failing = true;
    await page.route(
      CONTENT_API,
      failWith500(() => failing),
    );
    await page.route(
      ARTIFACT_DEPLOYMENTS_API,
      failWith500(() => failing),
    );
    const panel = await openArtifacts(page);

    await expect(panel.getByText("Artifacts could not be loaded")).toBeVisible();
    failing = false;
    await panel.getByRole("button", { name: "Retry" }).click();

    await expect(panel.getByRole("region", { name: "Artifacts (3)" })).toBeVisible();
  });
});

test.describe("stage full page", () => {
  test("offers the same version selection and tabs", async ({ page }) => {
    const target = stagePath("development", "dev-eu10");
    await signIn(page, target, target);
    const main = page.getByRole("main");

    await expect(page.getByRole("heading", { level: 1, name: "dev-eu10" })).toBeVisible();
    await expect(versionCard(main, "Target")).toHaveAttribute("aria-pressed", "true");
    await expect(main.getByRole("tab", { name: "Overview" })).toHaveAttribute(
      "aria-selected",
      "true",
    );
    await main.getByRole("tab", { name: "Artifacts" }).click();
    await versionCard(main, "Active").click();

    await expect(main.getByTestId("stage-version-context")).toHaveText(
      "Viewing Active version · Serving traffic",
    );
    await expectArtifacts(main, [
      [API, V23, "Successful"],
      [WORKER, V23, "Successful"],
    ]);
  });

  test("requests vector content only on the artifacts tab", async ({ page }) => {
    const refs = contentRequests(page);
    const target = stagePath("development", "dev-eu10");
    await signIn(page, target, target);
    const main = page.getByRole("main");
    await main.getByRole("tab", { name: "Vector" }).click();
    await expect(main.getByTestId("vectordeployment-detail-id")).toHaveText("dev-eu10-v6");
    expect(refs).toEqual([]);

    await main.getByRole("tab", { name: "Artifacts" }).click();

    await expect(main.getByRole("region", { name: "Artifacts (3)" })).toBeVisible();
    expect(refs).toEqual([[vectorRef(V29)]]);
  });

  test("starts with the overview of the default version for another stage", async ({ page }) => {
    const target = stagePath("development", "dev-eu10");
    await signIn(page, target, target);
    const main = page.getByRole("main");
    await versionCard(main, "Active").click();
    await main.getByRole("tab", { name: "Artifacts" }).click();
    await expect(main.getByRole("region", { name: "Artifacts (2)" })).toBeVisible();

    await page.goto(stagePath("development", "dev-us30"));

    await expect(page.getByRole("heading", { level: 1, name: "dev-us30" })).toBeVisible();
    await expect(versionCard(main, "Target")).toHaveAttribute("aria-pressed", "true");
    await expect(main.getByRole("tab", { name: "Overview" })).toHaveAttribute(
      "aria-selected",
      "true",
    );
    await expect(main.getByRole("tabpanel", { name: "Overview" })).toContainText("dev-us30-v5");
  });

  test("shows an empty state for a stage without versions", async ({ page }) => {
    const target = stagePath("development", "dev-new");
    await signIn(page, target, target);

    await expect(page.getByText("No stage versions yet")).toBeVisible();
    await expect(page.getByRole("tablist")).toHaveCount(0);
  });
});

test.describe("stage details presentation", () => {
  test("operates the tabs with the keyboard", async ({ page }) => {
    const panel = await openStagePanel(page, "dev-eu10");
    const tab = (name: string): Locator => panel.getByRole("tab", { name });
    await tab("Overview").focus();

    await page.keyboard.press("ArrowRight");
    await expect(tab("Vector")).toBeFocused();
    await expect(tab("Vector")).toHaveAttribute("aria-selected", "true");
    await expect(panel.getByRole("tabpanel", { name: "Vector" })).toBeVisible();
    await page.keyboard.press("ArrowLeft");
    await expect(tab("Overview")).toBeFocused();
    await expect(tab("Overview")).toHaveAttribute("aria-selected", "true");
    await page.keyboard.press("ArrowLeft");
    await expect(tab("Artifacts")).toBeFocused();
    await expect(tab("Artifacts")).toHaveAttribute("aria-selected", "true");
    await page.keyboard.press("Home");
    await expect(tab("Overview")).toBeFocused();
    await page.keyboard.press("End");
    await expect(tab("Artifacts")).toHaveAttribute("aria-selected", "true");
    await page.keyboard.press("Home");
    await expect(tab("Overview")).toBeFocused();
    await expect(tab("Overview")).toHaveAttribute("aria-selected", "true");
  });

  test("keeps the version selector and tabs visible while the content scrolls", async ({
    page,
  }) => {
    await page.setViewportSize({ height: 640, width: 1280 });
    const panel = await openStagePanel(page, "dev-eu10");
    await panel.getByRole("tab", { name: "Artifacts" }).click();
    await expect(panel.getByRole("region", { name: "Artifacts (3)" })).toBeVisible();

    await panel
      .getByRole("link", { name: "View in Artifact Deployments" })
      .scrollIntoViewIfNeeded();

    await expect(panel.getByRole("tablist")).toBeInViewport({ ratio: 1 });
    await expect(versionCard(panel, "Target")).toBeInViewport({ ratio: 1 });
  });

  for (const colorScheme of ["light", "dark"] as const) {
    for (const width of [390, 1280]) {
      test(`fits the stage details at ${width}px in ${colorScheme} mode`, async ({ page }) => {
        await page.setViewportSize({ height: 844, width });
        await page.emulateMedia({ colorScheme, reducedMotion: "reduce" });
        const panel = await openStagePanel(page, "dev-eu10");
        await panel.getByRole("tab", { name: "Artifacts" }).click();
        await expect(panel.getByRole("region", { name: "Artifacts (3)" })).toBeVisible();

        const expectCardLayout = async (scope: Locator): Promise<void> => {
          const target = (await versionCard(scope, "Target").boundingBox())!;
          const active = (await versionCard(scope, "Active").boundingBox())!;
          if (width < 768) {
            expect(active.y).toBeGreaterThanOrEqual(target.y + target.height);
          } else {
            expect(active.y).toBe(target.y);
          }
        };
        await expectCardLayout(panel);
        // Nothing may stick out of the panel horizontally.
        expect(
          await panel.evaluate((element) => {
            const { right } = element.getBoundingClientRect();
            return [...element.querySelectorAll("*")].every(
              (node) => node.getBoundingClientRect().right <= right + 0.5,
            );
          }),
        ).toBe(true);

        await page.goto(stagePath("development", "dev-eu10"));
        const main = page.getByRole("main");
        await expect(versionCard(main, "Target")).toBeVisible();
        await expectCardLayout(main);
        expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(
          true,
        );
      });
    }
  }
});
