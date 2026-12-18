import { expect, test } from "@playwright/test";
import type { Landscape, Stage, VectorPromotionConfig } from "#lib/konfidence-api/types.ts";
import { signIn } from "../../../../../../e2e/helpers.ts";
import { promotion } from "../promotions/fixtures.ts";

for (const slope of ["upwards", "downwards"] as const) {
  test(`curves a steep ${slope} promotion connection gradually and joins cleanly to its target arrow`, async ({
    page,
  }, testInfo) => {
    await page.setViewportSize({ height: 1400, width: 1440 });
    await page.emulateMedia({
      colorScheme: slope === "upwards" ? "light" : "dark",
      reducedMotion: "reduce",
    });
    const source = { kind: "Stage" as const, landscape: "development", name: "z-source" };
    const target = { kind: "Stage" as const, landscape: "test", name: "target" };
    const fillerLandscape = slope === "upwards" ? source.landscape : target.landscape;
    const stages: Stage[] = [
      ...["a", "b", "c"].map((name) => ({ id: name, landscapeId: fillerLandscape, name })),
      { id: source.name, landscapeId: source.landscape, name: source.name },
      { id: target.name, landscapeId: target.landscape, name: target.name },
    ];
    const config: VectorPromotionConfig = {
      id: "flow",
      promotions: [promotion("candidate", 1, { source, target })],
      source,
      target,
    };
    const configs: VectorPromotionConfig[] = [config];
    if (slope === "downwards") {
      for (const name of ["a", "b", "c"]) {
        configs.push({ id: `filler-${name}`, promotions: [], source, target: { ...target, name } });
      }
    }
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
      route.fulfill({ json: { data: stages } }),
    );
    await page.route("**/v1/projects/payments-platform/vectorPromotionConfigs", (route) =>
      route.fulfill({ json: { data: configs } }),
    );
    const path = "/projects/payments-platform/landscape";
    await signIn(page, path, path);
    const line = page
      .getByRole("button", { name: "View promotion details from z-source to target" })
      .locator(".svelte-flow__edge-path");
    await expect(line).toHaveAttribute("marker-end", /url\(.+\)/);
    const join = await line.evaluate((element: SVGPathElement) => {
      const length = element.getTotalLength();
      const start = element.getPointAtLength(0);
      const end = element.getPointAtLength(length);
      const beforeArrow = element.getPointAtLength(length - 12);
      const upperCurve = element.getPointAtLength(length * 0.25);
      const lowerCurve = element.getPointAtLength(length * 0.75);
      return {
        curveWidth: Math.abs(upperCurve.x - lowerCurve.x),
        heightDifference: Math.abs(start.y - end.y),
        joinHeightDifference: Math.abs(beforeArrow.y - end.y),
      };
    });
    expect(join.heightDifference).toBeGreaterThan(500);
    expect(join.curveWidth).toBeGreaterThan(10);
    expect(join.joinHeightDifference).toBeLessThan(0.5);
    const card = (await page
      .getByRole("link", { name: "View details for stage target in Test" })
      .boundingBox())!;
    await page.screenshot({
      animations: "disabled",
      // eslint-disable-next-line id-length -- Playwright screenshot clips require x/y coordinates.
      clip: { height: 80, width: 100, x: card.x - 50, y: card.y + card.height / 2 - 40 },
      path: testInfo.outputPath("steep-arrow-join.png"),
    });
    await page.screenshot({
      animations: "disabled",
      path: testInfo.outputPath("steep-promotion-curve.png"),
    });
  });
}

for (const colorScheme of ["light", "dark"] as const) {
  test(`keeps the full arrow visible below the empty promotion label in ${colorScheme} mode`, async ({
    page,
  }, testInfo) => {
    await page.setViewportSize({ height: 900, width: 1440 });
    await page.emulateMedia({ colorScheme, reducedMotion: "reduce" });
    const source = { kind: "Stage", landscape: "development", name: "dev" } as const;
    const target = { kind: "Stage", landscape: "production", name: "prod" } as const;
    const config: VectorPromotionConfig = { id: "empty", promotions: [], source, target };
    await page.route("**/v1/projects/payments-platform/landscapes", (route) =>
      route.fulfill({
        json: {
          data: [
            { id: source.landscape, name: "Development" },
            { id: target.landscape, name: "Production" },
          ],
        },
      }),
    );
    await page.route("**/v1/projects/payments-platform/stages", (route) =>
      route.fulfill({
        json: {
          data: [source, target].map((reference) => ({
            id: reference.name,
            landscapeId: reference.landscape,
            name: reference.name,
          })),
        },
      }),
    );
    await page.route("**/v1/projects/payments-platform/vectorPromotionConfigs", (route) =>
      route.fulfill({ json: { data: [config] } }),
    );
    const path = "/projects/payments-platform/landscape?embedded=1";
    await signIn(page, path, path);
    const edge = page.getByRole("img", {
      name: "Promotion from dev to prod: No promotions yet",
    });
    await expect(edge).toBeVisible();
    const label = edge.locator(".badge");
    const bounds = (await label.boundingBox())!;
    const line = edge.locator(".svelte-flow__edge-path");
    const ends = await line.evaluate((element: SVGPathElement) => {
      const matrix = element.getScreenCTM()!;
      const start = element.getPointAtLength(0).matrixTransform(matrix);
      const end = element.getPointAtLength(element.getTotalLength()).matrixTransform(matrix);
      return { end: end.x, lineY: start.y, start: start.x };
    });
    expect(bounds.y + bounds.height).toBeLessThan(ends.lineY - 4);
    await expect(line).toHaveAttribute("marker-end", /url\(.+\)/);
    const clipWidth = ends.end - ends.start + 20;
    await page.screenshot({
      animations: "disabled",
      // eslint-disable-next-line id-length -- Playwright screenshot clips require x/y coordinates.
      clip: { height: 80, width: clipWidth, x: ends.start - 10, y: ends.lineY - 60 },
      path: testInfo.outputPath(`empty-promotion-${colorScheme}.png`),
    });
  });

  test(`shows an arrow toward the promotion target before and after selection in ${colorScheme} mode`, async ({
    page,
  }, testInfo) => {
    await page.setViewportSize({ height: 900, width: 1440 });
    await page.emulateMedia({ colorScheme, reducedMotion: "reduce" });
    const landscapes: Landscape[] = [
      { id: "development", name: "Development" },
      { id: "test", name: "Test" },
    ];
    const stages: Stage[] = [
      { id: "dev", landscapeId: "development", name: "dev" },
      { id: "test", landscapeId: "test", name: "test" },
    ];
    const dev = { kind: "Stage" as const, landscape: "development", name: "dev" };
    const testStage = { kind: "Stage" as const, landscape: "test", name: "test" };
    // Also exercise a flow whose direction is the opposite of its landscape names.
    const source = colorScheme === "light" ? dev : testStage;
    const target = colorScheme === "light" ? testStage : dev;
    const config: VectorPromotionConfig = {
      id: "flow",
      promotions: [promotion("candidate", 1, { source, target })],
      source,
      target,
    };
    await page.route("**/v1/projects/payments-platform/landscapes", (route) =>
      route.fulfill({ json: { data: landscapes } }),
    );
    await page.route("**/v1/projects/payments-platform/stages", (route) =>
      route.fulfill({ json: { data: stages } }),
    );
    await page.route("**/v1/projects/payments-platform/vectorPromotionConfigs", (route) =>
      route.fulfill({ json: { data: [config] } }),
    );
    const path = "/projects/payments-platform/landscape";
    await signIn(page, path, path);
    const edge = page.getByRole("button", {
      name: `View promotion details from ${source.name} to ${target.name}`,
    });
    const line = edge.locator(".svelte-flow__edge-path");
    await expect(line).toHaveAttribute("marker-end", /url\(.+\)/);
    await expect(line).not.toHaveAttribute("marker-start", /url\(.+\)/);
    const arrow = page.locator("marker polyline");
    await expect(arrow).toHaveCount(1);
    await expect
      .poll(
        async () =>
          (await arrow.evaluate((element) => getComputedStyle(element).fill)) ===
          (await line.evaluate((element) => getComputedStyle(element).stroke)),
      )
      .toBe(true);
    const sourceCard = await page
      .getByRole("link", {
        name: `View details for stage ${source.name} in ${source.landscape === "development" ? "Development" : "Test"}`,
      })
      .boundingBox();
    const targetCard = await page
      .getByRole("link", {
        name: `View details for stage ${target.name} in ${target.landscape === "development" ? "Development" : "Test"}`,
      })
      .boundingBox();
    const ends = await line.evaluate((element: SVGPathElement) => {
      const matrix = element.getScreenCTM()!;
      const start = element.getPointAtLength(0).matrixTransform(matrix);
      const end = element.getPointAtLength(element.getTotalLength()).matrixTransform(matrix);
      return { end: end.x, start: start.x };
    });
    expect(Math.abs(ends.start - (sourceCard!.x + sourceCard!.width))).toBeLessThan(8);
    expect(Math.abs(ends.end - targetCard!.x)).toBeLessThan(8);
    const canvasColor = await page
      .getByTestId("landscape-flow")
      .evaluate((element) => getComputedStyle(element).backgroundColor);
    await expect(edge.locator(".badge").locator("..")).toHaveCSS("background-color", canvasColor);
    const badgeColor = await edge
      .locator(".badge")
      .evaluate((element) => getComputedStyle(element).color);
    await expect(edge.locator("ui5-icon")).toHaveCSS("color", badgeColor);
    await page.screenshot({
      animations: "disabled",
      path: testInfo.outputPath(`promotion-arrow-${colorScheme}.png`),
    });
    await edge.press("Enter");
    await expect(page.getByTestId("side-panel")).toBeVisible();
    await expect(line).toHaveAttribute("marker-end", /url\(.+\)/);
    await expect
      .poll(
        async () =>
          (await arrow.evaluate((element) => getComputedStyle(element).fill)) ===
          (await line.evaluate((element) => getComputedStyle(element).stroke)),
      )
      .toBe(true);
    await page.screenshot({
      animations: "disabled",
      path: testInfo.outputPath(`promotion-arrow-selected-${colorScheme}.png`),
    });
  });
}
